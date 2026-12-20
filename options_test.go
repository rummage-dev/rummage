package finder_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	finder "github.com/rummage-dev/rummage"
)

func TestDefaultOptions(t *testing.T) {
	opts := finder.DefaultOptions()

	if opts.StartDir == "" {
		t.Error("expected StartDir to be set")
	}
	if opts.ShowHidden {
		t.Error("expected ShowHidden to default to false")
	}
	if opts.Mode != finder.ModeFile {
		t.Errorf("expected Mode to be ModeFile, got %d", opts.Mode)
	}
	if opts.Title == "" {
		t.Error("expected Title to be set")
	}
	if !opts.FuzzySearch {
		t.Error("expected FuzzySearch to default to true")
	}
}

func TestWithFuzzySearch(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithFuzzySearch(false)(&opts)

	if opts.FuzzySearch {
		t.Error("expected FuzzySearch to be false after WithFuzzySearch(false)")
	}
}

func TestWithStartDir(t *testing.T) {
	dir := t.TempDir()
	opts := finder.DefaultOptions()
	finder.WithStartDir(dir)(&opts)

	if opts.StartDir != dir {
		t.Errorf("expected StartDir %s, got %s", dir, opts.StartDir)
	}
}

func TestWithFilter(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithFilter("*.go", "*.txt")(&opts)

	if len(opts.Filters) != 2 {
		t.Fatalf("expected 2 filters, got %d", len(opts.Filters))
	}
	if opts.Filters[0] != "*.go" || opts.Filters[1] != "*.txt" {
		t.Errorf("unexpected filters: %v", opts.Filters)
	}
}

func TestWithExtensions(t *testing.T) {
	opts := finder.DefaultOptions()
	// Mixed input forms: bare, dotted, glob-prefixed, mixed case, and blanks.
	finder.WithExtensions("pdf", ".DocX", "*.doc", "  ", "")(&opts)

	want := []string{".pdf", ".docx", ".doc"}
	if len(opts.Extensions) != len(want) {
		t.Fatalf("expected %d extensions, got %d (%v)", len(want), len(opts.Extensions), opts.Extensions)
	}
	for i, w := range want {
		if opts.Extensions[i] != w {
			t.Errorf("extension %d = %q, want %q", i, opts.Extensions[i], w)
		}
	}
}

func TestWithHidden(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithHidden(true)(&opts)

	if !opts.ShowHidden {
		t.Error("expected ShowHidden to be true")
	}
}

func TestWithTitle(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithTitle("Pick something")(&opts)

	if opts.Title != "Pick something" {
		t.Errorf("expected title 'Pick something', got %q", opts.Title)
	}
}

func TestWithHeight(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithHeight(20)(&opts)

	if opts.Height != 20 {
		t.Errorf("expected height 20, got %d", opts.Height)
	}
}

func TestWithMode(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithMode(finder.ModeFolder)(&opts)

	if opts.Mode != finder.ModeFolder {
		t.Errorf("expected ModeFolder, got %d", opts.Mode)
	}
}

func TestWithInteractive(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithInteractive(true)(&opts)

	if !opts.Interactive {
		t.Error("expected Interactive to be true")
	}
}

func TestWithExpandSymlinks(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithExpandSymlinks(true)(&opts)

	if !opts.ExpandSymlinks {
		t.Error("expected ExpandSymlinks to be true")
	}
}

func TestWithEmbedded(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithEmbedded(true)(&opts)
	if !opts.Embedded {
		t.Error("expected Embedded to be true")
	}
	finder.WithEmbedded(false)(&opts)
	if opts.Embedded {
		t.Error("expected Embedded to be false")
	}
}

func TestWithPreview(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithPreview(true)(&opts)
	if !opts.Preview {
		t.Error("expected Preview to be true")
	}
	finder.WithPreview(false)(&opts)
	if opts.Preview {
		t.Error("expected Preview to be false")
	}
}

func TestWithPreviewFunc(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithPreviewFunc(func(finder.FileEntry, int, int) string { return "x" })(&opts)
	if opts.PreviewFunc == nil {
		t.Error("expected PreviewFunc to be set")
	}
	if !opts.Preview {
		t.Error("expected WithPreviewFunc to enable the preview pane")
	}

	opts = finder.DefaultOptions()
	finder.WithPreviewFunc(nil)(&opts)
	if opts.PreviewFunc != nil || !opts.Preview {
		t.Errorf("WithPreviewFunc(nil): PreviewFunc set=%v, Preview=%v; want unset and enabled", opts.PreviewFunc != nil, opts.Preview)
	}
}

func TestWithKeyMapOption(t *testing.T) {
	km := finder.DefaultKeyMap()
	opts := finder.DefaultOptions()
	finder.WithKeyMap(km)(&opts)

	if opts.KeyMap == nil {
		t.Error("expected KeyMap to be set")
	}
}

func TestWithStylesOption(t *testing.T) {
	s := finder.DefaultStyles()
	opts := finder.DefaultOptions()
	finder.WithStyles(s)(&opts)

	if opts.Styles == nil {
		t.Error("expected Styles to be set")
	}
}

func TestWithKeyMap(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "file.txt", "data")

	// Custom keymap: use 'x' for cancel instead of 'q'.
	km := finder.DefaultKeyMap()
	km.Cancel = key.NewBinding(
		key.WithKeys("x"),
		key.WithHelp("x", "exit"),
	)

	opts := finder.DefaultOptions()
	opts.Mode = finder.ModeFile
	opts.StartDir = dir
	opts.KeyMap = &km
	m := finder.NewModel(opts)

	// Load entries.
	cmd := m.Init()
	msg := cmd()
	updated, _ := m.Update(msg)
	m = updated.(finder.Model)

	// 'q' should NOT quit (we rebound cancel to 'x').
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = updated.(finder.Model)

	// Should still be running (view should have content).
	view := m.View()
	if view == "" {
		t.Error("'q' should not quit when cancel is rebound to 'x'")
	}

	// Verify the help bar shows the custom key.
	if !strings.Contains(view, "x") {
		t.Error("expected custom key 'x' in help bar")
	}
}

func TestWithKeyMapCustomSelectKey(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "target.txt", "data")

	// Custom keymap: use 'f' for select instead of 'enter'.
	km := finder.DefaultKeyMap()
	km.Select = key.NewBinding(
		key.WithKeys("f"),
		key.WithHelp("f", "pick"),
	)

	opts := finder.DefaultOptions()
	opts.Mode = finder.ModeFile
	opts.StartDir = dir
	opts.KeyMap = &km
	m := finder.NewModel(opts)

	cmd := m.Init()
	msg := cmd()
	updated, _ := m.Update(msg)
	m = updated.(finder.Model)

	// 'f' should select the file.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	m = updated.(finder.Model)

	selected := m.SelectedPath()
	if selected == "" {
		t.Error("custom select key 'f' should have selected the file")
	}
}
