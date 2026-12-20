package finder

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

// TestSanitizeControlStripsEscapes verifies that terminal escape and control
// sequences embedded in untrusted input are neutralized. This is the core
// defense against escape-sequence injection from malicious filenames and file
// contents (an attacker who controls a browsed directory could otherwise set
// the window title, move the cursor, or hijack the clipboard via OSC 52).
func TestSanitizeControlStripsEscapes(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"sgr color", "file\x1b[31mred.txt", "file?[31mred.txt"},
		{"osc set-title", "f\x1b]0;pwned\x07.txt", "f?]0;pwned?.txt"},
		{"bare bel", "ding\x07", "ding?"},
		{"carriage return", "a\rb", "a?b"},
		{"newline", "a\nb", "a?b"},
		{"tab", "a\tb", "a?b"},
		{"del", "a\x7fb", "a?b"},
		{"c1 nel", "a\u0085b", "a?b"},
		{"c1 csi rune", "a\u009b31mb", "a?31mb"},
		{"raw c1 csi byte", "a\x9b31mb", "a?31mb"},
		{"raw c1 osc byte", "a\x9d0;pwned\x9cb", "a?0;pwned?b"},
		{"invalid latin-1", "caf\xe9.txt", "caf?.txt"},
		{"truncated multibyte", "a\xe2\x98", "a??"},
		{"encoded replacement char", "a\ufffdb", "a\ufffdb"},
		{"clean ascii", "normal_file.go", "normal_file.go"},
		{"clean unicode", "café-☃.txt", "café-☃.txt"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sanitizeControl(tc.in); got != tc.want {
				t.Errorf("sanitizeControl(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	// The ESC byte itself must never survive — it is the prefix for every
	// dangerous CSI/OSC sequence. Nor may a raw 0x9B, which 8-bit terminals
	// read as CSI on its own.
	for _, tc := range cases {
		got := sanitizeControl(tc.in)
		if strings.ContainsRune(got, '\x1b') || strings.Contains(got, "\x9b") {
			t.Errorf("sanitizeControl(%q) leaked an ESC or raw CSI byte", tc.in)
		}
		if !utf8.ValidString(got) {
			t.Errorf("sanitizeControl(%q) = %q, not valid UTF-8", tc.in, got)
		}
	}
}

// TestSanitizeControlKeepRunes verifies that callers can preserve specific
// runes (the preview path keeps '\n' and '\t' because clipLines handles them).
func TestSanitizeControlKeepRunes(t *testing.T) {
	in := "line1\n\tindented\x1b[31m\nline2"
	got := sanitizeControl(in, '\n', '\t')
	want := "line1\n\tindented?[31m\nline2"
	if got != want {
		t.Errorf("sanitizeControl(%q, keep \\n \\t) = %q, want %q", in, got, want)
	}
	if strings.ContainsRune(got, '\x1b') {
		t.Error("ESC byte survived sanitization even with keep set")
	}
}

// TestSanitizeControlPreservesLegitNames guards the fast path: a name with no
// control characters must be returned byte-for-byte unchanged.
func TestSanitizeControlPreservesLegitNames(t *testing.T) {
	for _, name := range []string{"main.go", "café.txt", "a b c", "RÉSUMÉ.PDF", "日本語.md"} {
		if got := sanitizeControl(name); got != name {
			t.Errorf("sanitizeControl(%q) = %q, want unchanged", name, got)
		}
	}
}

// TestTruncateTailRuneSafe verifies the breadcrumb's left-truncation keeps the
// trailing portion within the width budget and never splits a multibyte rune.
func TestTruncateTailRuneSafe(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  string
	}{
		{"/home/user/project", 7, "project"},
		{"/a/café", 4, "café"},
		{"short", 100, "short"},
		{"anything", 0, ""},
		{"anything", -3, ""},
	}
	for _, tc := range cases {
		got := truncateTail(tc.in, tc.width)
		if got != tc.want {
			t.Errorf("truncateTail(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
		}
		if tc.width > 0 && lipgloss.Width(got) > tc.width {
			t.Errorf("truncateTail(%q, %d) width %d exceeds budget", tc.in, tc.width, lipgloss.Width(got))
		}
	}
}

const (
	family = "👨‍👩‍👧"
	flagJP = "🇯🇵"
)

// TestTruncateGraphemes verifies that truncate measures and cuts by grapheme
// cluster, so emoji sequences, flags and combining marks are neither split nor
// overcounted.
func TestTruncateGraphemes(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		width int
		want  string
	}{
		{"ascii", "hello world", 8, "hello w…"},
		{"ascii fits", "exact", 5, "exact"},
		{"width one", "anything", 1, "…"},
		{"width zero", "anything", 0, "anything"},
		{"negative width", "anything", -1, "anything"},
		{"cjk", "日本語テキスト", 7, "日本語…"},
		{"cjk straddle", "日本語", 4, "日…"},
		{"zwj family", "ab" + family + "cd", 5, "ab" + family + "…"},
		{"zwj family run", family + family + family, 5, family + family + "…"},
		{"zwj family straddle", "a" + family, 2, "a…"},
		{"flag", "x" + flagJP + flagJP + "y", 4, "x" + flagJP + "…"},
		{"flag run", flagJP + flagJP + flagJP, 5, flagJP + flagJP + "…"},
		{"combining acute", "café au lait", 5, "café…"},
		{"spacing combining mark", "abकिकिकि", 4, "abकि…"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := truncate(tc.in, tc.width)
			if got != tc.want {
				t.Errorf("truncate(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
			}
			if tc.width > 0 && lipgloss.Width(got) > tc.width {
				t.Errorf("truncate(%q, %d) width %d exceeds budget", tc.in, tc.width, lipgloss.Width(got))
			}
		})
	}
}

// TestTruncateTailGraphemes is the left-truncation counterpart of
// TestTruncateGraphemes.
func TestTruncateTailGraphemes(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		width int
		want  string
	}{
		{"cjk", "/日本語", 5, "本語"},
		{"cjk straddle", "a世", 1, ""},
		{"zwj family", "dir/" + family, 2, family},
		{"zwj family run", "/x/" + family + family, 4, family + family},
		{"flag", "/" + flagJP + flagJP, 2, flagJP},
		{"combining acute", "/café", 4, "café"},
		{"combining at cut", "áb", 1, "b"},
		{"spacing combining mark", "/किकि", 2, "किकि"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := truncateTail(tc.in, tc.width)
			if got != tc.want {
				t.Errorf("truncateTail(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
			}
			if lipgloss.Width(got) > tc.width {
				t.Errorf("truncateTail(%q, %d) width %d exceeds budget", tc.in, tc.width, lipgloss.Width(got))
			}
		})
	}
}

// TestValidateNameRejectsControlChars verifies the create path refuses names
// containing control characters, so interactive creation cannot introduce a
// file whose name would later need escaping on display (defense in depth).
func TestValidateNameRejectsControlChars(t *testing.T) {
	bad := []string{"a\x1bb", "a\nb", "a\tb", "a\x00b", "a\x07b", "a\x7fb", "a\u009bb", "a\x9bb"}
	for _, name := range bad {
		if err := validateName(name); err == nil {
			t.Errorf("validateName(%q) = nil, want error", name)
		}
	}
	good := []string{"main.go", "my-file.txt", "café.md", "a b c"}
	for _, name := range good {
		if err := validateName(name); err != nil {
			t.Errorf("validateName(%q) = %v, want nil", name, err)
		}
	}
}
