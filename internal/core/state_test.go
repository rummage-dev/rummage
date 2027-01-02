package core

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"
)

// newConfig returns a config over fsys whose help items measure their plain
// text.
func newConfig(fsys FileSystem, mode Mode) Config {
	item := func(k string) HelpItem { return HelpItem{Key: k, Desc: "do " + k} }
	return Config{
		FS:          fsys,
		Dir:         fsys.Root(),
		Mode:        mode,
		Title:       "Pick",
		FuzzySearch: true,
		Help: HelpKeys{
			Select: item("enter"), Navigate: item("right"), SelectDir: item("s"),
			Toggle: item("space"), ToggleAll: item("ctrl+a"), Back: item("left"),
			Search: item("/"), Hidden: item("."), NewFile: item("n"),
			NewFolder: item("N"), Delete: item("d"), Cancel: item("q"),
		},
		HelpWidth: func(it HelpItem) int {
			return utf8.RuneCountInString(it.Key) + 1 + utf8.RuneCountInString(it.Desc)
		},
		HelpSepWidth: 3,
		Width:        120,
		Height:       40,
	}
}

// driver applies events to a State and performs the effects they ask for the
// way the adapter does, except that reads and previews run at once.
type driver struct {
	t    *testing.T
	s    State
	fsys FileSystem
	// finished counts Finish effects.
	finished int
}

func newDriver(t *testing.T, cfg Config) *driver {
	t.Helper()
	d := &driver{t: t, s: New(cfg), fsys: cfg.FS}
	d.run(d.s.Init())
	return d
}

func (d *driver) apply(ev Event) Effects {
	d.t.Helper()
	fx := d.s.Apply(ev)
	if fx.Write != nil {
		done := WriteDone{Err: d.write(*fx.Write)}
		if done.Err != nil {
			done.Gone = Gone(d.fsys, fx.Write.Selected)
		}
		fx = d.s.Apply(done)
	}
	return fx
}

func (d *driver) send(ev Event) {
	d.t.Helper()
	d.run(d.apply(ev))
}

func (d *driver) run(fx Effects) {
	d.t.Helper()
	switch {
	case fx.Finish:
		d.finished++
	case fx.ReadDir != nil:
		d.send(LoadDir(d.fsys, *fx.ReadDir))
	case fx.Preview != nil:
		p := fx.Preview
		text, children := BuildPreview(d.fsys, p.Entry, p.Height, p.ShowHidden)
		d.send(PreviewLoaded{Path: p.Entry.Path, Seq: p.Seq, Text: text, Children: children})
	}
}

func (d *driver) write(w Write) error {
	wfs := d.fsys.(WritableFileSystem)
	switch w.Op {
	case CreateFile:
		return wfs.CreateFile(w.Dir, w.Name)
	case CreateDir:
		return wfs.CreateDir(w.Dir, w.Name)
	default:
		return wfs.Remove(w.Path)
	}
}

func (d *driver) press(a Action) { d.t.Helper(); d.send(Key{Actions: a}) }

func (d *driver) typeText(s string) {
	d.t.Helper()
	for _, r := range s {
		d.send(Key{Text: string(r)})
	}
}

func (d *driver) edit(e EditKey) { d.t.Helper(); d.send(Key{Edit: e}) }

func (d *driver) names() []string {
	var names []string
	for _, r := range d.s.Frame().Rows {
		names = append(names, r.Name.String())
	}
	return names
}

func (d *driver) cursorName() string {
	for _, r := range d.s.Frame().Rows {
		if r.Cursor {
			return r.Name.String()
		}
	}
	return ""
}

func sampleFS() fstest.MapFS {
	return fstest.MapFS{
		"alpha.go":     {Data: []byte("package alpha")},
		"beta.txt":     {Data: []byte("beta")},
		"sub/inner.go": {Data: []byte("package sub")},
		".hidden":      {},
	}
}

func TestStateNavigatesAndRemembersCursor(t *testing.T) {
	d := newDriver(t, newConfig(newTestFS(sampleFS()), ModeFile))
	if got := strings.Join(d.names(), " "); got != "sub/ alpha.go beta.txt" {
		t.Fatalf("names = %q", got)
	}
	d.press(ActDown)
	d.press(ActDown)
	if d.cursorName() != "beta.txt" {
		t.Errorf("cursor on %q, want beta.txt", d.cursorName())
	}
	d.press(ActHome)
	d.press(ActNavigate)
	if f := d.s.Frame(); f.Breadcrumb.String() != "/sub" || d.cursorName() != "inner.go" {
		t.Fatalf("after navigate: breadcrumb %q, cursor %q", f.Breadcrumb.String(), d.cursorName())
	}
	d.press(ActBack)
	if d.cursorName() != "sub/" {
		t.Errorf("back did not restore the cursor: %q", d.cursorName())
	}
	d.press(ActBack)
	if msg := d.s.Frame().Message.String(); !strings.Contains(msg, "At highest level") {
		t.Errorf("message at the root = %q", msg)
	}
	d.press(ActDown)
	if msg := d.s.Frame().Message.String(); msg != "" {
		t.Errorf("a browsing key did not clear the message: %q", msg)
	}
}

func TestStateScrollsAndPages(t *testing.T) {
	m := fstest.MapFS{}
	for i := range 100 {
		m[strings.Repeat("f", 1)+string(rune('A'+i/26))+string(rune('a'+i%26))] = &fstest.MapFile{}
	}
	cfg := newConfig(newTestFS(m), ModeFile)
	cfg.MaxRows = 10
	d := newDriver(t, cfg)

	f := d.s.Frame()
	if len(f.Rows) != 10 || !slices.Equal(f.Status, []string{"1/100"}) {
		t.Fatalf("rows %d status %v", len(f.Rows), f.Status)
	}
	d.press(ActPageDown)
	if f := d.s.Frame(); !f.Rows[len(f.Rows)-1].Cursor || f.Status[0] != "11/100" {
		t.Errorf("page down: status %v", f.Status)
	}
	d.press(ActEnd)
	if f := d.s.Frame(); f.Status[0] != "100/100" || !f.Rows[9].Cursor {
		t.Errorf("end: status %v", f.Status)
	}
	d.press(ActPageUp)
	d.press(ActUp)
	if got := d.s.Frame().Status[0]; got != "89/100" {
		t.Errorf("page up and up: status %v", got)
	}
}

func TestStateSelectsByMode(t *testing.T) {
	cases := []struct {
		mode  Mode
		keys  []Action
		want  []string
		state Status
	}{
		{ModeFile, []Action{ActDown, ActSelect}, []string{"alpha.go"}, Selected},
		{ModeFile, []Action{ActSelect, ActSelect}, []string{"sub/inner.go"}, Selected},
		{ModeFolder, []Action{ActSelect}, []string{"sub"}, Selected},
		{ModeFolder, []Action{ActSelectDir}, []string{"."}, Selected},
		{ModeAny, []Action{ActToggle}, []string{"sub"}, Selected},
		{ModeAny, []Action{ActNavigate, ActSelectDir}, []string{"sub"}, Selected},
		{ModeMultiple, []Action{ActToggle, ActToggle, ActSelect}, []string{"alpha.go", "sub"}, Selected},
		{ModeMultiple, []Action{ActDown, ActSelect}, []string{"alpha.go"}, Selected},
		{ModeMultiple, []Action{ActToggleAll, ActDown, ActSelect}, []string{"alpha.go", "beta.txt", "sub"}, Selected},
		{ModeMultiple, []Action{ActCancel}, nil, Cancelled},
	}
	for _, tc := range cases {
		d := newDriver(t, newConfig(newTestFS(sampleFS()), tc.mode))
		for _, a := range tc.keys {
			d.press(a)
		}
		if d.s.Status() != tc.state || d.finished != 1 {
			t.Errorf("mode %d keys %v: status %d finished %d", tc.mode, tc.keys, d.s.Status(), d.finished)
		}
		if got := d.s.SelectedPaths(); !slices.Equal(got, tc.want) {
			t.Errorf("mode %d keys %v: SelectedPaths = %v, want %v", tc.mode, tc.keys, got, tc.want)
		}
		if tc.want != nil && d.s.SelectedPath() != tc.want[0] {
			t.Errorf("mode %d keys %v: SelectedPath = %q", tc.mode, tc.keys, d.s.SelectedPath())
		}
	}
}

func TestStateToggleAllClears(t *testing.T) {
	d := newDriver(t, newConfig(newTestFS(sampleFS()), ModeMultiple))
	d.press(ActToggleAll)
	if got := d.s.Frame().Status; !slices.Equal(got, []string{"3 selected"}) {
		t.Fatalf("status after toggle all = %v", got)
	}
	d.press(ActToggleAll)
	if got := d.s.Frame().Status; got != nil {
		t.Errorf("status after toggling all off = %v", got)
	}
}

func TestStateIgnoresInputWhenDone(t *testing.T) {
	d := newDriver(t, newConfig(newTestFS(sampleFS()), ModeFile))
	d.press(ActCancel)
	if fx := d.s.Apply(Key{Actions: ActDown}); !fx.none() {
		t.Errorf("a key after done asked for %+v", fx)
	}
	if fx := d.s.Apply(DirRead{Dir: "sub"}); !fx.none() || d.s.Frame().Breadcrumb.String() != "/." {
		t.Errorf("a directory read after done was applied")
	}
	d.send(Resize{Width: 90, Height: 20})
	if f := d.s.Frame(); f.Width != 90 || f.Height != 20 {
		t.Errorf("resize after done not applied: %dx%d", f.Width, f.Height)
	}
}

// TestStateOverlappingBindings verifies that a key matching several bindings
// falls through guarded actions in order: with hidden files forced, a key
// bound to both Hidden and Search starts a search.
func TestStateOverlappingBindings(t *testing.T) {
	cfg := newConfig(newTestFS(sampleFS()), ModeFile)
	cfg.ShowHidden = true
	d := newDriver(t, cfg)
	d.press(ActHidden | ActSearch)
	if !d.s.Frame().Searching {
		t.Error("expected the search to start")
	}

	cfg.ShowHidden = false
	d = newDriver(t, cfg)
	d.press(ActHidden | ActSearch)
	if d.s.Frame().Searching || !slices.Contains(d.names(), ".hidden") {
		t.Errorf("expected the hidden toggle, names %v", d.names())
	}
}

func TestStateSearch(t *testing.T) {
	d := newDriver(t, newConfig(newTestFS(sampleFS()), ModeFile))
	d.press(ActSearch)
	d.typeText("ago")
	f := d.s.Frame()
	if len(f.Rows) != 1 || f.Rows[0].Name.String() != "alpha.go" {
		t.Fatalf("rows = %+v", f.Rows)
	}
	if want := []int{0, 6, 7}; !slices.Equal(f.Rows[0].Match, want) {
		t.Errorf("match = %v, want %v", f.Rows[0].Match, want)
	}
	if f.Search.String() != "ago" {
		t.Errorf("search text = %q", f.Search.String())
	}
	d.edit(EditBackspace)
	d.edit(EditBackspace)
	if len(d.names()) != 2 {
		t.Errorf("backspace did not widen: %v", d.names())
	}
	d.send(Paste{Text: "lp"})
	d.edit(EditEnter)
	if f := d.s.Frame(); f.Searching || len(f.Rows) != 1 || f.Rows[0].Match != nil {
		t.Errorf("enter did not keep the filtered list: %+v", f)
	}

	d.press(ActSearch)
	d.typeText("zz")
	d.edit(EditEscape)
	if len(d.names()) != 1 {
		t.Errorf("escape restored %v, want the list as it was when the search started", d.names())
	}
}

func TestStateSubstringSearch(t *testing.T) {
	cfg := newConfig(newTestFS(sampleFS()), ModeFile)
	cfg.FuzzySearch = false
	d := newDriver(t, cfg)
	d.press(ActSearch)
	d.typeText("A")
	if got := d.names(); !slices.Equal(got, []string{"alpha.go", "beta.txt"}) {
		t.Errorf("names = %v", got)
	}
	if d.s.Frame().Rows[0].Match != nil {
		t.Error("substring search should not highlight")
	}
}

func TestStateCreatesAndDeletes(t *testing.T) {
	w := writableFS{testFS: newTestFS(sampleFS())}
	cfg := newConfig(w, ModeAny)
	cfg.Interactive = true
	d := newDriver(t, cfg)

	d.press(ActNewFile)
	if f := d.s.Frame(); f.Input != InputNewFile {
		t.Fatalf("input = %d", f.Input)
	}
	d.typeText("newx")
	d.edit(EditBackspace)
	d.send(Paste{Text: "y.md"})
	d.edit(EditEnter)
	if _, ok := w.MapFS["newy.md"]; !ok {
		t.Fatal("file not created")
	}
	if d.cursorName() != "newy.md" {
		t.Errorf("cursor on %q after create, want the new file", d.cursorName())
	}

	d.press(ActNewFile)
	d.typeText("dir/")
	d.edit(EditEnter)
	if f, ok := w.MapFS["dir"]; !ok || !f.Mode.IsDir() {
		t.Error("trailing slash did not create a directory")
	}

	d.press(ActNewFolder)
	d.typeText("  ")
	d.edit(EditEnter)
	if f := d.s.Frame(); f.Input != InputNone || f.Message.String() != "" {
		t.Errorf("blank name: input %d message %q", f.Input, f.Message.String())
	}

	d.press(ActEnd)
	d.press(ActDelete)
	if f := d.s.Frame(); f.Input != InputDelete || f.InputText.String() != "newy.md" {
		t.Fatalf("delete prompt: %d %q", f.Input, f.InputText.String())
	}
	fx := d.apply(Key{Text: "y"})
	if msg := d.s.Frame().Message.String(); msg != "Deleted: newy.md" {
		t.Errorf("message = %q", msg)
	}
	if _, ok := w.MapFS["newy.md"]; ok {
		t.Error("file not removed")
	}
	if d.cursorName() != "beta.txt" {
		t.Errorf("cursor on %q after deleting the last entry", d.cursorName())
	}
	d.run(fx)
	if d.cursorName() != "beta.txt" {
		t.Errorf("cursor on %q after the re-read, want the new last entry", d.cursorName())
	}

	d.press(ActDelete)
	d.send(Key{Text: "n"})
	if f := d.s.Frame(); f.Input != InputNone || len(f.Rows) != 4 {
		t.Errorf("declined delete changed the list: %+v", f.Rows)
	}
}

func TestStateDeleteKeepsCursorPosition(t *testing.T) {
	cases := []struct {
		name, search string
		downs        int
		want         string
	}{
		{"first", "", 0, "b"},
		{"middle", "", 2, "cc"},
		{"last", "", 4, "cc"},
		{"after a search", "c", 0, "cc"},
		{"only entry", "", 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := fstest.MapFS{"a": {}, "b": {}, "c": {}, "cc": {}, "d": {}}
			if tc.want == "" {
				m = fstest.MapFS{"a": {}}
			}
			cfg := newConfig(writableFS{testFS: newTestFS(m)}, ModeFile)
			cfg.Interactive = true
			d := newDriver(t, cfg)
			if tc.search != "" {
				d.press(ActSearch)
				d.typeText(tc.search)
				d.edit(EditEnter)
			}
			for range tc.downs {
				d.press(ActDown)
			}
			d.press(ActDelete)
			d.send(Key{Text: "y"})
			if got := d.cursorName(); got != tc.want {
				t.Errorf("cursor on %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStateKeepsCursorVisibleWhenListShrinks(t *testing.T) {
	m := fstest.MapFS{}
	for i := range 20 {
		m[fmt.Sprintf("f%02d", i)] = &fstest.MapFile{}
	}
	cfg := newConfig(writableFS{testFS: newTestFS(m)}, ModeFile)
	cfg.Interactive, cfg.Preview = true, true
	cfg.Width, cfg.Height = 100, 14

	for _, tc := range []struct {
		name string
		ev   Event
	}{
		{"search", Key{Actions: ActSearch}},
		{"new file", Key{Actions: ActNewFile}},
		{"new folder", Key{Actions: ActNewFolder}},
		{"resize", Resize{Width: 100, Height: 12}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDriver(t, cfg)
			rows := len(d.s.Frame().Rows)
			for range rows - 1 {
				d.press(ActDown)
			}
			want := d.cursorName()
			if want == "" {
				t.Fatal("no highlighted row before shrink")
			}
			if fx := d.apply(tc.ev); fx.Preview != nil {
				t.Error("shrinking the list reloaded the preview")
			}
			if got := len(d.s.Frame().Rows); got >= rows {
				t.Fatalf("list did not shrink: %d rows, was %d", got, rows)
			}
			if got := d.cursorName(); got != want {
				t.Errorf("highlighted row = %q, want %q", got, want)
			}
		})
	}
}

func TestStateDeletePromptKeepsCursorVisible(t *testing.T) {
	m := fstest.MapFS{}
	for i := range 60 {
		m[fmt.Sprintf("f%02d", i)] = &fstest.MapFile{}
	}
	cfg := newConfig(writableFS{testFS: newTestFS(m)}, ModeFile)
	cfg.Interactive = true
	cfg.Height = 24
	d := newDriver(t, cfg)
	for range 35 {
		d.press(ActDown)
	}
	for _, want := range []string{"f35", "f36", "f37"} {
		d.press(ActDelete)
		if got := d.cursorName(); got != want {
			t.Errorf("highlighted row at the delete prompt = %q, want %q", got, want)
		}
		d.send(Key{Text: "y"})
	}
}

func TestStateDeletePromptKeepsCursorVisibleAfterRead(t *testing.T) {
	m := fstest.MapFS{}
	for i := range 30 {
		m[fmt.Sprintf("f%02d", i)] = &fstest.MapFile{}
	}
	cfg := newConfig(writableFS{testFS: newTestFS(m)}, ModeFile)
	cfg.Interactive = true
	cfg.Height = 16
	d := newDriver(t, cfg)
	d.press(ActNewFile)
	d.typeText("zz")
	reread := d.apply(Key{Edit: EditEnter})
	d.press(ActDelete)
	d.run(reread)
	if f := d.s.Frame(); f.InputText.String() != "f00" || d.cursorName() != "f00" {
		t.Errorf("prompt for %q with %q highlighted, want both f00", f.InputText.String(), d.cursorName())
	}
}

func TestStateDeletePromptOnSmallTerminal(t *testing.T) {
	m := fstest.MapFS{}
	for i := range 20 {
		m[fmt.Sprintf("f%02d", i)] = &fstest.MapFile{}
	}
	cfg := newConfig(writableFS{testFS: newTestFS(m)}, ModeFile)
	cfg.Interactive = true
	cfg.DeleteWidth, cfg.DeleteHeight = 17, 6
	d := newDriver(t, cfg)
	for range 9 {
		d.press(ActDown)
	}
	d.press(ActDelete)
	for _, tc := range []struct{ height, rows int }{{12, 3}, {10, 3}, {9, 2}, {8, 1}, {1, 1}} {
		d.send(Resize{Width: 120, Height: tc.height})
		if got := len(d.names()); got != tc.rows || d.cursorName() != "f09" {
			t.Errorf("height %d: %d rows with %q highlighted, want %d with f09", tc.height, got, d.cursorName(), tc.rows)
		}
	}

	for _, size := range []Resize{{Width: 16, Height: 24}, {Width: 120, Height: 5}} {
		d.send(size)
		if fx := d.apply(Key{Text: "y"}); !fx.none() || m["f09"] == nil {
			t.Errorf("%+v: deleted without room for the prompt and the row: %+v", size, fx)
		}
		if f := d.s.Frame(); f.Input != InputNone || f.Message.String() == "" {
			t.Errorf("%+v: prompt %d, message %q", size, f.Input, f.Message.String())
		}
		d.press(ActDelete)
	}
	d.send(Resize{Width: 17, Height: 6})
	d.send(Key{Text: "y"})
	if m["f09"] != nil {
		t.Error("not deleted at the smallest size that shows the prompt and the row")
	}
}

func TestStateDeletedMessageStaysUntilNextKey(t *testing.T) {
	cfg := newConfig(writableFS{testFS: newTestFS(sampleFS())}, ModeFile)
	cfg.Interactive = true
	d := newDriver(t, cfg)
	d.press(ActEnd)
	d.press(ActDelete)
	d.send(Key{Text: "y"})
	if got := d.names(); !slices.Equal(got, []string{"sub/", "alpha.go"}) {
		t.Fatalf("names = %v, want the list re-read without beta.txt", got)
	}
	if msg := d.s.Frame().Message.String(); msg != "Deleted: beta.txt" {
		t.Errorf("message after the re-read = %q", msg)
	}
	d.press(ActUp)
	if msg := d.s.Frame().Message.String(); msg != "" {
		t.Errorf("the next key did not clear the message: %q", msg)
	}
}

func TestStateDeleteUpdatesSelection(t *testing.T) {
	cases := []struct {
		name string
		keys []Action
		err  error
		want []string
	}{
		{"marked file", []Action{ActDown, ActDown, ActToggle, ActUp}, nil, []string{"b"}},
		{"file in a deleted directory", []Action{ActNavigate, ActEnd, ActToggle, ActBack}, nil, []string{"b"}},
		{"file two levels below", []Action{ActNavigate, ActNavigate, ActToggle, ActBack, ActBack}, nil, []string{"b"}},
		{"sibling with the same prefix", []Action{ActDown, ActNavigate, ActToggle, ActBack, ActHome}, nil, []string{"dir2/x"}},
		{"failed delete", []Action{ActDown, ActDown, ActToggle, ActUp}, errors.New("denied"), []string{"a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := fstest.MapFS{"a": {}, "b": {}, "dir/x": {}, "dir/sub/x": {}, "dir2/x": {}}
			cfg := newConfig(writableFS{testFS: newTestFS(m), err: tc.err}, ModeMultiple)
			cfg.Interactive = true
			d := newDriver(t, cfg)
			for _, a := range tc.keys {
				d.press(a)
			}
			if got := d.s.Frame().Status; !slices.Equal(got, []string{"1 selected"}) {
				t.Fatalf("status before the delete = %v", got)
			}
			d.press(ActDelete)
			d.send(Key{Text: "y"})
			d.press(ActEnd)
			d.press(ActSelect)
			if got := d.s.SelectedPaths(); !slices.Equal(got, tc.want) {
				t.Errorf("SelectedPaths = %v, want %v", got, tc.want)
			}
		})
	}
}

// unsettledFS breaks the FileSystem contract: its Parent has no fixed point.
type unsettledFS struct{ writableFS }

func (unsettledFS) Parent(p string) string { return path.Join(p, "..") }

func TestStateDeleteWithUnsettledParent(t *testing.T) {
	w := writableFS{testFS: newTestFS(fstest.MapFS{"a": {}, "b": {}})}
	cfg := newConfig(unsettledFS{w}, ModeMultiple)
	cfg.Interactive = true
	d := newDriver(t, cfg)
	d.press(ActEnd)
	d.press(ActToggle)
	d.press(ActHome)
	d.press(ActDelete)
	d.send(Key{Text: "y"})
	d.press(ActSelect)
	if got := d.s.SelectedPaths(); !slices.Equal(got, []string{"b"}) {
		t.Errorf("SelectedPaths = %v, want [b]", got)
	}
}

// partialFS fails every Remove after deleting the files in removed, and cannot
// list the directories in unreadable from then on.
type partialFS struct {
	writableFS
	removed    []string
	unreadable map[string]bool
	failed     *bool
}

func (p partialFS) Remove(string) error {
	for _, name := range p.removed {
		delete(p.MapFS, name)
	}
	*p.failed = true
	return errors.New("denied")
}

func (p partialFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if *p.failed && p.unreadable[name] {
		return nil, errors.New("cannot list")
	}
	return p.testFS.ReadDir(name)
}

func TestStatePartlyFailedDelete(t *testing.T) {
	all := []string{"dir/a", "dir/keep", "dir/sub/x", "dir2/a"}
	cases := []struct {
		name       string
		removed    []string
		unreadable []string
		want       []string
	}{
		{"nothing removed", nil, nil, all},
		{"file removed", []string{"dir/a"}, nil, []string{"dir/keep", "dir/sub/x", "dir2/a"}},
		{"directory removed", []string{"dir/sub/x"}, nil, []string{"dir/a", "dir/keep", "dir2/a"}},
		{"everything removed", []string{"dir/a", "dir/keep", "dir/sub/x"}, nil, []string{"dir2/a"}},
		{"file removed from an unreadable directory", []string{"dir/a"}, []string{"dir"}, all},
		{"no directory readable", []string{"dir/a"}, []string{"dir", "dir/sub", "."}, all},
		{"removed outside the failed entry", []string{"dir2/a"}, nil, all},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := fstest.MapFS{}
			for _, name := range all {
				m[name] = &fstest.MapFile{}
			}
			p := partialFS{writableFS{testFS: newTestFS(m)}, tc.removed, make(map[string]bool), new(bool)}
			for _, dir := range tc.unreadable {
				p.unreadable[dir] = true
			}
			cfg := newConfig(p, ModeMultiple)
			cfg.Interactive = true
			d := newDriver(t, cfg)
			for _, name := range all {
				d.s.selected[name] = struct{}{}
			}
			d.press(ActDelete)
			fx := d.apply(Key{Text: "y"})
			if fx.ReadDir == nil {
				t.Fatalf("effects = %+v, want a re-read", fx)
			}
			d.s.status = Selected
			if got := d.s.SelectedPaths(); !slices.Equal(got, tc.want) {
				t.Errorf("SelectedPaths = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestStateFailedDeleteReReads(t *testing.T) {
	m := fstest.MapFS{"a": {}, "b": {}, "c": {}}
	p := partialFS{writableFS{testFS: newTestFS(m)}, []string{"a"}, nil, new(bool)}
	cfg := newConfig(p, ModeFile)
	cfg.Interactive = true
	d := newDriver(t, cfg)
	d.press(ActDown)
	d.press(ActDelete)
	d.send(Key{Text: "y"})
	if got := d.names(); !slices.Equal(got, []string{"b", "c"}) {
		t.Errorf("names = %v, want the list read again without a", got)
	}
	if got := d.cursorName(); got != "b" {
		t.Errorf("cursor on %q, want b", got)
	}
	if msg := d.s.Frame().Message.String(); msg != "Error: denied" {
		t.Errorf("message after the re-read = %q", msg)
	}
	d.press(ActDown)
	if msg := d.s.Frame().Message.String(); msg != "" {
		t.Errorf("the next key did not clear the message: %q", msg)
	}
}

func TestStateDeletedEntryLeavesListBeforeReRead(t *testing.T) {
	cases := []struct {
		name   string
		files  []string
		search string
		downs  int
		names  []string
		cursor string
	}{
		{"first", []string{"a", "b", "c"}, "", 0, []string{"b", "c"}, "b"},
		{"middle", []string{"a", "b", "c"}, "", 1, []string{"a", "c"}, "c"},
		{"last", []string{"a", "b", "c"}, "", 2, []string{"a", "b"}, "b"},
		{"only", []string{"a"}, "", 0, nil, ""},
		{"narrowed by a search", []string{"a1", "b", "a2"}, "a", 0, []string{"a2"}, "a2"},
		{"only match of a search", []string{"a", "b"}, "b", 0, nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := fstest.MapFS{}
			for _, f := range tc.files {
				m[f] = &fstest.MapFile{}
			}
			cfg := newConfig(writableFS{testFS: newTestFS(m)}, ModeFile)
			cfg.Interactive = true
			d := newDriver(t, cfg)
			if tc.search != "" {
				d.press(ActSearch)
				d.typeText(tc.search)
				d.edit(EditEnter)
			}
			for range tc.downs {
				d.press(ActDown)
			}
			d.press(ActDelete)
			before := *d
			beforeNames := before.names()

			fx := d.apply(Key{Text: "y"})
			if fx.ReadDir == nil {
				t.Fatalf("effects = %+v, want a re-read", fx)
			}
			if got := d.names(); !slices.Equal(got, tc.names) {
				t.Errorf("names before the re-read = %v, want %v", got, tc.names)
			}
			if got := d.cursorName(); got != tc.cursor {
				t.Errorf("cursor before the re-read on %q, want %q", got, tc.cursor)
			}
			if got := before.names(); !slices.Equal(got, beforeNames) {
				t.Errorf("the delete changed an earlier copy of the state: %v, want %v", got, beforeNames)
			}

			quick := *d
			quick.press(ActSelect)
			if got := quick.s.SelectedPath(); got != tc.cursor {
				t.Errorf("enter before the re-read selected %q, want %q", got, tc.cursor)
			}

			d.run(fx)
			if got := d.cursorName(); tc.cursor != "" && got != tc.cursor {
				t.Errorf("cursor after the re-read on %q, want %q", got, tc.cursor)
			}
		})
	}
}

func TestStateDeletesBeforeReReadKeepCursorVisible(t *testing.T) {
	m := fstest.MapFS{}
	for i := range 10 {
		m[fmt.Sprintf("f%d", i)] = &fstest.MapFile{}
	}
	cfg := newConfig(writableFS{testFS: newTestFS(m)}, ModeFile)
	cfg.Interactive = true
	cfg.MaxRows = 3
	d := newDriver(t, cfg)
	d.press(ActEnd)
	for _, want := range []string{"f8", "f7", "f6", "f5"} {
		d.press(ActDelete)
		fx := d.apply(Key{Text: "y"})
		if got := d.cursorName(); got != want {
			t.Errorf("highlighted row = %q, want %q", got, want)
		}
		if got := d.names(); len(got) != 3 {
			t.Errorf("rows = %v, want 3", got)
		}
		if fx.ReadDir == nil {
			t.Errorf("effects = %+v, want a re-read", fx)
		}
	}
}

func TestStateDeleteDropsPreview(t *testing.T) {
	m := fstest.MapFS{"a": {Data: []byte("text of a")}, "b": {Data: []byte("text of b")}}
	cfg := newConfig(writableFS{testFS: newTestFS(m)}, ModeFile)
	cfg.Interactive = true
	cfg.Preview = true
	d := newDriver(t, cfg)
	late := PreviewLoaded{Path: "a", Seq: d.s.preview.seq, Text: Sanitize("text of a")}

	for _, want := range []string{"text of b", ""} {
		d.press(ActDelete)
		fx := d.apply(Key{Text: "y"})
		d.send(late)
		if got := d.s.Frame().Preview.Text.String(); strings.Contains(got, "text of") {
			t.Errorf("preview before the re-read = %q", got)
		}
		d.run(fx)
		if got := d.s.Frame().Preview.Text.String(); !strings.HasSuffix(got, want) || want == "" && got != "" {
			t.Errorf("preview after the re-read = %q, want %q", got, want)
		}
		late = PreviewLoaded{Path: "b", Seq: d.s.preview.seq, Text: Sanitize("text of b")}
	}
}

func TestStateWriteErrorsAndReadOnly(t *testing.T) {
	w := writableFS{testFS: newTestFS(sampleFS()), err: errors.New("denied")}
	cfg := newConfig(w, ModeFile)
	cfg.Interactive = true
	d := newDriver(t, cfg)
	d.press(ActNewFile)
	d.typeText("x")
	if fx := d.apply(Key{Edit: EditEnter}); !fx.none() {
		t.Errorf("failed create asked for %+v", fx)
	}
	if msg := d.s.Frame().Message.String(); msg != "Error: denied" {
		t.Errorf("message = %q", msg)
	}
	d.press(ActDelete)
	d.send(Key{Text: "Y"})
	if msg := d.s.Frame().Message.String(); msg != "Error: denied" {
		t.Errorf("message = %q", msg)
	}

	cfg = newConfig(newTestFS(sampleFS()), ModeFolder)
	cfg.Interactive = true
	d = newDriver(t, cfg)
	for _, a := range []Action{ActNewFile, ActNewFolder, ActDelete} {
		d.press(a)
		if f := d.s.Frame(); f.Input != InputNone || f.Message.String() != readOnlyMsg {
			t.Errorf("action %d on a read-only FS: input %d message %q", a, f.Input, f.Message.String())
		}
	}
}

func TestStateFolderModeNewFileMakesFolder(t *testing.T) {
	w := writableFS{testFS: newTestFS(sampleFS())}
	cfg := newConfig(w, ModeFolder)
	cfg.Interactive = true
	d := newDriver(t, cfg)
	d.press(ActNewFile)
	if f := d.s.Frame(); f.Input != InputNewFolder {
		t.Errorf("input = %d, want the folder prompt", f.Input)
	}
}

func TestStateDirReadError(t *testing.T) {
	d := newDriver(t, newConfig(newTestFS(sampleFS()), ModeFile))
	d.send(DirRead{Dir: "gone", Err: errors.New("boom")})
	f := d.s.Frame()
	if f.Error.String() != "Error: boom" || f.Rows != nil || d.s.Err() == nil {
		t.Errorf("error frame = %+v", f)
	}
}

func TestStateDirReadDuringDeletePrompt(t *testing.T) {
	cases := []struct {
		name       string
		read       func(w writableFS) DirRead
		wantPrompt string
		wantGone   string
	}{
		{"another directory", func(w writableFS) DirRead {
			return LoadDir(w, ReadDir{Dir: "sub"})
		}, "", ""},
		{"same directory, entry moved", func(w writableFS) DirRead {
			w.MapFS["aaa.txt"] = &fstest.MapFile{}
			return LoadDir(w, ReadDir{Dir: "."})
		}, "beta.txt", "beta.txt"},
		{"same directory, entry gone", func(w writableFS) DirRead {
			delete(w.MapFS, "beta.txt")
			return LoadDir(w, ReadDir{Dir: "."})
		}, "", "beta.txt"},
		{"failed read", func(writableFS) DirRead {
			return DirRead{Dir: "sub", Err: errors.New("boom")}
		}, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := writableFS{testFS: newTestFS(sampleFS())}
			cfg := newConfig(w, ModeFile)
			cfg.Interactive = true
			d := newDriver(t, cfg)
			d.press(ActEnd)
			d.press(ActDelete)
			if got := d.s.Frame().InputText.String(); got != "beta.txt" {
				t.Fatalf("prompt for %q, want beta.txt", got)
			}
			d.send(tc.read(w))
			f := d.s.Frame()
			if got := f.InputText.String(); got != tc.wantPrompt || (f.Input == InputDelete) != (tc.wantPrompt != "") {
				t.Errorf("after the read: input %d for %q, want a prompt for %q", f.Input, got, tc.wantPrompt)
			}
			d.send(Key{Text: "y"})
			for _, name := range []string{"alpha.go", "beta.txt", "sub/inner.go"} {
				if _, ok := w.MapFS[name]; ok == (name == tc.wantGone) {
					t.Errorf("%s exists = %v after y", name, ok)
				}
			}
		})
	}
}

func TestStateNoDeleteWhileDirectoryLoads(t *testing.T) {
	w := writableFS{testFS: newTestFS(fstest.MapFS{"proj/keep.txt": {}, "keep.txt": {}})}
	cfg := newConfig(w, ModeFile)
	cfg.Interactive = true
	d := newDriver(t, cfg)

	tryDelete := func() {
		t.Helper()
		d.press(ActDelete)
		if f := d.s.Frame(); f.Input != InputNone || f.Message.String() == "" {
			t.Errorf("in %q: prompt %d for %q, message %q", f.Breadcrumb.String(), f.Input, f.InputText.String(), f.Message.String())
		}
		d.send(Key{Text: "y"})
		if len(w.MapFS) != 2 {
			t.Fatalf("deleted an entry of the directory the user left: %v", w.MapFS)
		}
	}
	open := d.apply(Key{Actions: ActSelect})
	tryDelete()
	d.run(open)
	back := d.apply(Key{Actions: ActBack})
	tryDelete()
	d.run(back)

	d.press(ActEnd)
	d.press(ActDelete)
	d.send(Key{Text: "y"})
	if _, ok := w.MapFS["keep.txt"]; ok {
		t.Error("keep.txt was not deleted once its directory had loaded")
	}
}

func TestStateDirReadDuringSearch(t *testing.T) {
	setup := func(t *testing.T) (*driver, writableFS, Effects) {
		w := writableFS{testFS: newTestFS(fstest.MapFS{"proj/keep.txt": {}, "proj/other": {}, "keep.txt": {}, "zeta.txt": {}})}
		cfg := newConfig(w, ModeFile)
		cfg.Interactive = true
		d := newDriver(t, cfg)
		open := d.apply(Key{Actions: ActSelect})
		d.press(ActSearch)
		return d, w, open
	}

	t.Run("typing after the read", func(t *testing.T) {
		d, w, open := setup(t)
		d.run(open)
		d.typeText("k")
		if got := d.names(); !slices.Equal(got, []string{"keep.txt"}) {
			t.Errorf("names = %v, want [keep.txt]", got)
		}
		d.edit(EditEnter)
		d.press(ActDelete)
		d.send(Key{Text: "y"})
		if _, ok := w.MapFS["keep.txt"]; !ok {
			t.Error("deleted keep.txt of the directory the user left")
		}
		if _, ok := w.MapFS["proj/keep.txt"]; ok {
			t.Error("proj/keep.txt was not deleted")
		}
	})
	t.Run("typing before the read", func(t *testing.T) {
		d, _, open := setup(t)
		d.typeText("oth")
		d.run(open)
		if got := d.names(); !slices.Equal(got, []string{"other"}) {
			t.Errorf("names = %v, want the search applied to the new list", got)
		}
	})
	t.Run("escape", func(t *testing.T) {
		d, _, open := setup(t)
		d.run(open)
		d.edit(EditEscape)
		if got := d.names(); !slices.Equal(got, []string{"keep.txt", "other"}) {
			t.Errorf("names = %v, want the contents of proj", got)
		}
	})
	t.Run("failed read", func(t *testing.T) {
		d, w, open := setup(t)
		d.typeText("z")
		d.send(DirRead{Dir: "proj", Seq: open.ReadDir.Seq, Err: errors.New("boom")})
		if f := d.s.Frame(); f.Searching || f.Error.String() != "Error: boom" {
			t.Errorf("searching = %v with error %q, want the search closed", f.Searching, f.Error.String())
		}
		d.edit(EditEscape)
		d.press(ActEnd)
		d.press(ActDelete)
		d.send(Key{Text: "y"})
		if len(w.MapFS) != 4 {
			t.Errorf("a file was deleted with only the error on screen: %v", w.MapFS)
		}
	})
}

func TestStateDropsLateDirRead(t *testing.T) {
	for _, err := range []error{nil, errors.New("boom")} {
		t.Run(fmt.Sprintf("err %v", err), func(t *testing.T) {
			m := sampleFS()
			m["aaa/x"] = &fstest.MapFile{}
			cfg := newConfig(writableFS{testFS: newTestFS(m)}, ModeFile)
			cfg.Interactive = true
			d := newDriver(t, cfg)
			d.press(ActDown)
			slow := d.apply(Key{Actions: ActNavigate})
			back := d.apply(Key{Actions: ActBack})
			late := LoadDir(d.fsys, *slow.ReadDir)
			late.Err = err

			d.send(late)
			d.send(LoadDir(d.fsys, *back.ReadDir))
			if got := d.cursorName(); got != "sub/" {
				t.Errorf("cursor on %q after going back, want sub/", got)
			}

			d.press(ActDelete)
			before := d.s.Frame()
			if fx := d.s.Apply(late); !fx.none() {
				t.Errorf("the late read asked for %+v", fx)
			}
			if after := d.s.Frame(); !reflect.DeepEqual(after, before) || d.s.Err() != nil {
				t.Errorf("the late read changed the frame:\n%+v\nwant\n%+v", after, before)
			}
		})
	}
}

func TestStateFailedLatestDirReadStays(t *testing.T) {
	d := newDriver(t, newConfig(newTestFS(sampleFS()), ModeFile))
	first := d.apply(Key{Actions: ActHidden})
	latest := d.apply(Key{Actions: ActNavigate})
	failed := LoadDir(d.fsys, *latest.ReadDir)
	failed.Err = errors.New("boom")
	d.send(failed)
	d.send(LoadDir(d.fsys, *first.ReadDir))
	if got := d.s.Frame().Error.String(); got != "Error: boom" {
		t.Errorf("error = %q, want the failure of the latest read", got)
	}
	d.press(ActBack)
	if got := d.cursorName(); got != "sub/" || d.s.Err() != nil {
		t.Errorf("after going back: cursor on %q, err %v", got, d.s.Err())
	}
}

func TestStateHiddenToggledTwiceReadsSwapped(t *testing.T) {
	d := newDriver(t, newConfig(newTestFS(sampleFS()), ModeFile))
	want := d.names()
	shown := d.apply(Key{Actions: ActHidden})
	hidden := d.apply(Key{Actions: ActHidden})
	d.send(LoadDir(d.fsys, *hidden.ReadDir))
	d.send(LoadDir(d.fsys, *shown.ReadDir))
	if got := d.names(); !slices.Equal(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
}

func TestStateTwoDeletesReadsSwapped(t *testing.T) {
	cfg := newConfig(writableFS{testFS: newTestFS(fstest.MapFS{"a": {}, "b": {}, "c": {}, "d": {}})}, ModeFile)
	cfg.Interactive = true
	d := newDriver(t, cfg)
	d.press(ActDelete)
	first := LoadDir(d.fsys, *d.apply(Key{Text: "y"}).ReadDir)
	d.press(ActEnd)
	d.press(ActDelete)
	second := LoadDir(d.fsys, *d.apply(Key{Text: "y"}).ReadDir)
	d.send(second)
	d.send(first)
	if got := d.names(); !slices.Equal(got, []string{"b", "c"}) || d.cursorName() != "c" {
		t.Errorf("names = %v with the cursor on %q, want [b c] on c", got, d.cursorName())
	}
}

// TestStateOpenForgetsReturnTo opens a directory while the read that would
// have used returnTo is pending; the name must not match in that directory.
func TestStateOpenForgetsReturnTo(t *testing.T) {
	for _, mode := range []Mode{ModeFile, ModeAny, ModeMultiple, ModeFolder} {
		a := ActSelect
		if mode == ModeFolder {
			a = ActNavigate
		}
		m := fstest.MapFS{"top/dir/a": {}, "top/dir/top": {}}
		cfg := newConfig(newTestFS(m), mode)
		d := newDriver(t, cfg)
		d.press(ActNavigate)
		d.apply(Key{Actions: ActBack})
		d.press(a)
		if got := d.names(); !slices.Equal(got, []string{"a", "top"}) || d.cursorName() != "a" {
			t.Errorf("mode %d: names = %v with the cursor on %q, want [a top] on a", mode, got, d.cursorName())
		}
	}
}

func TestStateResolvesNavigation(t *testing.T) {
	cfg := newConfig(newTestFS(sampleFS()), ModeFile)
	var resolved []string
	cfg.Resolve = func(p string) string {
		resolved = append(resolved, p)
		return p
	}
	d := newDriver(t, cfg)
	d.press(ActNavigate)
	d.press(ActBack)
	if !slices.Equal(resolved, []string{"sub", "."}) {
		t.Errorf("resolved %v", resolved)
	}
}
