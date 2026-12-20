package finder

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Mode defines the picker operation mode.
type Mode int

const (
	// ModeFile allows selecting a single file.
	ModeFile Mode = iota
	// ModeFolder allows selecting a single folder.
	ModeFolder
	// ModeAny allows selecting a single file or folder.
	ModeAny
	// ModeMultiple allows selecting multiple files and/or folders.
	ModeMultiple
)

// String returns the human-readable name of the mode.
func (m Mode) String() string {
	switch m {
	case ModeFile:
		return "file"
	case ModeFolder:
		return "folder"
	case ModeAny:
		return "any"
	case ModeMultiple:
		return "multiple"
	default:
		return "unknown"
	}
}

// Options holds the configuration for a picker session.
type Options struct {
	// StartDir is the initial directory shown in the picker. How it is read
	// depends on FS.
	StartDir string
	// Filters is a list of glob patterns to filter visible files (e.g. "*.go", "*.txt").
	// Matching is case-sensitive (see filepath.Match). Empty means show all files.
	Filters []string
	// Extensions limits visible files to the given extensions, matched
	// case-insensitively (e.g. ".pdf", ".docx"). Values are normalized to a
	// lowercase leading-dot form. Empty means no extension restriction. When
	// both Filters and Extensions are set, a file is shown if it matches
	// either one.
	Extensions []string
	// ShowHidden controls whether dotfiles/dotfolders are displayed.
	ShowHidden bool
	// Mode determines the picker behavior (file, folder, or multi-select).
	Mode Mode
	// Title is the header text displayed at the top of the picker.
	Title string
	// Height constrains the maximum number of rows in the file list.
	// Zero means auto-detect from terminal size.
	Height int
	// Interactive enables file management actions (create, delete).
	Interactive bool
	// ExpandSymlinks resolves symlinks to their real paths. When enabled,
	// navigating back from a symlinked directory goes to the real parent
	// rather than the symlink's parent.
	ExpandSymlinks bool
	// FuzzySearch enables scored fuzzy matching for the search filter,
	// ranking results best-match-first. When false, search uses a plain
	// case-insensitive substring match that preserves the original order.
	FuzzySearch bool
	// Embedded marks the picker as a sub-model of a larger Bubble Tea program.
	// When set, the picker never emits tea.Quit; instead it signals completion
	// via DoneMsg and its State() method, leaving control of the program to the
	// parent. The Pick* one-liner API leaves this false. See New.
	Embedded bool
	// Preview enables a right-hand pane that previews the highlighted entry
	// (file head, directory listing, or metadata). Off by default.
	Preview bool
	// PreviewFunc customizes how the highlighted entry is previewed. When nil,
	// a built-in preview is used. It receives the entry and the pane's
	// width/height (in cells) and returns the preview text; the result is
	// clipped to fit the pane but otherwise written to the terminal
	// unmodified, so sanitize untrusted names and contents with SanitizeText.
	PreviewFunc PreviewFunc
	// FS is the filesystem backend the picker reads from. Nil means the
	// host operating system. WithFS sets it to a read-only adapter around an
	// io/fs.FS (e.g. an embed.FS or fstest.MapFS). Any other FileSystem can be
	// assigned directly; interactive create/delete works only if it also
	// implements WritableFileSystem.
	//
	// Under WithFS, StartDir is a relative, slash-separated path in the
	// io/fs.FS, and an absolute one starts at the root. Any other FileSystem
	// receives StartDir unchanged, in its own path syntax, and starts at its
	// Root when StartDir is empty or still holds the working directory set by
	// DefaultOptions. ExpandSymlinks applies only to the host operating system.
	FS FileSystem
	// KeyMap overrides the default keybindings. Nil means use defaults.
	KeyMap *KeyMap
	// Styles overrides the default visual styles. Nil means use defaults.
	Styles *Styles

	// defaultStartDir is the OS working directory DefaultOptions put in
	// StartDir. A custom FileSystem starts at its Root while StartDir still
	// holds it.
	defaultStartDir string
}

// Option is a functional option for configuring the picker.
type Option func(*Options)

// PreviewFunc renders a preview of the highlighted entry. It is given the
// entry and the preview pane's width and height in terminal cells, and returns
// the preview text (which may span multiple lines). The returned text is
// clipped to the pane's dimensions.
//
// It runs in a tea.Cmd rather than in Update, so slow I/O does not block the
// picker, and calls for successive entries may overlap: it must be safe for
// concurrent use. When the terminal shrinks, the last result is re-clipped to
// the smaller pane; when the pane grows beyond the size it was given, it is
// called again with the new size.
//
// Unlike the built-in preview, the returned text is written to the terminal
// unmodified so it can carry its own styling. File names and file contents are
// untrusted and may contain escape sequences: pass them through SanitizeText
// (keeping '\n' and '\t' for multi-line contents) before including them.
type PreviewFunc func(e FileEntry, width, height int) string

// DefaultOptions returns a new Options struct with sensible defaults.
func DefaultOptions() Options {
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}
	dir, _ = filepath.Abs(dir)

	return Options{
		StartDir:        dir,
		Filters:         nil,
		ShowHidden:      false,
		Mode:            ModeFile,
		Title:           "Select a file",
		Height:          0,
		FuzzySearch:     true,
		defaultStartDir: dir,
	}
}

// WithStartDir sets the initial directory for the picker. For the default OS
// backend the path is resolved to an absolute path when the picker starts.
// Under WithFS it is a relative, slash-separated path within that filesystem.
// Any other FileSystem in Options.FS receives it unchanged.
func WithStartDir(dir string) Option {
	return func(o *Options) {
		o.StartDir = dir
		o.defaultStartDir = ""
	}
}

// WithFilter adds glob patterns to limit which files are shown.
// Directories are always shown regardless of filters.
func WithFilter(patterns ...string) Option {
	return func(o *Options) {
		o.Filters = append(o.Filters, patterns...)
	}
}

// WithExtensions limits visible files to the given extensions, matched
// case-insensitively. Extensions may be given with or without a leading dot
// ("pdf" or ".pdf"), and an optional leading glob star is tolerated ("*.pdf"),
// so a file named "Report.PDF" is shown by WithExtensions("pdf"). Directories
// are always shown regardless of extensions. Blank entries are ignored.
//
// WithExtensions composes with WithFilter: when both are set, a file is shown
// if it matches either the glob patterns or the extensions.
func WithExtensions(exts ...string) Option {
	return func(o *Options) {
		for _, ext := range exts {
			ext = strings.TrimSpace(ext)
			ext = strings.TrimPrefix(ext, "*")
			ext = strings.TrimPrefix(ext, ".")
			if ext == "" {
				continue
			}
			o.Extensions = append(o.Extensions, "."+strings.ToLower(ext))
		}
	}
}

// WithHidden controls whether hidden files and directories are shown.
func WithHidden(show bool) Option {
	return func(o *Options) {
		o.ShowHidden = show
	}
}

// WithTitle sets the header text displayed at the top of the picker.
func WithTitle(title string) Option {
	return func(o *Options) {
		o.Title = title
	}
}

// WithHeight sets the maximum visible rows for the file list.
// A value of 0 means auto-detect from terminal size.
func WithHeight(h int) Option {
	return func(o *Options) {
		o.Height = h
	}
}

// WithMode sets the picker mode (file, folder, or multi-select).
func WithMode(m Mode) Option {
	return func(o *Options) {
		o.Mode = m
	}
}

// WithInteractive enables file management actions (create files/folders, delete).
func WithInteractive(enabled bool) Option {
	return func(o *Options) {
		o.Interactive = enabled
	}
}

// WithExpandSymlinks resolves symlinks to their real paths. When enabled,
// the picker operates on resolved paths so navigating back from a symlinked
// directory goes to the real parent rather than the symlink's parent.
func WithExpandSymlinks(enabled bool) Option {
	return func(o *Options) {
		o.ExpandSymlinks = enabled
	}
}

// WithEmbedded marks the picker for embedding in a larger Bubble Tea program,
// so it signals completion via DoneMsg / State() instead of quitting. New sets
// this automatically; use it directly only with NewModel.
func WithEmbedded(enabled bool) Option {
	return func(o *Options) {
		o.Embedded = enabled
	}
}

// WithPreview enables (or disables) the preview pane shown beside the file
// list. The pane is hidden automatically when the terminal is too narrow.
func WithPreview(enabled bool) Option {
	return func(o *Options) {
		o.Preview = enabled
	}
}

// WithPreviewFunc sets a custom preview renderer and enables the preview pane.
// Pass nil to fall back to the built-in preview while keeping the pane enabled.
// The renderer's output is written to the terminal unmodified; see PreviewFunc
// for sanitizing untrusted names and contents with SanitizeText.
func WithPreviewFunc(fn PreviewFunc) Option {
	return func(o *Options) {
		o.PreviewFunc = fn
		o.Preview = true
	}
}

// WithFS sets a custom filesystem backend to browse instead of the host OS.
// The picker navigates the given io/fs.FS in slash-separated path space,
// starting at its root ("."). Because io/fs is read-only, interactive
// create/delete is unavailable on a custom filesystem.
//
// To start in a subdirectory, combine with WithStartDir using a relative,
// slash-separated path (e.g. WithStartDir("docs/api")).
func WithFS(fsys fs.FS) Option {
	return func(o *Options) {
		o.FS = fsAdapter{fsys: fsys, label: "/"}
	}
}

// WithFuzzySearch toggles scored fuzzy matching for the search filter.
// When enabled (the default), results are ranked best-match-first. When
// disabled, search falls back to a case-insensitive substring match that
// preserves the original directory ordering.
func WithFuzzySearch(enabled bool) Option {
	return func(o *Options) {
		o.FuzzySearch = enabled
	}
}

// WithKeyMap overrides the default keybindings. All fields of the KeyMap
// struct are public, so callers can customize any or all bindings.
func WithKeyMap(km KeyMap) Option {
	return func(o *Options) {
		o.KeyMap = &km
	}
}

// WithStyles overrides the default visual styles.
func WithStyles(s Styles) Option {
	return func(o *Options) {
		o.Styles = &s
	}
}
