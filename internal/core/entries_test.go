package core

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestMatchesAnyExtension(t *testing.T) {
	exts := []string{".pdf", ".docx", ".doc"}
	cases := []struct {
		name string
		want bool
	}{
		{"report.pdf", true},
		{"Report.PDF", true}, // case-insensitive
		{"memo.DocX", true},
		{"letter.doc", true},
		{"archive.zip", false},
		{"noext", false},
		{"weird.pdf.bak", false}, // only the final extension counts
	}
	for _, c := range cases {
		if got := matchesAnyExtension(c.name, exts); got != c.want {
			t.Errorf("matchesAnyExtension(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPassesFilters(t *testing.T) {
	// No restrictions: everything passes.
	if !passesFilters("anything.xyz", nil, nil) {
		t.Error("expected all files to pass with no filters or extensions")
	}

	// Glob filter only (case-sensitive).
	if !passesFilters("main.go", []string{"*.go"}, nil) {
		t.Error("expected main.go to pass *.go filter")
	}
	if passesFilters("MAIN.GO", []string{"*.go"}, nil) {
		t.Error("expected MAIN.GO to fail case-sensitive *.go filter")
	}

	// Extensions only (case-insensitive).
	if !passesFilters("MAIN.GO", nil, []string{".go"}) {
		t.Error("expected MAIN.GO to pass case-insensitive .go extension")
	}

	// Combined: matches via either path.
	if !passesFilters("notes.txt", []string{"*.go"}, []string{".txt"}) {
		t.Error("expected notes.txt to pass via extension when glob misses")
	}
	if passesFilters("notes.md", []string{"*.go"}, []string{".txt"}) {
		t.Error("expected notes.md to fail when it matches neither")
	}
}

func TestBuildEntriesExtensionFilter(t *testing.T) {
	fsys := newTestFS(fstest.MapFS{"report.PDF": {}, "memo.docx": {}, "photo.jpg": {}})
	raw, err := fsys.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir error: %v", err)
	}
	entries := BuildEntries(fsys, ".", raw, false, nil, []string{".pdf", ".docx"})

	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name] = true
	}
	if !names["report.PDF"] {
		t.Error("expected report.PDF to be visible (case-insensitive .pdf)")
	}
	if !names["memo.docx"] {
		t.Error("expected memo.docx to be visible")
	}
	if names["photo.jpg"] {
		t.Error("expected photo.jpg to be filtered out")
	}
}

func TestBuildEntriesSortsAndHides(t *testing.T) {
	fsys := newTestFS(fstest.MapFS{
		"b.txt":       {},
		"A.txt":       {},
		".hidden":     {},
		"zdir/x":      {},
		"Adir/y":      {},
		".hiddendir/": {Mode: 0o755 | fs.ModeDir},
	})
	raw, err := fsys.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir error: %v", err)
	}

	var got []string
	for _, e := range BuildEntries(fsys, ".", raw, false, nil, nil) {
		got = append(got, e.Name)
	}
	if want := "Adir zdir A.txt b.txt"; strings.Join(got, " ") != want {
		t.Errorf("entries = %v, want %s", got, want)
	}

	got = nil
	for _, e := range BuildEntries(fsys, ".", raw, true, nil, nil) {
		if e.IsHidden != strings.HasPrefix(e.Name, ".") {
			t.Errorf("%s: IsHidden = %v", e.Name, e.IsHidden)
		}
		got = append(got, e.Path)
	}
	if want := ".hiddendir Adir zdir .hidden A.txt b.txt"; strings.Join(got, " ") != want {
		t.Errorf("entries with hidden = %v, want %s", got, want)
	}
}

func TestFormatSize(t *testing.T) {
	cases := map[int64]string{
		0:                          "0 B",
		512:                        "512 B",
		1024:                       "1 KB",
		1536:                       "1.5 KB",
		5 * 1024 * 1024:            "5 MB",
		3 * 1024 * 1024 * 1024 / 2: "1.5 GB",
	}
	for n, want := range cases {
		if got := FormatSize(n); got != want {
			t.Errorf("FormatSize(%d) = %q, want %q", n, got, want)
		}
	}
}
