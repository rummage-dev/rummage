package finder_test

import (
	"io/fs"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	finder "github.com/rummage-dev/rummage"
)

func sampleFS() fstest.MapFS {
	return fstest.MapFS{
		"alpha.go":     {Data: []byte("package main")},
		"beta.txt":     {Data: []byte("hello")},
		"sub/inner.go": {Data: []byte("inner")},
	}
}

// newFSModel builds a picker over a custom filesystem and loads the root.
func newFSModel(t *testing.T, fsys fs.FS, mode finder.Mode, interactive bool) finder.Model {
	t.Helper()
	opts := finder.DefaultOptions()
	opts.Mode = mode
	opts.Interactive = interactive
	finder.WithFS(fsys)(&opts)
	m := finder.NewModel(opts)
	updated, _ := m.Update(m.Init()())
	return updated
}

func send(t *testing.T, m finder.Model, msg tea.Msg) finder.Model {
	t.Helper()
	updated, cmd := m.Update(msg)
	m = updated
	if cmd != nil {
		if next := cmd(); next != nil {
			updated, _ = m.Update(next)
			m = updated
		}
	}
	return m
}

// plainView renders m without its styling. Lip Gloss always emits SGR
// sequences, which would otherwise split text such as match-highlighted names.
func plainView(m finder.Model) string {
	return ansi.Strip(m.View())
}

func TestFSNavigationAndSelection(t *testing.T) {
	m := newFSModel(t, sampleFS(), finder.ModeFile, false)

	view := plainView(m)
	for _, want := range []string{"alpha.go", "beta.txt", "sub/"} {
		if !strings.Contains(view, want) {
			t.Errorf("root view missing %q:\n%s", want, view)
		}
	}

	// "sub" sorts first (directories before files); navigate into it.
	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyRight})
	view = plainView(m)
	if !strings.Contains(view, "inner.go") {
		t.Errorf("expected inner.go after entering sub:\n%s", view)
	}
	if !strings.Contains(view, "/sub") {
		t.Errorf("expected breadcrumb '/sub' after entering sub:\n%s", view)
	}

	// Select the file.
	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := m.SelectedPath(); got != "sub/inner.go" {
		t.Errorf("expected selection sub/inner.go, got %q", got)
	}
}

func TestFSBackNavigation(t *testing.T) {
	m := newFSModel(t, sampleFS(), finder.ModeFile, false)

	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyRight}) // into sub
	if !strings.Contains(plainView(m), "/sub") {
		t.Fatal("expected to be inside sub")
	}

	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyEscape}) // back to root
	view := plainView(m)
	if !strings.Contains(view, "alpha.go") || !strings.Contains(view, "sub/") {
		t.Errorf("expected root contents after going back:\n%s", view)
	}
}

func TestFSReadOnlyInteractiveDegrades(t *testing.T) {
	m := newFSModel(t, sampleFS(), finder.ModeFile, true)

	// 'n' would normally open the new-file prompt; on a read-only FS it must
	// not, and should report the read-only status instead.
	m = send(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	view := plainView(m)
	if strings.Contains(view, "New file:") {
		t.Error("read-only FS should not open the new-file prompt")
	}
	if !strings.Contains(strings.ToLower(view), "read-only") {
		t.Errorf("expected read-only status message:\n%s", view)
	}
}

func TestFSFuzzySearch(t *testing.T) {
	m := newFSModel(t, sampleFS(), finder.ModeFile, false)

	// "aph" is a fuzzy subsequence of alpha.go but not beta.txt.
	m = typeSearch(t, m, "aph")
	view := plainView(m)
	if !strings.Contains(view, "alpha.go") {
		t.Error("expected alpha.go to fuzzy-match 'aph' on a custom FS")
	}
	if strings.Contains(view, "beta.txt") {
		t.Error("expected beta.txt to be filtered out")
	}
}

func TestFSPreviewReadsFile(t *testing.T) {
	opts := finder.DefaultOptions()
	finder.WithFS(sampleFS())(&opts)
	finder.WithPreview(true)(&opts)
	m := finder.NewModel(opts)
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(t, m, m.Init()())

	// Entries are sub/, alpha.go, beta.txt; move off the directory onto alpha.go.
	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	if view := plainView(m); !strings.Contains(view, "package main") {
		t.Errorf("expected alpha.go contents in the preview pane:\n%s", view)
	}
}

// absFS is a FileSystem with absolute, slash-separated paths, like an SFTP
// backend. It rejects relative paths, so a start directory rewritten with io/fs
// rules fails to read.
type absFS struct{ files fstest.MapFS }

func (a absFS) rel(name string) (string, error) {
	if !strings.HasPrefix(name, "/") {
		return "", &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "/" {
		return ".", nil
	}
	return name[1:], nil
}

func (a absFS) Open(name string) (fs.File, error) {
	r, err := a.rel(name)
	if err != nil {
		return nil, err
	}
	return a.files.Open(r)
}

func (a absFS) ReadDir(name string) ([]fs.DirEntry, error) {
	r, err := a.rel(name)
	if err != nil {
		return nil, err
	}
	return a.files.ReadDir(r)
}

func (absFS) Parent(p string) string       { return path.Dir(p) }
func (absFS) Base(p string) string         { return path.Base(p) }
func (absFS) Join(dir, name string) string { return path.Join(dir, name) }
func (absFS) Display(p string) string      { return p }
func (absFS) Root() string                 { return "/" }

func sampleAbsFS() absFS {
	return absFS{files: fstest.MapFS{
		"etc/hosts":            {Data: []byte("x")},
		"home/user/notes.txt":  {Data: []byte("x")},
		"home/user/docs/a.txt": {Data: []byte("x")},
	}}
}

// startDir returns the directory a picker built from opts starts in, read back
// by selecting the current directory.
func startDir(t *testing.T, opts finder.Options) string {
	t.Helper()
	opts.Mode = finder.ModeAny
	m := finder.NewModel(opts)
	m = send(t, m, m.Init()())
	m = send(t, m, tea.KeyPressMsg{Code: 's', Text: "s"})
	return m.SelectedPath()
}

func TestCustomFSStartDir(t *testing.T) {
	wd := finder.DefaultOptions().StartDir
	cases := []struct {
		name string
		set  func(*finder.Options)
		want string
	}{
		{"default", func(*finder.Options) {}, "/"},
		{"empty", func(o *finder.Options) { o.StartDir = "" }, "/"},
		{"WithStartDir", finder.WithStartDir("/home/user"), "/home/user"},
		{"field", func(o *finder.Options) { o.StartDir = "/home/user/docs" }, "/home/user/docs"},
		{"WithStartDir working directory", finder.WithStartDir(wd), wd},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			opts := finder.DefaultOptions()
			opts.FS = sampleAbsFS()
			c.set(&opts)
			if got := startDir(t, opts); got != c.want {
				t.Errorf("started in %q, want %q", got, c.want)
			}
		})
	}
}

func TestCustomFSStartDirWithoutDefaults(t *testing.T) {
	if got := startDir(t, finder.Options{FS: sampleAbsFS()}); got != "/" {
		t.Errorf("started in %q, want the root", got)
	}
	opts := finder.Options{FS: sampleAbsFS(), StartDir: "/etc"}
	if got := startDir(t, opts); got != "/etc" {
		t.Errorf("started in %q, want /etc", got)
	}
}

func TestCustomFSAbsoluteStartDirNavigation(t *testing.T) {
	opts := finder.DefaultOptions()
	opts.FS = sampleAbsFS()
	finder.WithStartDir("/home/user")(&opts)
	m := finder.NewModel(opts)
	m = send(t, m, m.Init()())
	if err := m.Err(); err != nil {
		t.Fatalf("reading the start directory: %v", err)
	}

	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := m.SelectedPath(); got != "/home/user/notes.txt" {
		t.Errorf("selected %q, want /home/user/notes.txt", got)
	}
}

func TestWithFSStartDirKeepsFSRules(t *testing.T) {
	cases := []struct {
		name string
		dir  string
		want string
	}{
		{"default", "", "."},
		{"relative", "sub", "sub"},
		{"trailing slash", "sub/", "sub"},
		{"absolute OS path", t.TempDir(), "."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			opts := finder.DefaultOptions()
			finder.WithFS(sampleFS())(&opts)
			if c.dir != "" {
				finder.WithStartDir(c.dir)(&opts)
			}
			if got := startDir(t, opts); got != c.want {
				t.Errorf("started in %q, want %q", got, c.want)
			}
		})
	}
}
