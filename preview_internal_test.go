package finder

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestClipLinesMeasuresDisplayWidth(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		width int
		want  string
	}{
		{"short ascii", "abc", 5, "abc"},
		{"long ascii", "abcdefgh", 5, "abcd…"},
		{"width one", "abcdefgh", 1, "…"},
		{"width zero", "abcdefgh", 0, ""},
		{"styled fits", "\x1b[31mred\x1b[0m", 3, "red"},
		{"styled long", "\x1b[31mredredred\x1b[0m", 5, "redr…"},
		{"wide runes", strings.Repeat("世", 10), 10, "世世世世…"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := clipLines(c.in, c.width, 1)
			if len(lines) != 1 {
				t.Fatalf("expected 1 line, got %d: %q", len(lines), lines)
			}
			got := lines[0]
			if w := lipgloss.Width(got); w > c.width {
				t.Errorf("clipped line %q is %d cells wide, exceeds %d", got, w, c.width)
			}
			if plain := ansi.Strip(got); plain != c.want {
				t.Errorf("visible text = %q, want %q (raw %q)", plain, c.want, got)
			}
			if strings.Contains(c.in, "\x1b[0m") && c.width > 0 && !strings.HasSuffix(got, "\x1b[0m") {
				t.Errorf("styled line lost its reset sequence: %q", got)
			}
		})
	}
}
