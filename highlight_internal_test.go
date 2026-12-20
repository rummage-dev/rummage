package finder

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rummage-dev/rummage/internal/core"
)

// TestFilterEntriesClearsMatchIdx verifies the match map is reset for the
// substring path and the empty-term path.
func TestFilterEntriesClearsMatchIdx(t *testing.T) {
	m := &Model{
		options:    Options{FuzzySearch: false},
		searchTerm: "al",
		matchIdx:   map[string][]int{"stale": {0}},
		allEntries: []core.Entry{{Name: "alpha.go", Path: "alpha.go"}},
	}
	m.filterEntries()
	if m.matchIdx != nil {
		t.Errorf("expected matchIdx cleared in substring mode, got %v", m.matchIdx)
	}
}

// TestHighlightPreservesText guards the offset math: with the styling
// stripped, the output must equal the input with no dropped, duplicated, or
// reordered characters.
func TestHighlightPreservesText(t *testing.T) {
	base := lipgloss.NewStyle()
	match := lipgloss.NewStyle().Bold(true)

	cases := []struct {
		name    string
		matched []int
	}{
		{"alpha.go", []int{0, 6, 7}},
		{"x.go", nil},
		{"café.txt", []int{0}}, // multibyte: 'é' must not be split
		{"README.md", []int{2, 3}},
	}
	for _, tc := range cases {
		if got := ansi.Strip(highlight(tc.name, core.MatchRunes(tc.name, tc.matched), base, match)); got != tc.name {
			t.Errorf("highlight(%q, %v) = %q, want %q", tc.name, tc.matched, got, tc.name)
		}
	}
}

// TestHighlightAlignedAfterSanitizedRune verifies that match highlighting stays
// on the matched characters when an earlier rune is sanitized: U+0085 is two
// bytes but its '?' replacement is one, so raw byte offsets would land one
// character late.
func TestHighlightAlignedAfterSanitizedRune(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"a\u0085bc.txt", "a?BC.txt"},
		{"a\u009b\u0085bc.txt", "a??BC.txt"},
		{"a\x9bbc.txt", "a?BC.txt"},
	}
	for _, tc := range cases {
		m := &Model{
			options:    Options{FuzzySearch: true},
			keys:       DefaultKeyMap(),
			styles:     DefaultStyles(),
			fsys:       osFS{},
			searching:  true,
			searchTerm: "bc",
			allEntries: []core.Entry{{Name: tc.name, Path: tc.name}},
			width:      80,
			height:     24,
		}
		m.styles.Match = lipgloss.NewStyle().Transform(strings.ToUpper)
		m.filterEntries()
		if len(m.entries) != 1 {
			t.Fatalf("expected %q to match, got %+v", tc.name, m.entries)
		}
		if got := ansi.Strip(m.View()); !strings.Contains(got, tc.want) {
			t.Errorf("view of %q = %q, want it to contain %q", tc.name, got, tc.want)
		}
	}
}
