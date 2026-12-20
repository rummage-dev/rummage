package core

import (
	"strings"

	"github.com/sahilm/fuzzy"
)

// Filter returns the entries whose name matches term. With fuzzy set, matches
// are ranked best-match-first and matched maps each kept entry's path to the
// byte offsets of its matched characters; otherwise a case-insensitive
// substring match preserves the original order and matched is nil.
func Filter(entries []Entry, term string, fuzzyMatch bool) (filtered []Entry, matched map[string][]int) {
	if fuzzyMatch {
		return filterFuzzy(entries, term)
	}
	return filterSubstring(entries, term), nil
}

func filterFuzzy(entries []Entry, term string) ([]Entry, map[string][]int) {
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name
	}
	matches := fuzzy.Find(term, names)
	filtered := make([]Entry, 0, len(matches))
	matched := make(map[string][]int, len(matches))
	for _, mt := range matches {
		e := entries[mt.Index]
		filtered = append(filtered, e)
		matched[e.Path] = mt.MatchedIndexes
	}
	return filtered, matched
}

func filterSubstring(entries []Entry, term string) []Entry {
	term = strings.ToLower(term)
	var filtered []Entry
	for _, e := range entries {
		if strings.Contains(strings.ToLower(e.Name), term) {
			filtered = append(filtered, e)
		}
	}
	return filtered
}
