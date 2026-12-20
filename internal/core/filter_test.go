package core

import "testing"

func TestFilterFuzzyRecordsMatchOffsets(t *testing.T) {
	entries := []Entry{
		{Name: "alpha.go", Path: "alpha.go"},
		{Name: "beta.txt", Path: "beta.txt"},
	}

	got, matched := Filter(entries, "ago", true)
	if len(got) != 1 || got[0].Name != "alpha.go" {
		t.Fatalf("expected only alpha.go to match, got %+v", got)
	}
	var spelled []byte
	for _, i := range matched["alpha.go"] {
		spelled = append(spelled, "alpha.go"[i])
	}
	if string(spelled) != "ago" {
		t.Errorf("matched characters = %q, want %q", spelled, "ago")
	}
	if _, ok := matched["beta.txt"]; ok {
		t.Error("beta.txt should not have match offsets")
	}
}

func TestFilterFuzzyRanksBestFirst(t *testing.T) {
	entries := []Entry{
		{Name: "config.go", Path: "1"},
		{Name: "cfg.go", Path: "2"},
		{Name: "readme.md", Path: "3"},
	}
	got, _ := Filter(entries, "cfg", true)
	if len(got) != 2 || got[0].Name != "cfg.go" {
		t.Errorf("expected the contiguous match first, got %+v", got)
	}
}

func TestFilterSubstringKeepsOrder(t *testing.T) {
	entries := []Entry{
		{Name: "Zeta.md", Path: "1"},
		{Name: "beta.txt", Path: "2"},
		{Name: "gamma.go", Path: "3"},
	}
	got, matched := Filter(entries, "ETA", false)
	if matched != nil {
		t.Errorf("expected no match offsets for substring search, got %v", matched)
	}
	if len(got) != 2 || got[0].Name != "Zeta.md" || got[1].Name != "beta.txt" {
		t.Errorf("expected Zeta.md and beta.txt in order, got %+v", got)
	}
}
