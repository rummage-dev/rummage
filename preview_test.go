package finder_test

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	finder "github.com/rummage-dev/rummage"
)

// loadPreview builds a model, sizes the terminal, and loads the start dir.
func loadPreview(t *testing.T, opts finder.Options, w, h int) finder.Model {
	t.Helper()
	m := finder.NewModel(opts)
	m = send(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	return send(t, m, m.Init()())
}

func previewOpts(dir string) finder.Options {
	opts := finder.DefaultOptions()
	opts.Mode = finder.ModeFile
	opts.StartDir = dir
	opts.Preview = true
	return opts
}

func TestPreviewOffByDefault(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "note.txt", "SECRET_PREVIEW_BODY")

	opts := finder.DefaultOptions()
	opts.Mode = finder.ModeFile
	opts.StartDir = dir
	m := loadPreview(t, opts, 120, 40)

	if strings.Contains(plainView(m), "SECRET_PREVIEW_BODY") {
		t.Error("file contents should not appear when preview is disabled")
	}
}

func TestPreviewTextFile(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "note.txt", "SECRET_PREVIEW_BODY")

	m := loadPreview(t, previewOpts(dir), 120, 40)

	if !strings.Contains(plainView(m), "SECRET_PREVIEW_BODY") {
		t.Errorf("expected file head in preview pane:\n%s", plainView(m))
	}
}

func TestPreviewUpdatesOnCursorMove(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "a.txt", "AAA_BODY")
	createFile(t, dir, "b.txt", "BBB_BODY")

	m := loadPreview(t, previewOpts(dir), 120, 40)
	if !strings.Contains(plainView(m), "AAA_BODY") {
		t.Fatalf("expected first file's preview:\n%s", plainView(m))
	}

	// Move down to b.txt.
	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	view := plainView(m)
	if !strings.Contains(view, "BBB_BODY") {
		t.Errorf("expected preview to update to second file:\n%s", view)
	}
	if strings.Contains(view, "AAA_BODY") {
		t.Error("expected previous file's preview to be replaced")
	}
}

func TestPreviewDirectoryListing(t *testing.T) {
	dir := t.TempDir()
	createDir(t, dir, "sub")
	createFile(t, filepath.Join(dir, "sub"), "CHILD_ENTRY.txt", "x")

	m := loadPreview(t, previewOpts(dir), 120, 40)

	// Cursor starts on "sub/" (directories sort first); its preview lists
	// the child.
	if !strings.Contains(plainView(m), "CHILD_ENTRY.txt") {
		t.Errorf("expected directory listing in preview:\n%s", plainView(m))
	}
}

func TestPreviewDirectoryOverflow(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithFS(fstest.MapFS{
		"sub/a.txt": {}, "sub/b.txt": {}, "sub/c.txt": {}, "sub/.hidden": {},
	})(&opts)
	opts.Preview = true
	opts.Height = 5 // three header rows, one child and the count

	view := plainView(loadPreview(t, opts, 120, 40))
	if !strings.Contains(view, "a.txt") || !strings.Contains(view, "… +2 more") || strings.Contains(view, "b.txt") {
		t.Errorf("expected one child and the remaining count in the preview pane:\n%s", view)
	}
}

func TestPreviewBinaryFile(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "bin.dat", "abc\x00\x01\x02def")

	m := loadPreview(t, previewOpts(dir), 120, 40)

	if !strings.Contains(plainView(m), "(binary file)") {
		t.Errorf("expected binary-file notice in preview:\n%s", plainView(m))
	}
}

func TestPreviewCustomFunc(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "note.txt", "ignored")

	opts := previewOpts(dir)
	opts.PreviewFunc = func(e finder.FileEntry, _, _ int) string {
		return "CUSTOM::" + e.Name
	}
	m := loadPreview(t, opts, 120, 40)

	if !strings.Contains(plainView(m), "CUSTOM::note.txt") {
		t.Errorf("expected custom preview output:\n%s", plainView(m))
	}
}

func TestPreviewEnabledByOptions(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "note.txt", "SECRET_PREVIEW_BODY")

	opts := finder.DefaultOptions()
	opts.StartDir = dir
	finder.WithPreview(true)(&opts)
	if m := loadPreview(t, opts, 120, 40); !strings.Contains(plainView(m), "SECRET_PREVIEW_BODY") {
		t.Errorf("WithPreview(true) should show the built-in preview:\n%s", plainView(m))
	}

	opts = finder.DefaultOptions()
	opts.StartDir = dir
	finder.WithPreviewFunc(func(e finder.FileEntry, _, _ int) string {
		return "OPTION_PREVIEW::" + e.Name
	})(&opts)
	if m := loadPreview(t, opts, 120, 40); !strings.Contains(plainView(m), "OPTION_PREVIEW::note.txt") {
		t.Errorf("WithPreviewFunc should enable the pane and use the custom renderer:\n%s", plainView(m))
	}
}

// TestPreviewStableHeight guards against the layout jumping as the selection
// moves between short and long previews: the rendered view must keep a constant
// height.
func TestPreviewStableHeight(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "a_long.txt", strings.Repeat("x\n", 200))
	createFile(t, dir, "b_short.txt", "one line")

	m := loadPreview(t, previewOpts(dir), 100, 24)
	tall := strings.Count(plainView(m), "\n") // cursor on a_long.txt

	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	short := strings.Count(plainView(m), "\n") // cursor on b_short.txt

	if tall != short {
		t.Errorf("view height changed with selection (%d vs %d lines) — preview pane is jumping", tall, short)
	}
}

// TestPreviewFitsTerminalWhileScrolling reproduces the "jumping" report: with a
// scrollable list and a narrow terminal (where the help bar wraps), holding the
// down arrow must not produce frames taller than the terminal, and the frame
// height must stay constant.
func TestPreviewFitsTerminalWhileScrolling(t *testing.T) {
	dir := t.TempDir()
	for i := range 40 {
		// Vary content length so previews differ in height.
		body := strings.Repeat("x\n", (i*9)%150)
		createFile(t, dir, fmt.Sprintf("file_%02d.txt", i), body)
	}

	const height = 24
	m := loadPreview(t, previewOpts(dir), 60, height) // narrow → help bar wraps

	first := strings.Count(plainView(m), "\n") + 1
	for i := range 40 {
		n := strings.Count(plainView(m), "\n") + 1
		if n > height {
			t.Fatalf("frame %d is %d lines, exceeds terminal height %d (would scroll/jump)", i, n, height)
		}
		if n != first {
			t.Fatalf("frame %d height %d != initial %d (layout jumping)", i, n, first)
		}
		m = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	}
}

// TestViewNeverWrapsOrOverflows guards the terminal-corruption fix: no rendered
// line may exceed the terminal width (which the terminal would wrap into extra
// rows, e.g. a long title), and the frame must not exceed the terminal height —
// at any size, including very small ones.
func TestViewNeverWrapsOrOverflows(t *testing.T) {
	dir := t.TempDir()
	for i := range 40 {
		createFile(t, dir, fmt.Sprintf("file_%02d.txt", i), strings.Repeat("x\n", (i*9)%150))
	}

	sizes := []struct{ w, h int }{{100, 24}, {60, 24}, {40, 20}, {30, 15}}
	for _, s := range sizes {
		opts := previewOpts(dir)
		opts.Title = "Pick a file (→/l to enter dirs, / to search)" // long, multibyte
		m := loadPreview(t, opts, s.w, s.h)

		for i := range 40 {
			lines := strings.Split(plainView(m), "\n")
			if len(lines) > s.h {
				t.Errorf("%dx%d frame %d: %d rows exceeds height %d", s.w, s.h, i, len(lines), s.h)
			}
			for _, ln := range lines {
				if w := lipgloss.Width(ln); w > s.w {
					t.Errorf("%dx%d frame %d: line width %d exceeds %d: %q", s.w, s.h, i, w, s.w, ln)
				}
			}
			m = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
		}
	}
}

// TestPreviewKeepsListHeight checks that the preview is never taller than the
// list beside it, and that a cut-off directory listing counts the rest, while
// prompts open and close and after the terminal shrinks.
func TestPreviewKeepsListHeight(t *testing.T) {
	dir := t.TempDir()
	createDir(t, dir, "sub")
	for i := range 40 {
		createFile(t, filepath.Join(dir, "sub"), fmt.Sprintf("child_%02d", i), "")
		createFile(t, dir, fmt.Sprintf("file_%02d.txt", i), strings.Repeat(strings.Repeat("x", 200)+"\n", 60))
	}

	check := func(when string, m finder.Model, rows int, listing bool) {
		t.Helper()
		var pane []string
		for ln := range strings.Lines(plainView(m)) {
			list, preview, ok := strings.Cut(ln, "│")
			if !ok {
				continue
			}
			if strings.TrimSpace(list) == "" {
				t.Errorf("%s: preview row without a list row:\n%s", when, plainView(m))
				return
			}
			pane = append(pane, strings.TrimSpace(preview))
		}
		if len(pane) != rows {
			t.Errorf("%s: %d preview rows, want %d:\n%s", when, len(pane), rows, plainView(m))
			return
		}
		if want := fmt.Sprintf("… +%d more", 40-(rows-4)); listing && pane[rows-1] != want {
			t.Errorf("%s: last preview row %q, want %q", when, pane[rows-1], want)
		}
	}

	custom := func(finder.FileEntry, int, int) string {
		return strings.Repeat(strings.Repeat("y", 200)+"\n", 60)
	}
	for _, tc := range []struct {
		name string
		down int
		fn   finder.PreviewFunc
	}{{"directory", 0, nil}, {"file", 1, nil}, {"custom", 0, custom}} {
		t.Run(tc.name, func(t *testing.T) {
			opts := previewOpts(dir)
			opts.Interactive = true
			opts.PreviewFunc = tc.fn
			m := loadPreview(t, opts, 120, 24)
			for range tc.down {
				m = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
			}
			listing := tc.name == "directory"
			check("loaded", m, 15, listing)
			for _, k := range []string{"/", "n", "N", "d"} {
				var cmd tea.Cmd
				if m, cmd = m.Update(runes(k)); cmd != nil {
					t.Errorf("%s returned a command", k)
				}
				check("at the "+k+" prompt", m, 14, listing)
				m = send(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
				check("after the "+k+" prompt", m, 15, listing)
			}
			for _, h := range []int{20, 14} {
				var cmd tea.Cmd
				if m, cmd = m.Update(tea.WindowSizeMsg{Width: 120, Height: h}); cmd != nil {
					t.Errorf("shrinking to %d rows returned a command", h)
				}
				check(fmt.Sprintf("shrunk to %d rows", h), m, h-9, listing)
			}
		})
	}
}

func TestPreviewCustomBorderFitsWidth(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "note.txt", strings.Repeat("x", 200))

	for _, padding := range []int{0, 1, 2} {
		opts := previewOpts(dir)
		styles := finder.DefaultStyles()
		styles.PreviewBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, padding)
		opts.Styles = &styles
		view := plainView(loadPreview(t, opts, 100, 20))
		for _, want := range []string{"╮", "…" + strings.Repeat(" ", padding) + "│", "╯"} {
			if !strings.Contains(view, want) {
				t.Errorf("padding %d: %q is cut off:\n%s", padding, want, view)
			}
		}
	}
}

func TestPreviewHiddenOnNarrowTerminal(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "note.txt", "SECRET_PREVIEW_BODY")

	// Width below previewMinTotalWidth (80) — pane must be suppressed.
	m := loadPreview(t, previewOpts(dir), 50, 40)

	view := plainView(m)
	if strings.Contains(view, "SECRET_PREVIEW_BODY") {
		t.Error("preview should be hidden on a narrow terminal")
	}
	if !strings.Contains(view, "note.txt") {
		t.Errorf("file list should still render on a narrow terminal:\n%s", view)
	}
}

// countingFS counts the files opened through it.
type countingFS struct {
	finder.FileSystem
	opens int
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.opens++
	return c.FileSystem.Open(name)
}

func TestPreviewShowsPlaceholderWhileLoading(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "a.txt", "AAA_BODY")
	createFile(t, dir, "b.txt", "BBB_BODY")

	m := loadPreview(t, previewOpts(dir), 120, 40)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated
	if cmd == nil {
		t.Fatal("expected a command loading the preview")
	}
	view := plainView(m)
	if !strings.Contains(view, "Loading…") {
		t.Errorf("expected the placeholder before the preview arrives:\n%s", view)
	}
	if strings.Contains(view, "AAA_BODY") || strings.Contains(view, "BBB_BODY") {
		t.Errorf("expected no file contents before the preview arrives:\n%s", view)
	}

	updated, _ = m.Update(cmd())
	m = updated
	view = plainView(m)
	if !strings.Contains(view, "BBB_BODY") || strings.Contains(view, "Loading…") {
		t.Errorf("expected the loaded preview to replace the placeholder:\n%s", view)
	}
}

func TestPreviewDropsStaleResult(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "a.txt", "AAA_BODY")
	createFile(t, dir, "b.txt", "BBB_BODY")

	m := loadPreview(t, previewOpts(dir), 120, 40)
	updated, loadB := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated
	updated, loadA := m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	m = updated

	// b.txt's preview arrives after the cursor has moved back to a.txt.
	updated, _ = m.Update(loadB())
	m = updated
	if view := plainView(m); strings.Contains(view, "BBB_BODY") {
		t.Fatalf("stale preview for b.txt was shown while a.txt is highlighted:\n%s", view)
	}

	updated, _ = m.Update(loadA())
	m = updated
	if view := plainView(m); !strings.Contains(view, "AAA_BODY") {
		t.Errorf("expected a.txt's preview:\n%s", view)
	}
}

func TestPreviewResizeReloadsOnlyWhenGrowing(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithFS(fstest.MapFS{"note.txt": {Data: []byte("NOTE_BODY")}})(&opts)
	finder.WithPreview(true)(&opts)
	cfs := &countingFS{FileSystem: opts.FS}
	opts.FS = cfs

	m := loadPreview(t, opts, 90, 24)
	if cfs.opens != 1 {
		t.Fatalf("expected one open to load the preview, got %d", cfs.opens)
	}

	updated, cmd := m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m = updated
	if cmd == nil {
		t.Fatal("enlarging the terminal did not reload the preview")
	}
	updated, _ = m.Update(cmd())
	m = updated
	if cfs.opens != 2 {
		t.Errorf("expected a second open after enlarging, got %d", cfs.opens)
	}

	for _, s := range []struct{ w, h int }{{140, 40}, {120, 40}, {100, 30}} {
		updated, cmd := m.Update(tea.WindowSizeMsg{Width: s.w, Height: s.h})
		m = updated
		if cmd != nil {
			t.Errorf("resize to %dx%d returned a command", s.w, s.h)
		}
		if view := plainView(m); !strings.Contains(view, "NOTE_BODY") {
			t.Errorf("expected the cached preview after resizing to %dx%d:\n%s", s.w, s.h, view)
		}
	}
	if cfs.opens != 2 {
		t.Errorf("shrinking re-read the file: %d opens", cfs.opens)
	}
}

func TestPreviewLoadsWhenPaneAppears(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "note.txt", "SECRET_PREVIEW_BODY")

	m := loadPreview(t, previewOpts(dir), 50, 40)
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})

	if view := plainView(m); !strings.Contains(view, "SECRET_PREVIEW_BODY") {
		t.Errorf("expected the preview once the terminal is wide enough:\n%s", view)
	}
}

func TestPreviewFuncRunsInCommand(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "a.txt", "x")
	createFile(t, dir, "b.txt", "x")

	calls := 0
	opts := previewOpts(dir)
	opts.PreviewFunc = func(e finder.FileEntry, _, _ int) string {
		calls++
		return "CUSTOM::" + e.Name
	}
	m := loadPreview(t, opts, 120, 40)
	calls = 0

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated
	if calls != 0 {
		t.Fatalf("PreviewFunc ran inside Update (%d calls)", calls)
	}
	if cmd == nil {
		t.Fatal("expected a command running the PreviewFunc")
	}

	updated, _ = m.Update(cmd())
	m = updated
	if calls != 1 {
		t.Errorf("expected PreviewFunc to run once in the command, got %d calls", calls)
	}
	if view := plainView(m); !strings.Contains(view, "CUSTOM::b.txt") {
		t.Errorf("expected the custom preview:\n%s", view)
	}
}

func TestPreviewDropsOlderResultForSamePath(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "note.txt", "OLD_BODY")

	m := finder.NewModel(previewOpts(dir))
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})

	updated, first := m.Update(m.Init()())
	m = updated
	older := first()

	createFile(t, dir, "note.txt", "NEW_BODY")
	updated, second := m.Update(m.Init()())
	m = updated

	updated, _ = m.Update(second())
	m = updated
	updated, _ = m.Update(older)
	m = updated

	view := plainView(m)
	if strings.Contains(view, "OLD_BODY") {
		t.Fatalf("an older preview for the same path replaced the latest one:\n%s", view)
	}
	if !strings.Contains(view, "NEW_BODY") {
		t.Errorf("expected the latest preview:\n%s", view)
	}
}
