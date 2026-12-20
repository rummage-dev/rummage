package core

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestSanitizeStripsEscapes verifies that terminal escape and control
// sequences embedded in untrusted input are neutralized. This is the core
// defense against escape-sequence injection from malicious filenames and file
// contents (an attacker who controls a browsed directory could otherwise set
// the window title, move the cursor, or hijack the clipboard via OSC 52).
func TestSanitizeStripsEscapes(t *testing.T) {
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
			if got := Sanitize(tc.in).String(); got != tc.want {
				t.Errorf("Sanitize(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	// The ESC byte itself must never survive — it is the prefix for every
	// dangerous CSI/OSC sequence. Nor may a raw 0x9B, which 8-bit terminals
	// read as CSI on its own.
	for _, tc := range cases {
		got := Sanitize(tc.in).String()
		if strings.ContainsRune(got, '\x1b') || strings.Contains(got, "\x9b") {
			t.Errorf("Sanitize(%q) leaked an ESC or raw CSI byte", tc.in)
		}
		if !utf8.ValidString(got) {
			t.Errorf("Sanitize(%q) = %q, not valid UTF-8", tc.in, got)
		}
	}
}

// TestSanitizeKeepRunes verifies that callers can preserve specific
// runes (the preview path keeps '\n' and '\t' because the preview clipping
// handles them).
func TestSanitizeKeepRunes(t *testing.T) {
	in := "line1\n\tindented\x1b[31m\nline2"
	got := Sanitize(in, '\n', '\t').String()
	want := "line1\n\tindented?[31m\nline2"
	if got != want {
		t.Errorf("Sanitize(%q, keep \\n \\t) = %q, want %q", in, got, want)
	}
	if strings.ContainsRune(got, '\x1b') {
		t.Error("ESC byte survived sanitization even with keep set")
	}
}

// TestSanitizePreservesLegitNames guards the fast path: a name with no
// control characters must be returned byte-for-byte unchanged.
func TestSanitizePreservesLegitNames(t *testing.T) {
	for _, name := range []string{"main.go", "café.txt", "a b c", "RÉSUMÉ.PDF", "日本語.md"} {
		if got := Sanitize(name).String(); got != name {
			t.Errorf("Sanitize(%q) = %q, want unchanged", name, got)
		}
	}
}

func TestSafeTextZeroValueIsEmpty(t *testing.T) {
	var s SafeText
	if s.String() != "" {
		t.Errorf("zero SafeText = %q, want empty", s.String())
	}
}

func TestSanitizeBuildsSafeText(t *testing.T) {
	cases := []struct {
		in   string
		keep []rune
		want string
	}{
		{"plain.txt", nil, "plain.txt"},
		{"a\x1b]0;t\x07b", nil, "a?]0;t?b"},
		{"a\x9bb", nil, "a?b"},
		{"l1\n\tl2\r", []rune{'\n', '\t'}, "l1\n\tl2?"},
	}
	for _, tc := range cases {
		if got := Sanitize(tc.in, tc.keep...).String(); got != tc.want {
			t.Errorf("Sanitize(%q, %q) = %q, want %q", tc.in, tc.keep, got, tc.want)
		}
	}
}
