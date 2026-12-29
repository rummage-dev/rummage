package core

import (
	"strings"
	"testing"
	"testing/fstest"
)

func previewConfig(m fstest.MapFS) Config {
	cfg := newConfig(newTestFS(m), ModeFile)
	cfg.Preview = true
	return cfg
}

func TestPreviewLoadsWithPlaceholder(t *testing.T) {
	s := New(previewConfig(fstest.MapFS{"a.txt": {Data: []byte("AAA")}, "b.txt": {Data: []byte("BBB")}}))
	fx := s.Apply(LoadDir(s.cfg.FS, *s.Init().ReadDir))
	p := fx.Preview
	if p == nil || p.Entry.Name != "a.txt" || p.Width <= 0 || p.Height <= 0 {
		t.Fatalf("expected a preview load for a.txt, got %+v", fx)
	}
	if got := s.Frame().Preview.Text.String(); got != previewPlaceholder {
		t.Errorf("preview while loading = %q", got)
	}
	s.Apply(PreviewLoaded{Path: p.Entry.Path, Seq: p.Seq, Text: BuildPreview(s.cfg.FS, p.Entry, p.Height, false)})
	if got := s.Frame().Preview.Text.String(); !strings.Contains(got, "AAA") {
		t.Errorf("preview = %q", got)
	}
}

func TestPreviewDropsStaleResults(t *testing.T) {
	s := New(previewConfig(fstest.MapFS{"a.txt": {}, "b.txt": {}}))
	first := s.Apply(LoadDir(s.cfg.FS, *s.Init().ReadDir)).Preview
	toB := s.Apply(Key{Actions: ActDown}).Preview
	toA := s.Apply(Key{Actions: ActUp}).Preview

	for _, stale := range []*LoadPreview{toB, first} {
		s.Apply(PreviewLoaded{Path: stale.Entry.Path, Seq: stale.Seq, Text: Sanitize("STALE")})
		if got := s.Frame().Preview.Text.String(); got != previewPlaceholder {
			t.Errorf("stale result for %s seq %d shown: %q", stale.Entry.Path, stale.Seq, got)
		}
	}
	s.Apply(PreviewLoaded{Path: toA.Entry.Path, Seq: toA.Seq, Text: Sanitize("FRESH")})
	if got := s.Frame().Preview.Text.String(); got != "FRESH" {
		t.Errorf("latest result not shown: %q", got)
	}
}

func TestPreviewResize(t *testing.T) {
	cfg := previewConfig(fstest.MapFS{"a.txt": {}})
	cfg.Width, cfg.Height = 100, 30
	s := New(cfg)
	p := s.Apply(LoadDir(s.cfg.FS, *s.Init().ReadDir)).Preview
	s.Apply(PreviewLoaded{Path: p.Entry.Path, Seq: p.Seq, Text: Sanitize("BODY")})

	if fx := s.Apply(Resize{Width: 90, Height: 25}); fx.Preview != nil {
		t.Error("shrinking reloaded the preview")
	}
	f := s.Frame()
	if f.Preview.Text.String() != "BODY" || f.Preview.ClipWidth != f.Preview.Width || f.Preview.ClipHeight != f.Preview.Height {
		t.Errorf("shrink did not re-clip the cached preview: %+v", f.Preview)
	}
	if fx := s.Apply(Resize{Width: 140, Height: 40}); fx.Preview == nil {
		t.Error("growing did not reload the preview")
	}
	if fx := s.Apply(Resize{Width: 60, Height: 40}); fx.Preview != nil || s.Frame().Preview != nil {
		t.Error("a narrow terminal kept the pane")
	}
}

// TestPreviewClipLagsLayout records that opening a search, which takes a row
// from the list, keeps the preview clipped to the size of its last load or
// resize.
func TestPreviewClipLagsLayout(t *testing.T) {
	s := New(previewConfig(fstest.MapFS{"a.txt": {}}))
	p := s.Apply(LoadDir(s.cfg.FS, *s.Init().ReadDir)).Preview
	s.Apply(PreviewLoaded{Path: p.Entry.Path, Seq: p.Seq, Text: Sanitize("BODY")})
	s.Apply(Key{Actions: ActSearch})
	f := s.Frame()
	if f.Preview.ClipHeight != f.Preview.Height+1 {
		t.Errorf("clip height %d, pane height %d", f.Preview.ClipHeight, f.Preview.Height)
	}
}

func TestPreviewDisabled(t *testing.T) {
	s := New(newConfig(newTestFS(fstest.MapFS{"a.txt": {}}), ModeFile))
	if fx := s.Apply(LoadDir(s.cfg.FS, *s.Init().ReadDir)); fx.Preview != nil || s.Frame().Preview != nil {
		t.Error("preview loaded while disabled")
	}
}

func TestPreviewRawPassesThrough(t *testing.T) {
	s := New(previewConfig(fstest.MapFS{"a.txt": {}}))
	p := s.Apply(LoadDir(s.cfg.FS, *s.Init().ReadDir)).Preview
	raw := RawANSI("\x1b[31mred\x1b[0m")
	s.Apply(PreviewLoaded{Path: p.Entry.Path, Seq: p.Seq, Raw: raw})
	if got := s.Frame().Preview; got.Raw != raw || got.Text.String() != "" {
		t.Errorf("custom preview = %+v", got)
	}
}

func TestBuildPreview(t *testing.T) {
	fsys := newTestFS(fstest.MapFS{
		"note.txt":   {Data: []byte("line1\n\tline2"), Mode: 0o644},
		"bin.dat":    {Data: []byte("a\x00b")},
		"dir/x.txt":  {},
		"dir/y":      {},
		"dir/.h":     {},
		"dir/sub/z":  {},
		"many/a":     {},
		"many/b":     {},
		"many/c":     {},
		"many/d":     {},
		"many/e.txt": {},
	})
	entries := BuildEntries(fsys, ".", must(fsys.ReadDir(".")), false, nil, nil)
	byName := map[string]Entry{}
	for _, e := range entries {
		byName[e.Name] = e
	}

	cases := []struct {
		name   string
		height int
		want   []string
	}{
		{"note.txt", 10, []string{"note.txt\n-rw-r--r--  12 B\n\n", "line1\n\tline2"}},
		{"bin.dat", 10, []string{"(binary file)"}},
		{"dir", 10, []string{"dir/\n", "sub/\nx.txt\ny\n"}},
		{"many", 4, []string{"\n\n… +5 more"}},
		{"many", 5, []string{"a\n… +4 more"}},
		{"many", 8, []string{"a\nb\nc\nd\ne.txt\n"}},
	}
	for _, tc := range cases {
		got := BuildPreview(fsys, byName[tc.name], tc.height, false).String()
		for _, w := range tc.want {
			if !strings.Contains(got, w) {
				t.Errorf("preview of %s = %q, want it to contain %q", tc.name, got, w)
			}
		}
	}
	short := BuildPreview(fsys, byName["many"], 3, false).String()
	if _, body, ok := strings.Cut(short, "\n\n"); !ok || body != "" {
		t.Errorf("three-row preview = %q, want only the header", short)
	}
	if got := BuildPreview(fsys, byName["dir"], 10, true).String(); !strings.Contains(got, ".h\n") {
		t.Errorf("hidden child missing with showHidden: %q", got)
	}
	missing := Entry{Name: "gone", Path: "gone"}
	if got := BuildPreview(fsys, missing, 10, false).String(); !strings.Contains(got, "(cannot preview:") {
		t.Errorf("preview of a missing file = %q", got)
	}
	missing.IsDir = true
	if got := BuildPreview(fsys, missing, 10, false).String(); !strings.Contains(got, "(cannot read:") {
		t.Errorf("preview of a missing dir = %q", got)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
