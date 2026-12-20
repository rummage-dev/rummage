package core

import "fmt"

// Frame is everything the picker shows, as plain data. The adapter styles and
// lays it out; the core never produces escape sequences.
type Frame struct {
	// Width and Height are the terminal size the frame is clamped to.
	Width, Height int

	// Title is the caller's header text.
	Title string
	// Breadcrumb is the current directory as the filesystem displays it.
	Breadcrumb SafeText
	// SelectHint asks for the "press 's'" hint of the folder and any modes.
	SelectHint bool
	// Error is the directory-read error banner. When it is set, nothing below
	// it is shown.
	Error SafeText

	// Multi marks rows with a selection checkbox.
	Multi bool
	// Empty reports that the directory has no entries to list.
	Empty bool
	// Rows are the visible entries, top to bottom.
	Rows []Row
	// ListWidth is the width of the entry list in cells.
	ListWidth int
	// Preview is the preview pane, or nil when it is not shown.
	Preview *Preview

	// Status holds the scroll position and selection count, when shown.
	Status []string
	// Searching reports an active search; Search is its text.
	Searching bool
	Search    SafeText
	// Input is the interactive prompt, if any. InputText is the typed name, or
	// for InputDelete the display name of the entry to delete.
	Input     InputKind
	InputText SafeText
	// Message is the one-line status message, such as a create error.
	Message SafeText

	// Help is the help bar, already wrapped to the width: one slice per line.
	Help [][]HelpItem
}

// Row is one entry in the list.
type Row struct {
	// Name is the entry's display name, with a trailing "/" for a directory.
	Name SafeText
	// Size is the formatted size of a file, empty for a directory.
	Size     string
	Dir      bool
	Hidden   bool
	Cursor   bool
	Selected bool
	// Match lists, in ascending order, the rune positions in Name that matched
	// the search and are highlighted.
	Match []int
}

// Preview is the preview pane.
type Preview struct {
	// Width and Height are the pane's content size in the current layout.
	Width, Height int
	// Text is the pane's content: the built-in preview or the loading
	// placeholder. Raw replaces it when it holds a custom PreviewFunc's output.
	Text SafeText
	Raw  RawANSI
	// ClipWidth and ClipHeight are the size the content was last fitted to,
	// which can lag the layout until the next load or resize.
	ClipWidth, ClipHeight int
}

// InputKind is the interactive prompt being shown.
type InputKind int

// The interactive prompts.
const (
	InputNone InputKind = iota
	InputNewFile
	InputNewFolder
	InputDelete
)

// HelpItem is a key and its description in the help bar.
type HelpItem struct {
	Key  string
	Desc string
}

// MatchRunes maps byte offsets into name, as the fuzzy matcher returns them, to
// rune positions. Sanitizing replaces one rune with one rune but can change
// its length in bytes (U+0085 becomes '?'), so positions stay valid in the
// sanitized display name where byte offsets would not.
func MatchRunes(name string, offsets []int) []int {
	if len(offsets) == 0 {
		return nil
	}
	want := make(map[int]bool, len(offsets))
	for _, i := range offsets {
		want[i] = true
	}
	var runes []int
	n := 0
	for i := range name {
		if want[i] {
			runes = append(runes, n)
		}
		n++
	}
	return runes
}

// WrapHelp breaks the help bar into lines no wider than width cells (80 when
// width is not positive). itemWidth measures an item as rendered and sepWidth
// is the width of the separator between items on a line.
func WrapHelp(items []HelpItem, width int, itemWidth func(HelpItem) int, sepWidth int) [][]HelpItem {
	if width <= 0 {
		width = 80
	}
	var lines [][]HelpItem
	var line []HelpItem
	lineWidth := 0
	for _, it := range items {
		w := itemWidth(it)
		if len(line) > 0 && lineWidth+sepWidth+w > width {
			lines = append(lines, line)
			line, lineWidth = nil, 0
		}
		if len(line) > 0 {
			lineWidth += sepWidth
		}
		line = append(line, it)
		lineWidth += w
	}
	if len(line) > 0 {
		lines = append(lines, line)
	}
	return lines
}

// Frame describes what the picker shows in its current state.
func (s *State) Frame() Frame {
	f := Frame{
		Width:      s.width,
		Height:     s.height,
		Title:      s.cfg.Title,
		Breadcrumb: Sanitize(s.cfg.FS.Display(s.dir)),
		SelectHint: s.cfg.Mode == ModeFolder || s.cfg.Mode == ModeAny,
	}
	if s.err != nil {
		// Filesystem errors embed the path (os.ReadDir returns *PathError), so
		// the banner renders a file name and is sanitized like one.
		f.Error = Sanitize(fmt.Sprintf("Error: %v", s.err))
		return f
	}

	listW, prevW, prevH := s.layout()
	visible := s.visibleRows()
	f.ListWidth = listW
	f.Multi = s.cfg.Mode == ModeMultiple
	f.Empty = len(s.entries) == 0

	end := min(s.offset+visible, len(s.entries))
	for i := s.offset; i < end; i++ {
		e := s.entries[i]
		_, selected := s.selected[e.Path]
		row := Row{
			Name:     Sanitize(e.Name),
			Dir:      e.IsDir,
			Hidden:   e.IsHidden,
			Cursor:   i == s.cursor,
			Selected: selected,
		}
		if e.IsDir {
			row.Name = Sanitize(e.Name + "/")
		} else {
			row.Size = FormatSize(e.Size)
		}
		if s.searching && !selected {
			row.Match = MatchRunes(e.Name, s.matchIdx[e.Path])
		}
		f.Rows = append(f.Rows, row)
	}

	if prevW > 0 && prevH > 0 {
		text, raw := s.preview.text, s.preview.raw
		if s.preview.loading {
			text, raw = Sanitize(previewPlaceholder), ""
		}
		f.Preview = &Preview{
			Width:      prevW,
			Height:     prevH,
			Text:       text,
			Raw:        raw,
			ClipWidth:  s.preview.clipW,
			ClipHeight: s.preview.clipH,
		}
	}

	if len(s.entries) > visible {
		f.Status = append(f.Status, fmt.Sprintf("%d/%d", s.cursor+1, len(s.entries)))
	}
	if s.cfg.Mode == ModeMultiple && len(s.selected) > 0 {
		f.Status = append(f.Status, fmt.Sprintf("%d selected", len(s.selected)))
	}

	if s.searching {
		f.Searching = true
		f.Search = Sanitize(s.searchTerm)
	}
	switch s.input {
	case InputNewFile, InputNewFolder:
		f.Input = s.input
		f.InputText = Sanitize(s.inputText)
	case InputDelete:
		if s.cursor >= 0 && s.cursor < len(s.entries) {
			name := s.entries[s.cursor].Name
			if s.entries[s.cursor].IsDir {
				name += "/"
			}
			f.Input = InputDelete
			f.InputText = Sanitize(name)
		}
	}
	f.Message = Sanitize(s.statusMsg)
	f.Help = s.helpLines()
	return f
}

// helpLines builds the help bar, wrapped to the terminal width. visibleRows
// uses its length to size the file list so the view never overflows the
// terminal when the help bar wraps.
func (s *State) helpLines() [][]HelpItem {
	h := s.cfg.Help
	var items []HelpItem

	switch s.cfg.Mode {
	case ModeFile:
		items = append(items,
			HelpItem{Key: h.Select.Key, Desc: "open/select"},
		)
	case ModeFolder:
		items = append(items,
			HelpItem{Key: h.Select.Key, Desc: "select dir"},
			HelpItem{Key: h.Navigate.Key, Desc: "open dir"},
			HelpItem{Key: h.SelectDir.Key, Desc: "select here"},
		)
	case ModeAny:
		items = append(items,
			HelpItem{Key: h.Select.Key, Desc: "open/select"},
			HelpItem{Key: h.Toggle.Key, Desc: "select item"},
			HelpItem{Key: h.SelectDir.Key, Desc: "select here"},
		)
	case ModeMultiple:
		items = append(items,
			HelpItem{Key: h.Toggle.Key, Desc: "toggle"},
			HelpItem{Key: h.ToggleAll.Key, Desc: "toggle all"},
			HelpItem{Key: h.Navigate.Key, Desc: "open dir"},
			HelpItem{Key: h.Select.Key, Desc: "confirm"},
		)
	}

	items = append(items, h.Back, h.Search)
	if !s.cfg.ShowHidden {
		items = append(items, h.Hidden)
	}

	if s.cfg.Interactive {
		if s.cfg.Mode != ModeFolder {
			items = append(items, h.NewFile, h.NewFolder)
		} else {
			items = append(items, HelpItem{Key: h.NewFile.Key + "/" + h.NewFolder.Key, Desc: h.NewFolder.Desc})
		}
		items = append(items, h.Delete)
	}

	items = append(items, HelpItem{Key: h.Cancel.Key, Desc: "quit"})

	return WrapHelp(items, s.width, s.cfg.HelpWidth, s.cfg.HelpSepWidth)
}
