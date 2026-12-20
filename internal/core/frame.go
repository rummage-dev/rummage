package core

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
