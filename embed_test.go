package finder_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	tea "charm.land/bubbletea/v2"
	finder "github.com/rummage-dev/rummage"
)

// loadEmbedded builds an embedded picker over dir and loads its entries.
func loadEmbedded(t *testing.T, dir string, opts ...finder.Option) finder.Model {
	t.Helper()
	all := append([]finder.Option{finder.WithStartDir(dir)}, opts...)
	m := finder.New(all...)
	updated, _ := m.Update(m.Init()())
	return updated
}

// drainDone runs cmd and returns the DoneMsg it produced, if any.
func drainDone(t *testing.T, cmd tea.Cmd) (finder.DoneMsg, bool) {
	t.Helper()
	if cmd == nil {
		return finder.DoneMsg{}, false
	}
	msg := cmd()
	done, ok := msg.(finder.DoneMsg)
	return done, ok
}

func TestEmbeddedSelectEmitsDoneMsgNotQuit(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "target.txt", "data")

	m := loadEmbedded(t, dir, finder.WithMode(finder.ModeFile))
	if m.State() != finder.StateBrowsing {
		t.Fatalf("expected StateBrowsing before selection, got %v", m.State())
	}

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated

	if m.State() != finder.StateSelected {
		t.Errorf("expected StateSelected after enter, got %v", m.State())
	}
	if !m.Done() {
		t.Error("expected Done() to be true after selection")
	}
	if got := m.SelectedPath(); got == "" {
		t.Error("expected a selected path")
	}

	done, ok := drainDone(t, cmd)
	if !ok {
		t.Fatal("expected a DoneMsg from the returned command")
	}
	if done.State != finder.StateSelected {
		t.Errorf("expected DoneMsg.State StateSelected, got %v", done.State)
	}
	if len(done.Paths) != 1 {
		t.Errorf("expected one path in DoneMsg, got %v", done.Paths)
	}
	// The command must not be tea.Quit (which would kill the parent program).
	if _, isQuit := cmd().(tea.QuitMsg); isQuit {
		t.Error("embedded picker must not return tea.Quit on selection")
	}
}

func TestEmbeddedCancel(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "a.txt", "x")

	m := loadEmbedded(t, dir)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	m = updated

	if m.State() != finder.StateCancelled {
		t.Errorf("expected StateCancelled after q, got %v", m.State())
	}
	if got := m.SelectedPath(); got != "" {
		t.Errorf("expected no selection after cancel, got %q", got)
	}
	done, ok := drainDone(t, cmd)
	if !ok || done.State != finder.StateCancelled {
		t.Errorf("expected DoneMsg{StateCancelled}, got %+v ok=%v", done, ok)
	}
}

func TestEmbeddedMultiSelect(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "a.txt", "x")
	createFile(t, dir, "b.txt", "x")

	m := loadEmbedded(t, dir, finder.WithMode(finder.ModeMultiple))

	// Toggle both files, then confirm with enter.
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	m = updated
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	m = updated

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated

	if m.State() != finder.StateSelected {
		t.Fatalf("expected StateSelected, got %v", m.State())
	}
	done, ok := drainDone(t, cmd)
	if !ok {
		t.Fatal("expected DoneMsg")
	}
	if len(done.Paths) != 2 {
		t.Errorf("expected 2 selected paths, got %v", done.Paths)
	}
}

func TestEmbeddedViewRendersAfterDone(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "target.txt", "data")

	m := loadEmbedded(t, dir, finder.WithMode(finder.ModeFile))
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated

	// Embedded picker does not blank its view on completion; the parent
	// controls when to stop rendering it.
	if plainView(m) == "" {
		t.Error("embedded picker should still render its view after selection")
	}
}

func TestStandaloneStillSelects(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "target.txt", "data")

	// NewModel without Embedded is the standalone path used by Pick*.
	opts := finder.DefaultOptions()
	opts.Mode = finder.ModeFile
	opts.StartDir = dir
	m := finder.NewModel(opts)
	updated, _ := m.Update(m.Init()())
	m = updated

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated

	if m.State() != finder.StateSelected {
		t.Errorf("expected StateSelected, got %v", m.State())
	}
	if m.SelectedPath() == "" {
		t.Error("expected a selected path in standalone mode")
	}
	// Standalone selection ends the program via tea.Quit.
	if cmd == nil {
		t.Fatal("expected a command from standalone selection")
	}
	if _, isQuit := cmd().(tea.QuitMsg); !isQuit {
		t.Error("standalone picker should return tea.Quit on selection")
	}
}

func TestNewTitleFollowsMode(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		mode finder.Mode
		want string
	}{
		{finder.ModeFile, "Select a file"},
		{finder.ModeFolder, "Select a folder"},
		{finder.ModeAny, "Select a file or folder"},
		{finder.ModeMultiple, "Select files"},
	}
	for _, c := range cases {
		view := plainView(loadEmbedded(t, dir, finder.WithMode(c.mode)))
		if title, _, _ := strings.Cut(view, "\n"); !strings.Contains(title, c.want) {
			t.Errorf("mode %v: title line %q, want it to contain %q", c.mode, title, c.want)
		}
	}

	view := plainView(loadEmbedded(t, dir, finder.WithTitle("Custom title"), finder.WithMode(finder.ModeFolder)))
	if title, _, _ := strings.Cut(view, "\n"); !strings.Contains(title, "Custom title") {
		t.Errorf("explicit WithTitle was overridden: title line %q", title)
	}
}

func TestWithEmbeddedOnNewModel(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "target.txt", "data")

	opts := finder.DefaultOptions()
	opts.StartDir = dir
	finder.WithEmbedded(true)(&opts)
	m := finder.NewModel(opts)
	updated, _ := m.Update(m.Init()())
	m = updated

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	done, ok := drainDone(t, cmd)
	if !ok {
		t.Fatal("expected a DoneMsg from a NewModel built with WithEmbedded(true)")
	}
	if done.State != finder.StateSelected {
		t.Errorf("expected DoneMsg.State StateSelected, got %v", done.State)
	}
}

func TestEmbeddedIgnoresKeysAfterDone(t *testing.T) {
	keys := []tea.KeyPressMsg{
		{Code: tea.KeyDown},
		{Code: tea.KeyUp},
		{Code: tea.KeyEnd},
		{Code: tea.KeyHome},
		{Code: tea.KeyEnter},
		{Code: tea.KeySpace, Text: " "},
		{Code: tea.KeyRight},
		{Code: tea.KeyLeft},
		{Code: 's', Text: "s"},
		{Code: 'q', Text: "q"},
		{Code: '.', Text: "."},
		{Code: 'd', Text: "d"},
		{Code: 'y', Text: "y"},
		{Code: 'n', Text: "n"},
		{Code: 'x', Text: "x"},
		{Code: tea.KeyEnter},
		{Code: '/', Text: "/"},
	}

	finishes := []struct {
		name  string
		key   tea.KeyPressMsg
		state finder.State
	}{
		{"selected", tea.KeyPressMsg{Code: tea.KeyEnter}, finder.StateSelected},
		{"cancelled", tea.KeyPressMsg{Code: 'q', Text: "q"}, finder.StateCancelled},
	}
	for _, f := range finishes {
		t.Run(f.name, func(t *testing.T) {
			dir := t.TempDir()
			createDir(t, dir, "sub")
			createFile(t, dir, "a.txt", "x")
			createFile(t, dir, "b.txt", "x")

			m := loadEmbedded(t, dir, finder.WithMode(finder.ModeAny), finder.WithInteractive(true))
			updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
			m = updated
			updated, cmd := m.Update(f.key)
			m = updated
			if _, ok := drainDone(t, cmd); !ok || m.State() != f.state {
				t.Fatalf("setup: state %v ok=%v, want %v with a DoneMsg", m.State(), ok, f.state)
			}
			want := m.SelectedPath()

			for _, k := range keys {
				updated, cmd := m.Update(k)
				m = updated
				if cmd != nil {
					t.Errorf("key %q after done returned a command", k.String())
				}
				if m.State() != f.state {
					t.Errorf("key %q after done changed state to %v", k.String(), m.State())
				}
				if got := m.SelectedPath(); got != want {
					t.Errorf("key %q after done changed SelectedPath from %q to %q", k.String(), want, got)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 3 {
				t.Errorf("keys after done changed the directory: %d entries, want 3", len(entries))
			}
		})
	}
}

func TestEmbeddedIgnoresDirReadAfterDone(t *testing.T) {
	dir := t.TempDir()
	createDir(t, dir, "sub")
	createFile(t, dir, "z.txt", "x")

	m := loadEmbedded(t, dir, finder.WithMode(finder.ModeFile))
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated
	updated, pending := m.Update(tea.KeyPressMsg{Code: '.', Text: "."})
	m = updated
	if pending == nil {
		t.Fatal("expected toggling hidden files to start a directory read")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated
	want := m.SelectedPath()
	if want == "" {
		t.Fatal("expected a selection")
	}

	updated, cmd := m.Update(pending())
	m = updated
	if cmd != nil {
		t.Error("directory read after done returned a command")
	}
	if got := m.SelectedPath(); got != want {
		t.Errorf("directory read after done changed SelectedPath from %q to %q", want, got)
	}
}

func TestModelKeepsOnlyLatestDirRead(t *testing.T) {
	for _, embedded := range []bool{true, false} {
		t.Run(fmt.Sprintf("embedded %v", embedded), func(t *testing.T) {
			dir := t.TempDir()
			createDir(t, dir, "sub")
			createFile(t, dir, "sub/inner.txt", "x")
			createFile(t, dir, "outer.txt", "x")
			opts := finder.DefaultOptions()
			opts.StartDir = dir
			opts.Embedded = embedded
			m := finder.NewModel(opts)

			shows := func(step, want, other string) {
				t.Helper()
				if v := plainView(m); !strings.Contains(v, want) || strings.Contains(v, other) {
					t.Fatalf("%s: want %s and not %s in:\n%s", step, want, other, v)
				}
			}

			first, second := m.Init(), m.Init()
			m, _ = m.Update(second())
			shows("second Init", "outer.txt", "inner.txt")
			m, _ = m.Update(first())
			shows("first Init", "outer.txt", "inner.txt")

			m, slow := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			m, back := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
			m, _ = m.Update(back())
			m, _ = m.Update(slow())
			shows("late read", "outer.txt", "inner.txt")

			stale := m.Init()
			m, open := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			m, _ = m.Update(m.Init()())
			shows("Init while a read is pending", "inner.txt", "outer.txt")
			m, _ = m.Update(open())
			m, _ = m.Update(stale())
			shows("Init from before navigating", "inner.txt", "outer.txt")

			createFile(t, dir, "sub/new.txt", "x")
			m, _ = m.Update(m.Init()())
			shows("Init as a refresh", "new.txt", "outer.txt")
		})
	}
}

func TestEmbeddedAppliesWindowSizeAfterDone(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "a.txt", "x")

	m := loadEmbedded(t, dir)
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated
	before := plainView(m)

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 30, Height: 12})
	m = updated
	if plainView(m) == before {
		t.Error("window size after done was not applied")
	}
}

func TestEmbeddedIgnoresPasteAfterDone(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "a.txt", "x")

	m := loadEmbedded(t, dir)
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	want := m.SelectedPath()
	if m.State() != finder.StateSelected || want == "" {
		t.Fatalf("setup: state %v, path %q", m.State(), want)
	}
	before := plainView(m)

	m, cmd := m.Update(tea.PasteMsg{Content: "zzz"})
	if cmd != nil {
		t.Error("paste after done returned a command")
	}
	if got := m.SelectedPath(); got != want {
		t.Errorf("paste after done changed SelectedPath from %q to %q", want, got)
	}
	if plainView(m) != before {
		t.Error("paste after done changed the view")
	}
}

// embedParent is a minimal parent program that embeds the picker, selects the
// highlighted entry once its preview is on screen, and quits on DoneMsg.
type embedParent struct {
	picker finder.Model
	sent   bool
	done   *finder.DoneMsg
}

func (p embedParent) Init() tea.Cmd { return p.picker.Init() }

func (p embedParent) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if done, ok := msg.(finder.DoneMsg); ok {
		p.done = &done
		return p, tea.Quit
	}
	var cmd tea.Cmd
	p.picker, cmd = p.picker.Update(msg)
	if !p.sent && strings.Contains(plainView(p.picker), "PREVIEW_BODY") {
		p.sent = true
		enter := func() tea.Msg { return tea.KeyPressMsg{Code: tea.KeyEnter} }
		return p, tea.Batch(cmd, enter)
	}
	return p, cmd
}

func (p embedParent) View() tea.View { return tea.NewView(p.picker.View()) }

// TestEmbeddedInProgram runs an embedded picker inside a parent Bubble Tea
// program and checks that its directory read and preview commands, and the
// DoneMsg, flow through the parent.
func TestEmbeddedInProgram(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	parent := embedParent{picker: finder.New(
		finder.WithFS(fstest.MapFS{"a.txt": {Data: []byte("PREVIEW_BODY")}}),
		finder.WithPreview(true),
	)}
	p := tea.NewProgram(parent,
		tea.WithContext(ctx),
		tea.WithInput(nil),
		tea.WithOutput(io.Discard),
		tea.WithWindowSize(120, 40),
	)
	final, err := p.Run()
	if err != nil {
		t.Fatalf("program: %v", err)
	}

	done := final.(embedParent).done
	if done == nil {
		t.Fatal("expected the parent to receive a DoneMsg")
	}
	if done.State != finder.StateSelected || len(done.Paths) != 1 || done.Paths[0] != "a.txt" {
		t.Errorf("DoneMsg = %+v, want StateSelected with [a.txt]", *done)
	}
}
