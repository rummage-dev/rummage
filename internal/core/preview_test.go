package core

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

func previewConfig(m fstest.MapFS) Config {
	cfg := newConfig(newTestFS(m), ModeFile)
	cfg.Preview = true
	cfg.PreviewFrame = 2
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
	text, _ := BuildPreview(s.cfg.FS, p.Entry, p.Height, false)
	s.Apply(PreviewLoaded{Path: p.Entry.Path, Seq: p.Seq, Text: text})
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
	if f.Preview.Text.String() != "BODY" || f.Preview.Width >= p.Width || f.Preview.Height >= p.Height {
		t.Errorf("shrink did not re-clip the cached preview: %+v", f.Preview)
	}
	if fx := s.Apply(Resize{Width: 140, Height: 40}); fx.Preview == nil {
		t.Error("growing did not reload the preview")
	}
	if fx := s.Apply(Resize{Width: 60, Height: 40}); fx.Preview != nil || s.Frame().Preview != nil {
		t.Error("a narrow terminal kept the pane")
	}
}

// checkListing checks that a directory preview fits its pane and either lists
// all children or counts the ones it leaves out.
func checkListing(t *testing.T, when string, f Frame, children int) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(f.Preview.Text.String(), "\n"), "\n")
	if len(lines) > f.Preview.Height {
		t.Errorf("%s: %d lines in a pane of %d", when, len(lines), f.Preview.Height)
	}
	listed := lines[3:]
	if len(listed) == children {
		return
	}
	want := fmt.Sprintf("… +%d more", children-len(listed)+1)
	if got := listed[len(listed)-1]; got != want {
		t.Errorf("%s: last line %q, want %q", when, got, want)
	}
}

func TestPreviewFollowsPane(t *testing.T) {
	for _, children := range []int{3, 8, 9, 10, 40} {
		m := fstest.MapFS{"z.txt": {}}
		for i := range children {
			m[fmt.Sprintf("dir/c%02d", i)] = &fstest.MapFile{}
		}
		cfg := newConfig(writableFS{testFS: newTestFS(m)}, ModeFile)
		cfg.Interactive, cfg.Preview = true, true
		for height := 13; height < 24; height++ {
			cfg.Height = height
			d := newDriver(t, cfg)
			check := func(when string) {
				t.Helper()
				checkListing(t, fmt.Sprintf("%d children, height %d, %s", children, height, when), d.s.Frame(), children)
			}
			check("loaded")
			for _, a := range []Action{ActSearch, ActNewFile, ActNewFolder, ActDelete} {
				if fx := d.apply(Key{Actions: a}); !fx.none() {
					t.Errorf("opening a prompt asked for %+v", fx)
				}
				check("prompt open")
				if fx := d.apply(Key{Edit: EditEscape}); !fx.none() {
					t.Errorf("closing a prompt asked for %+v", fx)
				}
				check("prompt closed")
			}
			for h := height - 1; h >= 13; h-- {
				if fx := d.apply(Resize{Width: 100, Height: h}); !fx.none() {
					t.Errorf("shrinking asked for %+v", fx)
				}
				check(fmt.Sprintf("shrunk to %d", h))
			}
		}
	}
}

// TestPreviewReloadsAfterPrompt covers a preview built for the shorter pane
// beside an open prompt: closing the prompt reloads it, showing the old one
// until the result arrives.
func TestPreviewReloadsAfterPrompt(t *testing.T) {
	d := newDriver(t, previewConfig(fstest.MapFS{"a.txt": {Data: []byte("AAA")}, "b.txt": {Data: []byte("BBB")}}))
	d.press(ActSearch)
	d.typeText("b")
	open := d.s.Frame().Preview
	fx := d.apply(Key{Edit: EditEnter})
	if fx.Preview == nil || fx.Preview.Entry.Name != "b.txt" || fx.Preview.Height != open.Height+1 {
		t.Fatalf("closing the search asked for %+v", fx)
	}
	if got := d.s.Frame().Preview.Text; got != open.Text {
		t.Errorf("preview while reloading = %q", got.String())
	}
	d.run(fx)
	if fx := d.apply(Key{Edit: EditEscape}); !fx.none() {
		t.Errorf("another key asked for %+v", fx)
	}
}

func TestPreviewOneRowPerChild(t *testing.T) {
	fsys := newTestFS(fstest.MapFS{"dir\nx/a\nb": {}, "dir\nx/c": {}})
	dir := Entry{Name: "dir\nx", Path: "dir\nx", IsDir: true}
	if text, n := BuildPreview(fsys, dir, 10, false); strings.Count(text.String(), "\n") != previewHeaderRows+n {
		t.Errorf("preview of %d children = %q", n, text.String())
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
		got, _ := BuildPreview(fsys, byName[tc.name], tc.height, false)
		for _, w := range tc.want {
			if !strings.Contains(got.String(), w) {
				t.Errorf("preview of %s = %q, want it to contain %q", tc.name, got.String(), w)
			}
		}
	}
	short, _ := BuildPreview(fsys, byName["many"], 3, false)
	if _, body, ok := strings.Cut(short.String(), "\n\n"); !ok || body != "" {
		t.Errorf("three-row preview = %q, want only the header", short.String())
	}
	if got, _ := BuildPreview(fsys, byName["dir"], 10, true); !strings.Contains(got.String(), ".h\n") {
		t.Errorf("hidden child missing with showHidden: %q", got.String())
	}
	missing := Entry{Name: "gone", Path: "gone"}
	if got, _ := BuildPreview(fsys, missing, 10, false); !strings.Contains(got.String(), "(cannot preview:") {
		t.Errorf("preview of a missing file = %q", got.String())
	}
	missing.IsDir = true
	if got, _ := BuildPreview(fsys, missing, 10, false); !strings.Contains(got.String(), "(cannot read:") {
		t.Errorf("preview of a missing dir = %q", got.String())
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
