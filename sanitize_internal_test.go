package finder

import (
	"testing"

	"charm.land/lipgloss/v2"
)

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
