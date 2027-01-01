package core

import (
	"slices"
	"sort"
	"strings"
)

// Mode is the picker mode, numbered like finder.Mode.
type Mode int

// The picker modes.
const (
	ModeFile Mode = iota
	ModeFolder
	ModeAny
	ModeMultiple
)

// Status is the picker's lifecycle state, numbered like finder.State.
type Status int

// The lifecycle states.
const (
	Browsing Status = iota
	Selected
	Cancelled
)

// Config is the picker's configuration, fixed for its lifetime.
type Config struct {
	// FS is the backend; the picker only uses its path methods and checks
	// whether it is a WritableFileSystem. Reads and writes are Effects.
	FS FileSystem
	// Dir is the start directory, in FS's path space.
	Dir   string
	Mode  Mode
	Title string
	// ShowHidden shows hidden entries from the start and disables the toggle.
	ShowHidden  bool
	Filters     []string
	Extensions  []string
	MaxRows     int
	Interactive bool
	FuzzySearch bool
	Preview     bool
	// PreviewFrame is the width of the border and padding around the pane.
	PreviewFrame int
	// Resolve, when set, maps every directory the picker navigates to, for
	// symlink expansion.
	Resolve func(string) string

	// Help names the keys and descriptions of the bindings in the help bar.
	Help HelpKeys
	// HelpWidth measures a help item as rendered, and HelpSepWidth the
	// separator between items, so the help bar wraps like it renders.
	HelpWidth    func(HelpItem) int
	HelpSepWidth int
	// DeleteWidth is the narrowest width, as rendered, that shows the
	// whole delete prompt with the name shortened to "…".
	DeleteWidth int
	// DeleteHeight is the fewest rows that show the highlighted entry above
	// the delete prompt.
	DeleteHeight int

	// Width and Height are the terminal size until the first Resize.
	Width, Height int
}

// HelpKeys holds the help text of each KeyMap binding.
type HelpKeys struct {
	Select, Navigate, SelectDir, Toggle, ToggleAll, Back, Search, Hidden,
	NewFile, NewFolder, Delete, Cancel HelpItem
}

// State is the picker's state machine. Apply feeds it events; Frame describes
// what to show. A State is a value, but copies share their selection map.
type State struct {
	cfg Config

	dir string
	// listedDir is the directory entries belong to. It differs from dir while
	// a newly opened directory is being read.
	listedDir string
	entries   []Entry
	cursor    int
	offset    int
	selected  map[string]struct{}
	err       error
	status    Status
	// readSeq numbers the latest directory read; other results are dropped.
	readSeq uint64

	showHidden bool

	searching  bool
	searchTerm string
	allEntries []Entry
	// matchIdx maps an entry path to the byte offsets of its fuzzy-matched
	// characters, used to highlight matches while searching.
	matchIdx map[string][]int

	input     InputKind
	inputText string

	returnTo  string
	statusMsg string

	pending *pendingWrite

	preview previewCache

	width  int
	height int
}

// maxPathDepth bounds walks up a path, so that a custom FileSystem whose Parent
// never settles on a root cannot hang the caller's UI.
const maxPathDepth = 256

// pendingWrite is a Write effect waiting for its WriteDone.
type pendingWrite struct {
	op   WriteOp
	name string
	// path is the removed path, for Remove only.
	path string
	// prev is the highlighted path before the key that asked for the write.
	prev string
}

// readOnlyMsg is shown when an interactive action is attempted on a
// filesystem that does not support writes (e.g. a custom io/fs.FS).
const readOnlyMsg = "Filesystem is read-only"

// New returns the state for a picker that has not read its directory yet.
func New(cfg Config) State {
	return State{
		cfg:        cfg,
		dir:        cfg.Dir,
		selected:   make(map[string]struct{}),
		showHidden: cfg.ShowHidden,
		width:      cfg.Width,
		height:     cfg.Height,
	}
}

// Init returns the effect that reads the start directory. It must not advance
// readSeq: the adapter calls it on a copy of the State that is then discarded.
func (s *State) Init() Effects {
	return Effects{ReadDir: &ReadDir{
		Dir:        s.dir,
		Seq:        s.readSeq,
		ShowHidden: s.showHidden,
		Filters:    s.cfg.Filters,
		Extensions: s.cfg.Extensions,
	}}
}

// Status returns the lifecycle state.
func (s *State) Status() Status {
	return s.status
}

// Done reports whether the user has finished, by selecting or cancelling.
func (s *State) Done() bool {
	return s.status != Browsing
}

// Err returns the last directory-read error.
func (s *State) Err() error {
	return s.err
}

// SelectedPath returns the single selected path once the user has selected,
// or "". In ModeMultiple it returns the first of SelectedPaths.
func (s *State) SelectedPath() string {
	if s.status != Selected {
		return ""
	}
	if s.cfg.Mode == ModeMultiple {
		if paths := s.SelectedPaths(); len(paths) > 0 {
			return paths[0]
		}
		return ""
	}
	return s.currentPath()
}

// SelectedPaths returns the selected paths in sorted order once the user has
// selected, or nil.
func (s *State) SelectedPaths() []string {
	if s.status != Selected {
		return nil
	}
	if s.cfg.Mode == ModeMultiple {
		paths := make([]string, 0, len(s.selected))
		for p := range s.selected {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		return paths
	}
	if p := s.SelectedPath(); p != "" {
		return []string{p}
	}
	return nil
}

// Apply handles an event and returns the I/O it asks for.
func (s *State) Apply(ev Event) Effects {
	switch ev := ev.(type) {
	case Resize:
		s.width = ev.Width
		s.height = ev.Height
		s.fixOffset()
		return s.resizePreview()

	case DirRead:
		return s.dirRead(ev)

	case PreviewLoaded:
		if ev.Path != s.preview.path || ev.Seq != s.preview.seq {
			return Effects{}
		}
		s.preview.text = ev.Text
		s.preview.raw = ev.Raw
		s.preview.children = ev.Children
		s.preview.loading = false
		return Effects{}

	case Key:
		if s.Done() {
			return Effects{}
		}
		prev := s.currentPath()
		fx := s.key(ev)
		if fx.Write != nil {
			s.pending.prev = prev
			return fx
		}
		return s.refreshPreview(fx, prev)

	case WriteDone:
		p := s.pending
		s.pending = nil
		return s.refreshPreview(s.writeDone(p, ev), p.prev)

	case Paste:
		prev := s.currentPath()
		s.paste(ev.Text)
		return s.refreshPreview(Effects{}, prev)
	}
	return Effects{}
}

// refreshPreview loads the preview when the highlighted entry changed or a
// closed prompt left the pane taller, and no other effect is pending (a
// directory read refreshes it via DirRead instead).
func (s *State) refreshPreview(fx Effects, prev string) Effects {
	if !fx.none() || s.Done() {
		return fx
	}
	if s.currentPath() != prev {
		fx.Preview = s.loadPreview()
		return fx
	}
	return s.resizePreview()
}

func (s *State) readDir() Effects {
	s.readSeq++
	return s.Init()
}

func (s *State) dirRead(r DirRead) Effects {
	if s.Done() || r.Seq != s.readSeq {
		return Effects{}
	}
	// The delete prompt acts on the highlighted entry, so it must close unless
	// that same path can stay highlighted.
	deleting := ""
	if s.input == InputDelete {
		deleting = s.currentPath()
		s.input = InputNone
	}
	if r.Err != nil {
		s.err = r.Err
		s.searching = false
		s.searchTerm = ""
		s.allEntries = nil
		s.entries = nil
		s.cursor = 0
		s.offset = 0
		return Effects{}
	}
	s.entries = r.Entries
	s.dir = r.Dir
	s.listedDir = r.Dir
	s.cursor = 0
	s.offset = 0
	s.err = nil
	if s.searching {
		s.allEntries = r.Entries
		s.filterEntries()
	}

	if s.returnTo != "" {
		for i, e := range s.entries {
			if e.Name == s.returnTo {
				s.cursor = i
				s.fixOffset()
				break
			}
		}
		s.returnTo = ""
	}
	if deleting != "" {
		for i, e := range s.entries {
			if e.Path == deleting {
				s.input = InputDelete
				s.cursor = i
				s.fixOffset()
				break
			}
		}
	}
	return Effects{Preview: s.loadPreview()}
}

// finish records how the picker ended.
func (s *State) finish(st Status) Effects {
	s.status = st
	return Effects{Finish: true}
}

// currentPath returns the path of the highlighted entry, or "" if none.
func (s *State) currentPath() string {
	if s.cursor >= 0 && s.cursor < len(s.entries) {
		return s.entries[s.cursor].Path
	}
	return ""
}

func (s *State) key(k Key) Effects {
	if s.searching {
		return s.searchKey(k)
	}
	if s.input != InputNone {
		fx := s.inputKey(k)
		if s.input == InputNone && s.offset > 0 {
			s.fixOffset()
		}
		return fx
	}

	s.statusMsg = ""

	a := k.Actions
	switch {
	case a&ActCancel != 0:
		return s.finish(Cancelled)

	case a&ActUp != 0:
		s.cursorUp()

	case a&ActDown != 0:
		s.cursorDown()

	case a&ActPageUp != 0:
		s.pageUp()

	case a&ActPageDown != 0:
		s.pageDown()

	case a&ActHome != 0:
		s.cursor = 0
		s.offset = 0

	case a&ActEnd != 0:
		s.cursor = max(0, len(s.entries)-1)
		s.fixOffset()

	case a&ActHidden != 0 && !s.cfg.ShowHidden:
		s.showHidden = !s.showHidden
		return s.readDir()

	case a&ActSearch != 0:
		s.searching = true
		s.searchTerm = ""
		s.allEntries = make([]Entry, len(s.entries))
		copy(s.allEntries, s.entries)

	case a&ActBack != 0:
		parent := s.resolve(s.cfg.FS.Parent(s.dir))
		if parent != s.dir {
			s.returnTo = s.cfg.FS.Base(s.dir)
			s.dir = parent
			return s.readDir()
		}
		s.statusMsg = "At highest level — press q to quit"

	case a&ActNavigate != 0:
		return s.navigate()

	case a&ActSelectDir != 0:
		return s.selectDir()

	case a&ActNewFile != 0 && s.cfg.Interactive && s.cfg.Mode != ModeFolder:
		if !s.writable() {
			s.statusMsg = readOnlyMsg
			return Effects{}
		}
		s.input = InputNewFile
		s.inputText = ""

	case a&ActNewFolder != 0 && s.cfg.Interactive,
		a&ActNewFile != 0 && s.cfg.Interactive && s.cfg.Mode == ModeFolder:
		if !s.writable() {
			s.statusMsg = readOnlyMsg
			return Effects{}
		}
		s.input = InputNewFolder
		s.inputText = ""

	case a&ActDelete != 0 && s.cfg.Interactive:
		if !s.writable() {
			s.statusMsg = readOnlyMsg
			return Effects{}
		}
		if len(s.entries) > 0 && s.dir != s.listedDir {
			s.statusMsg = "Still loading"
			return Effects{}
		}
		if len(s.entries) > 0 {
			s.input = InputDelete
		}

	default:
		return s.selectionKey(k)
	}

	// Opening a prompt can take a row away from the list.
	if s.searching || s.input != InputNone {
		s.fixOffset()
	}
	return Effects{}
}

// navigate opens the highlighted directory. In multi-select mode, selections
// are preserved across directories.
func (s *State) navigate() Effects {
	if len(s.entries) == 0 {
		return Effects{}
	}
	entry := s.entries[s.cursor]
	if entry.IsDir {
		s.dir = s.resolve(entry.Path)
		s.returnTo = ""
		return s.readDir()
	}
	return Effects{}
}

// selectDir selects the current directory.
func (s *State) selectDir() Effects {
	if s.cfg.Mode == ModeFolder || s.cfg.Mode == ModeAny {
		s.entries = []Entry{{
			Name:  ".",
			Path:  s.dir,
			IsDir: true,
		}}
		s.cursor = 0
		return s.finish(Selected)
	}
	return Effects{}
}

func (s *State) selectionKey(k Key) Effects {
	if len(s.entries) == 0 {
		return Effects{}
	}

	entry := s.entries[s.cursor]
	a := k.Actions

	switch {
	case a&ActToggle != 0 && s.cfg.Mode == ModeAny:
		return s.finish(Selected)

	case a&ActToggle != 0 && s.cfg.Mode == ModeMultiple:
		if _, ok := s.selected[entry.Path]; ok {
			delete(s.selected, entry.Path)
		} else {
			s.selected[entry.Path] = struct{}{}
		}
		s.cursorDown()

	case a&ActToggleAll != 0 && s.cfg.Mode == ModeMultiple:
		allSelected := true
		for _, e := range s.entries {
			if _, ok := s.selected[e.Path]; !ok {
				allSelected = false
				break
			}
		}
		if allSelected {
			for _, e := range s.entries {
				delete(s.selected, e.Path)
			}
		} else {
			for _, e := range s.entries {
				s.selected[e.Path] = struct{}{}
			}
		}

	case a&ActSelect != 0:
		switch s.cfg.Mode {
		case ModeFile:
			if entry.IsDir {
				s.dir = s.resolve(entry.Path)
				s.returnTo = ""
				return s.readDir()
			}
			return s.finish(Selected)

		case ModeFolder:
			if entry.IsDir {
				return s.finish(Selected)
			}

		case ModeAny:
			if entry.IsDir {
				s.dir = s.resolve(entry.Path)
				s.returnTo = ""
				return s.readDir()
			}
			return s.finish(Selected)

		case ModeMultiple:
			if entry.IsDir {
				s.dir = s.resolve(entry.Path)
				s.returnTo = ""
				return s.readDir()
			}
			if len(s.selected) > 0 {
				return s.finish(Selected)
			}
			s.selected[entry.Path] = struct{}{}
			return s.finish(Selected)
		}
	}

	return Effects{}
}

func (s *State) searchKey(k Key) Effects {
	switch k.Edit {
	case EditEscape:
		s.searching = false
		s.searchTerm = ""
		s.entries = s.allEntries
		s.allEntries = nil
		s.cursor = 0
		s.offset = 0

	case EditEnter:
		s.searching = false
		s.searchTerm = ""
		s.allEntries = nil
		if s.cursor >= len(s.entries) {
			s.cursor = max(0, len(s.entries)-1)
		}
		s.offset = 0
		s.fixOffset()

	case EditBackspace:
		s.searchTerm = dropLastRune(s.searchTerm)
		s.filterEntries()

	default:
		if k.Text != "" {
			s.searchTerm += k.Text
			s.filterEntries()
		}
	}
	return Effects{}
}

// paste adds bracketed-paste text to the search term or to the new file or
// folder name, as if it had been typed. Elsewhere a paste is ignored.
func (s *State) paste(text string) {
	switch {
	case s.searching:
		s.searchTerm += text
		s.filterEntries()
	case s.input == InputNewFile || s.input == InputNewFolder:
		s.inputText += text
	}
}

// inputKey handles a key at the new file, new folder or delete prompt.
func (s *State) inputKey(k Key) Effects {
	switch s.input {
	case InputNewFile, InputNewFolder:
		return s.createKey(k)
	case InputDelete:
		return s.deleteKey(k)
	}
	return Effects{}
}

func (s *State) createKey(k Key) Effects {
	switch k.Edit {
	case EditEscape:
		s.input = InputNone
		s.inputText = ""

	case EditEnter:
		name := strings.TrimSpace(s.inputText)
		op := CreateDir
		if s.input == InputNewFile {
			op = CreateFile
		}
		s.input = InputNone
		s.inputText = ""
		if name == "" {
			return Effects{}
		}
		if !s.writable() {
			s.statusMsg = readOnlyMsg
			return Effects{}
		}
		if op == CreateFile && strings.HasSuffix(name, "/") {
			name = strings.TrimRight(name, "/")
			if name == "" {
				return Effects{}
			}
			op = CreateDir
		}
		s.pending = &pendingWrite{op: op, name: name}
		return Effects{Write: &Write{Op: op, Dir: s.dir, Name: name}}

	case EditBackspace:
		s.inputText = dropLastRune(s.inputText)

	default:
		s.inputText += k.Text
	}
	return Effects{}
}

func (s *State) deleteKey(k Key) Effects {
	s.input = InputNone

	if k.Text != "y" && k.Text != "Y" {
		return Effects{}
	}
	if s.width > 0 && s.width < s.cfg.DeleteWidth || s.height > 0 && s.height < s.cfg.DeleteHeight {
		s.statusMsg = "Too small to delete"
		return Effects{}
	}
	if !s.writable() {
		s.statusMsg = readOnlyMsg
		return Effects{}
	}
	if s.cursor < 0 || s.cursor >= len(s.entries) {
		return Effects{}
	}
	entry := s.entries[s.cursor]
	s.pending = &pendingWrite{op: Remove, name: entry.Name, path: entry.Path}
	return Effects{Write: &Write{Op: Remove, Path: entry.Path, Selected: s.selectedBelow(entry.Path)}}
}

// selectedBelow returns the selected paths at or below path.
func (s *State) selectedBelow(path string) []string {
	var below []string
	for sel := range s.selected {
		dir := sel
		for range maxPathDepth {
			if dir == path {
				below = append(below, sel)
				break
			}
			parent := s.cfg.FS.Parent(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return below
}

func (s *State) writeDone(p *pendingWrite, done WriteDone) Effects {
	if done.Err != nil {
		s.statusMsg = "Error: " + done.Err.Error()
		if p.op != Remove {
			return Effects{}
		}
		for _, sel := range done.Gone {
			delete(s.selected, sel)
		}
		s.returnTo = p.name
		return s.readDir()
	}
	if p.op == Remove {
		s.statusMsg = "Deleted: " + p.name
		for _, sel := range s.selectedBelow(p.path) {
			delete(s.selected, sel)
		}
		// Copies of the State share the entries, so build a new slice.
		s.entries = slices.Concat(s.entries[:s.cursor], s.entries[s.cursor+1:])
		if len(s.entries) > 0 {
			s.cursor = min(s.cursor, len(s.entries)-1)
			s.returnTo = s.entries[s.cursor].Name
		}
		s.offset = 0
		s.fixOffset()
		// Only drops the deleted entry's preview; the re-read asks for the next.
		s.loadPreview()
	} else {
		s.returnTo = p.name
	}
	return s.readDir()
}

// dropLastRune removes the last rune of s, if any.
func dropLastRune(s string) string {
	if len(s) == 0 {
		return s
	}
	runes := []rune(s)
	return string(runes[:len(runes)-1])
}

// filterEntries filters the visible entries based on the current search term.
func (s *State) filterEntries() {
	s.matchIdx = nil
	if s.searchTerm == "" {
		s.entries = s.allEntries
	} else {
		s.entries, s.matchIdx = Filter(s.allEntries, s.searchTerm, s.cfg.FuzzySearch)
	}
	s.cursor = 0
	s.offset = 0
}

func (s *State) cursorUp() {
	if s.cursor > 0 {
		s.cursor--
		if s.cursor < s.offset {
			s.offset = s.cursor
		}
	}
}

func (s *State) cursorDown() {
	if s.cursor < len(s.entries)-1 {
		s.cursor++
		s.fixOffset()
	}
}

func (s *State) pageUp() {
	visible := s.visibleRows()
	s.cursor -= visible
	if s.cursor < 0 {
		s.cursor = 0
	}
	s.offset -= visible
	if s.offset < 0 {
		s.offset = 0
	}
}

func (s *State) pageDown() {
	if len(s.entries) == 0 {
		return
	}
	visible := s.visibleRows()
	s.cursor += visible
	if s.cursor >= len(s.entries) {
		s.cursor = len(s.entries) - 1
	}
	s.fixOffset()
}

func (s *State) fixOffset() {
	visible := s.visibleRows()
	if s.cursor >= s.offset+visible {
		s.offset = s.cursor - visible + 1
	}
	// When the list grows, scroll back just enough to fill the last page.
	s.offset = max(0, min(s.offset, s.cursor, len(s.entries)-visible))
}

func (s *State) visibleRows() int {
	header := 4 // title and path, two lines each
	if s.cfg.Mode == ModeFolder || s.cfg.Mode == ModeAny {
		header++ // "press s to select" hint
	}
	// Reserve space for the status bar, spacing and a blank bottom row.
	// The help bar wraps with width, so its height is measured below.
	chrome := header + 3
	if s.searching {
		chrome++ // search prompt line
	}
	if s.input != InputNone {
		chrome++ // new file/folder or delete-confirm prompt line
	}
	rows := s.height - chrome
	h := rows - len(s.helpLines())
	if s.cfg.MaxRows > 0 && s.cfg.MaxRows < h {
		h = s.cfg.MaxRows
	}
	if h < 3 {
		h = 3
	}
	if s.searching || s.input != InputNone {
		// The prompt must stay on screen, so it takes the place of the blank
		// row and the help bar, then of list rows.
		h = max(1, min(h, rows+1))
	} else if s.height > 0 {
		// The footer can be clipped, but even the three-row minimum
		// must fit below the header for the cursor to stay visible.
		h = max(1, min(h, s.height-header))
	}
	return h
}

// writable reports whether the filesystem supports create/delete.
func (s *State) writable() bool {
	_, ok := s.cfg.FS.(WritableFileSystem)
	return ok
}

// resolve applies Config.Resolve, if set.
func (s *State) resolve(p string) string {
	if s.cfg.Resolve != nil {
		return s.cfg.Resolve(p)
	}
	return p
}
