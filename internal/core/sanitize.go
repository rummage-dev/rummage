package core

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SafeText is text that may be written to the terminal: Sanitize is the only
// way to give it content, so holding one means its control characters and
// invalid bytes are already replaced. Every untrusted string in a Frame is a
// SafeText. The zero value is the empty string.
type SafeText struct {
	s string
}

// String returns the sanitized text.
func (t SafeText) String() string { return t.s }

// RawANSI is the output of a custom PreviewFunc. It is the one deliberate
// exception to sanitizing: the caller's own code may emit escape sequences for
// styling, so it is written to the terminal unmodified.
type RawANSI string

// Sanitize defuses terminal escape/control-sequence injection from untrusted
// input (filenames and file contents are attacker-controlled when the picker
// browses directories the user did not author). It replaces every control
// character — C0 (0x00–0x1F), DEL (0x7F), and C1 (U+0080–U+009F), which
// unicode.IsControl covers — with '?'. Each byte that is not valid UTF-8 is
// replaced with '?' too: a raw 0x9B decodes as U+FFFD, not as a control rune,
// yet 8-bit terminals read it as CSI. Legitimate names (valid UTF-8 with no
// control characters) are returned unchanged. Every replacement is exactly one
// rune, so the output has as many runes as the input decodes to; match
// highlighting relies on this to map match offsets.
//
// Runes listed in keep are passed through unchanged; callers preserve '\n' and
// '\t' for multi-line preview text, which the preview clipping handles
// separately.
func Sanitize(s string, keep ...rune) SafeText {
	return SafeText{sanitize(s, keep)}
}

func sanitize(s string, keep []rune) string {
	if utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return isUnsafeRune(r, keep) }) {
		return s // fast path: the common case has nothing to sanitize
	}
	var b strings.Builder
	b.Grow(len(s))
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && size == 1 || isUnsafeRune(r, keep) {
			b.WriteByte('?')
		} else {
			b.WriteString(s[:size])
		}
		s = s[size:]
	}
	return b.String()
}

func isUnsafeRune(r rune, keep []rune) bool {
	if slices.Contains(keep, r) {
		return false
	}
	return unicode.IsControl(r)
}
