package finder

import (
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// ErrCancelled is returned when the user cancels the picker without selecting.
var ErrCancelled = errors.New("picker cancelled")

// PickFile opens an interactive file picker and returns the selected file path.
// Returns ErrCancelled if the user exits without selecting.
func PickFile(opts ...Option) (string, error) {
	o := DefaultOptions()
	o.Mode = ModeFile
	o.Title = defaultTitle(ModeFile)
	for _, fn := range opts {
		fn(&o)
	}

	result, err := runPicker(o)
	if err != nil {
		return "", err
	}
	if len(result) == 0 {
		return "", ErrCancelled
	}
	return result[0], nil
}

// PickFolder opens an interactive folder picker and returns the selected directory path.
// Returns ErrCancelled if the user exits without selecting.
func PickFolder(opts ...Option) (string, error) {
	o := DefaultOptions()
	o.Mode = ModeFolder
	o.Title = defaultTitle(ModeFolder)
	for _, fn := range opts {
		fn(&o)
	}

	result, err := runPicker(o)
	if err != nil {
		return "", err
	}
	if len(result) == 0 {
		return "", ErrCancelled
	}
	return result[0], nil
}

// PickAny opens an interactive picker that allows selecting either a file or
// a folder. Press enter to select a file or open a directory, space/tab to
// select the highlighted item (file or directory), or s to select the current
// directory.
// Returns ErrCancelled if the user exits without selecting.
func PickAny(opts ...Option) (string, error) {
	o := DefaultOptions()
	o.Mode = ModeAny
	o.Title = defaultTitle(ModeAny)
	for _, fn := range opts {
		fn(&o)
	}

	result, err := runPicker(o)
	if err != nil {
		return "", err
	}
	if len(result) == 0 {
		return "", ErrCancelled
	}
	return result[0], nil
}

// PickMultiple opens an interactive multi-select file picker and returns
// all selected paths. Returns ErrCancelled if the user exits without selecting.
func PickMultiple(opts ...Option) ([]string, error) {
	o := DefaultOptions()
	o.Mode = ModeMultiple
	o.Title = defaultTitle(ModeMultiple)
	for _, fn := range opts {
		fn(&o)
	}

	result, err := runPicker(o)
	if err != nil {
		return nil, err
	}
	if len(result) == 0 {
		return nil, ErrCancelled
	}
	return result, nil
}

// New builds a picker Model for embedding in your own Bubble Tea program. The
// returned model is in embedded mode: it never calls tea.Quit and instead
// reports completion via a finder.DoneMsg (and its State method).
//
// Wire it like any Bubble Tea sub-model: call Init and run the returned command,
// forward messages to Update, render with View, and watch for finder.DoneMsg
// (or poll State) to read the result with SelectedPath / SelectedPaths.
//
// For a standalone picker that owns the terminal, use PickFile/PickFolder/
// PickAny/PickMultiple instead.
func New(opts ...Option) Model {
	o := DefaultOptions()
	o.Embedded = true
	o.Title = ""
	for _, fn := range opts {
		fn(&o)
	}
	if o.Title == "" {
		o.Title = defaultTitle(o.Mode)
	}
	return NewModel(o)
}

// defaultTitle returns the header shown for mode when the caller sets none.
func defaultTitle(mode Mode) string {
	switch mode {
	case ModeFolder:
		return "Select a folder"
	case ModeAny:
		return "Select a file or folder"
	case ModeMultiple:
		return "Select files (space to toggle, enter to confirm)"
	default:
		return "Select a file"
	}
}

// program adapts a Model to tea.Model so the Pick* functions can run it as
// the whole program.
type program struct {
	m Model
}

func (p program) Init() tea.Cmd {
	return p.m.Init()
}

func (p program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	p.m, cmd = p.m.Update(msg)
	return p, cmd
}

func (p program) View() tea.View {
	v := tea.NewView(p.m.View())
	v.AltScreen = true
	return v
}

func runPicker(opts Options) ([]string, error) {
	p := tea.NewProgram(program{m: NewModel(opts)})
	finalModel, err := p.Run()
	if err != nil {
		return nil, fmt.Errorf("picker error: %w", err)
	}

	fm := finalModel.(program).m
	if fm.Err() != nil {
		return nil, fm.Err()
	}

	return fm.SelectedPaths(), nil
}
