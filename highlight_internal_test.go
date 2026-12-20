package finder

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestFilterFuzzyRecordsMatchOffsets verifies that fuzzy filtering records, for
// each matched entry, the byte offsets of the characters that matched the query.
func TestFilterFuzzyRecordsMatchOffsets(t *testing.T) {
	m := &Model{
		options:    Options{FuzzySearch: true},
		searchTerm: "ago",
		allEntries: []FileEntry{
			{Name: "alpha.go", Path: "alpha.go"},
			{Name: "beta.txt", Path: "beta.txt"},
		},
	}

	m.filterEntries()

	if len(m.entries) != 1 || m.entries[0].Name != "alpha.go" {
		t.Fatalf("expected only alpha.go to match, got %+v", m.entries)
	}

	idx, ok := m.matchIdx["alpha.go"]
	if !ok || len(idx) == 0 {
		t.Fatalf("expected match offsets for alpha.go, got %v (ok=%v)", idx, ok)
	}

	// The matched offsets, read off the name in order, must spell the query.
	const name = "alpha.go"
	var got []byte
	for _, i := range idx {
		if i < 0 || i >= len(name) {
			t.Fatalf("offset %d out of range for %q", i, name)
		}
		got = append(got, name[i])
	}
	if string(got) != "ago" {
		t.Errorf("matched characters = %q, want %q (offsets %v)", got, "ago", idx)
	}

	if _, ok := m.matchIdx["beta.txt"]; ok {
		t.Error("beta.txt should not have match offsets")
	}
}

// TestFilterEntriesClearsMatchIdx verifies the match map is reset for the
// substring path and the empty-term path.
func TestFilterEntriesClearsMatchIdx(t *testing.T) {
	m := &Model{
		options:    Options{FuzzySearch: false},
		searchTerm: "al",
		matchIdx:   map[string][]int{"stale": {0}},
		allEntries: []FileEntry{{Name: "alpha.go", Path: "alpha.go"}},
	}
	m.filterEntries()
	if m.matchIdx != nil {
		t.Errorf("expected matchIdx cleared in substring mode, got %v", m.matchIdx)
	}
}

// TestHighlightNamePreservesText guards the offset math: with the styling
// stripped, the output must equal the input with no dropped, duplicated, or
// reordered characters.
func TestHighlightNamePreservesText(t *testing.T) {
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
		if got := ansi.Strip(highlightName(tc.name, tc.name, base, match, tc.matched)); got != tc.name {
			t.Errorf("highlightName(%q, %v) = %q, want %q", tc.name, tc.matched, got, tc.name)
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
			styles:     DefaultStyles(),
			searchTerm: "bc",
			allEntries: []FileEntry{{Name: tc.name, Path: tc.name}},
		}
		m.styles.Match = lipgloss.NewStyle().Transform(strings.ToUpper)
		m.filterEntries()
		if len(m.entries) != 1 {
			t.Fatalf("expected %q to match, got %+v", tc.name, m.entries)
		}
		e := m.entries[0]
		if got := ansi.Strip(m.renderEntry(e, false, false, 80, m.matchIdx[e.Path])); !strings.Contains(got, tc.want) {
			t.Errorf("renderEntry(%q) = %q, want it to contain %q", tc.name, got, tc.want)
		}
	}
}
