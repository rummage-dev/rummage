package finder

import (
	"path/filepath"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/rummage-dev/rummage/internal/core"
	"golang.org/x/term"
)

// State describes where the picker is in its lifecycle. It lets a parent
// program that embeds the picker (see New) detect when the user has finished.
type State int

const (
	// StateBrowsing means the user is still navigating and has not finished.
	StateBrowsing State = iota
	// StateSelected means the user confirmed a selection; read it with
	// SelectedPath or SelectedPaths.
	StateSelected
	// StateCancelled means the user dismissed the picker without selecting.
	StateCancelled
)

// DoneMsg is emitted (as a tea.Cmd result) when an embedded picker finishes,
// so a parent program can react in its own Update. It is not sent in the
// standalone Pick* API, which ends its own program instead.
type DoneMsg struct {
	State State
	Paths []string
}

// Model is the file picker as a Bubble Tea sub-model. It has the Init, Update
// and View methods of the components in Bubbles: Update returns a Model rather
// than a tea.Model, and View returns a string, so a parent program calls them
// from its own model instead of passing a Model to tea.NewProgram.
type Model struct {
	core        core.State
	keys        KeyMap
	styles      Styles
	fsys        FileSystem
	previewFunc PreviewFunc
	quitting    bool

	// standalone is true when the model owns its tea.Program (the Pick*
	// one-liner API) and may therefore emit tea.Quit. When embedded in a
	// parent program it is false: completion is signalled via DoneMsg instead.
	standalone bool
}

// NewModel creates a new picker model with the given options.
func NewModel(opts Options) Model {
	w, h, _ := term.GetSize(0)
	if w == 0 {
		w = 80
	}
	if h == 0 {
		h = 24
	}

	var fsys FileSystem = osFS{}
	if opts.FS != nil {
		fsys = opts.FS
	}
	_, isOS := fsys.(osFS)

	startDir := opts.StartDir
	if isOS {
		if startDir == "" {
			startDir = fsys.Root()
		}
		startDir = expandHome(startDir)
		if abs, err := filepath.Abs(startDir); err == nil {
			startDir = abs
		}
		if opts.ExpandSymlinks {
			startDir = ResolvePath(startDir)
		}
	} else {
		// Symlink expansion is OS-specific and meaningless for a custom FS.
		opts.ExpandSymlinks = false
		if _, isAdapter := fsys.(fsAdapter); isAdapter {
			// io/fs paths are relative, so an absolute StartDir cannot name a
			// directory in it.
			if startDir == "" || filepath.IsAbs(startDir) {
				startDir = fsys.Root()
			} else {
				startDir = cleanFSPath(startDir)
			}
		} else if startDir == "" || startDir == opts.defaultStartDir {
			startDir = fsys.Root()
		}
	}

	keys := DefaultKeyMap()
	if opts.KeyMap != nil {
		keys = *opts.KeyMap
	}
	styles := DefaultStyles()
	if opts.Styles != nil {
		styles = *opts.Styles
	}

	var resolve func(string) string
	if opts.ExpandSymlinks {
		resolve = ResolvePath
	}

	// The title, the path, the highlighted row and the prompt.
	deleteHeight := lipgloss.Height(styles.Title.Render("x")) + lipgloss.Height(styles.Path.Render("x")) + 2
	if opts.Mode == ModeFolder || opts.Mode == ModeAny {
		deleteHeight++ // "press 's' to select" hint
	}

	return Model{
		core: core.New(core.Config{
			FS:           fsys,
			Dir:          startDir,
			Mode:         core.Mode(opts.Mode),
			Title:        opts.Title,
			ShowHidden:   opts.ShowHidden,
			Filters:      opts.Filters,
			Extensions:   opts.Extensions,
			MaxRows:      opts.Height,
			Interactive:  opts.Interactive,
			FuzzySearch:  opts.FuzzySearch,
			Preview:      opts.Preview,
			PreviewFrame: styles.PreviewBorder.GetHorizontalFrameSize(),
			Resolve:      resolve,
			Help:         helpKeys(keys),
			HelpWidth:    func(it core.HelpItem) int { return lipgloss.Width(renderHelpItem(styles, it)) },
			HelpSepWidth: lipgloss.Width(styles.HelpSep.Render(helpSep)),
			DeleteWidth:  lipgloss.Width(renderDeletePrompt(styles, "…")),
			DeleteHeight: deleteHeight,
			Width:        w,
			Height:       h,
		}),
		keys:        keys,
		styles:      styles,
		fsys:        fsys,
		previewFunc: opts.PreviewFunc,
		standalone:  !opts.Embedded,
	}
}

func helpKeys(k KeyMap) core.HelpKeys {
	item := func(b key.Binding) core.HelpItem {
		return core.HelpItem{Key: b.Help().Key, Desc: b.Help().Desc}
	}
	return core.HelpKeys{
		Select:    item(k.Select),
		Navigate:  item(k.Navigate),
		SelectDir: item(k.SelectDir),
		Toggle:    item(k.Toggle),
		ToggleAll: item(k.ToggleAll),
		Back:      item(k.Back),
		Search:    item(k.Search),
		Hidden:    item(k.Hidden),
		NewFile:   item(k.NewFile),
		NewFolder: item(k.NewFolder),
		Delete:    item(k.Delete),
		Cancel:    item(k.Cancel),
	}
}

// Init returns the command that reads the start directory. A parent program
// runs it from its own Init.
func (m Model) Init() tea.Cmd {
	return m.readDir(*m.core.Init().ReadDir)
}

// State returns the picker's lifecycle state. Embedded parents use it (or watch
// for DoneMsg) to detect when the user has finished.
func (m Model) State() State {
	return State(m.core.Status())
}

// Done reports whether the user has finished with the picker (either selected
// or cancelled). Once done, Update ignores key messages and pending directory
// reads, so the result and DoneMsg do not change; window-size messages still
// apply.
func (m Model) Done() bool {
	return m.core.Done()
}

// SelectedPath returns the single selected path after the picker closes.
// Returns empty string if nothing was selected. In ModeMultiple it returns the
// first of SelectedPaths, i.e. the lowest path in sorted order.
func (m Model) SelectedPath() string {
	return m.core.SelectedPath()
}

// SelectedPaths returns all selected paths (for multi-select mode).
// Paths are returned in sorted order for deterministic results.
func (m Model) SelectedPaths() []string {
	return m.core.SelectedPaths()
}

// Err returns any error that occurred during picker operation.
func (m Model) Err() error {
	return m.core.Err()
}

// Update handles a message and returns the updated model and an optional
// command, like the Update method of a Bubble Tea model. A parent program
// stores the returned Model and runs the command.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	var ev core.Event
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		ev = core.Resize{Width: msg.Width, Height: msg.Height}
	case tea.KeyPressMsg:
		ev = m.keyEvent(msg)
	case tea.PasteMsg:
		ev = core.Paste{Text: msg.Content}
	case core.DirRead:
		ev = msg
	case core.PreviewLoaded:
		ev = msg
	default:
		return m, nil
	}

	fx := m.core.Apply(ev)
	if fx.Write != nil {
		// Writes are quick and their result shows at once, so they run here
		// rather than in a command.
		done := core.WriteDone{Err: m.write(*fx.Write)}
		if done.Err != nil {
			done.Gone = core.Gone(m.fsys, fx.Write.Selected)
		}
		fx = m.core.Apply(done)
	}

	switch {
	case fx.Finish:
		if m.standalone {
			m.quitting = true
			return m, tea.Quit
		}
		done := DoneMsg{State: m.State(), Paths: m.SelectedPaths()}
		return m, func() tea.Msg { return done }
	case fx.ReadDir != nil:
		return m, m.readDir(*fx.ReadDir)
	case fx.Preview != nil:
		return m, m.loadPreview(*fx.Preview)
	}
	return m, nil
}

// keyEvent translates a key press: every binding it matches, and what it
// types.
func (m Model) keyEvent(msg tea.KeyPressMsg) core.Event {
	k := core.Key{Text: msg.Text}
	switch msg.Code {
	case tea.KeyEscape:
		k.Edit = core.EditEscape
	case tea.KeyEnter:
		k.Edit = core.EditEnter
	case tea.KeyBackspace:
		k.Edit = core.EditBackspace
	}
	for _, b := range []struct {
		binding key.Binding
		action  core.Action
	}{
		{m.keys.Up, core.ActUp},
		{m.keys.Down, core.ActDown},
		{m.keys.PageUp, core.ActPageUp},
		{m.keys.PageDown, core.ActPageDown},
		{m.keys.Home, core.ActHome},
		{m.keys.End, core.ActEnd},
		{m.keys.Navigate, core.ActNavigate},
		{m.keys.Back, core.ActBack},
		{m.keys.Select, core.ActSelect},
		{m.keys.SelectDir, core.ActSelectDir},
		{m.keys.Toggle, core.ActToggle},
		{m.keys.ToggleAll, core.ActToggleAll},
		{m.keys.Hidden, core.ActHidden},
		{m.keys.Cancel, core.ActCancel},
		{m.keys.Search, core.ActSearch},
		{m.keys.NewFile, core.ActNewFile},
		{m.keys.NewFolder, core.ActNewFolder},
		{m.keys.Delete, core.ActDelete},
	} {
		if key.Matches(msg, b.binding) {
			k.Actions |= b.action
		}
	}
	return k
}

// readDir returns the command that lists a directory, delivered to Update as
// a core.DirRead.
func (m Model) readDir(r core.ReadDir) tea.Cmd {
	fsys := m.fsys
	return func() tea.Msg {
		return core.LoadDir(fsys, r)
	}
}

// write performs a create or delete. The core asks for one only when the
// filesystem is writable.
func (m Model) write(w core.Write) error {
	wfs := m.fsys.(WritableFileSystem)
	switch w.Op {
	case core.CreateFile:
		return wfs.CreateFile(w.Dir, w.Name)
	case core.CreateDir:
		return wfs.CreateDir(w.Dir, w.Name)
	default:
		return wfs.Remove(w.Path)
	}
}
