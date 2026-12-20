// Package finder provides a cross-platform, terminal-based file and folder
// picker that works consistently across Windows, macOS, Linux, BSD, WSL, and
// Git Bash without any OS-specific dependencies.
//
// The picker is built on the Bubble Tea TUI framework and uses no cgo, so it
// cross-compiles cleanly and runs in any environment where a terminal is
// available — including SSH sessions and Git Bash, where native OS file
// dialogs are not usable.
//
// # Quick Start
//
// The four Pick functions are the most common entry points:
//
//	path, err := finder.PickFile(finder.WithStartDir("~/projects"))
//	dir, err := finder.PickFolder()
//	item, err := finder.PickAny()
//	paths, err := finder.PickMultiple(finder.WithFilter("*.go"))
//
// Each returns [ErrCancelled] if the user exits the picker without making a
// selection. Configuration is applied via functional [Option] values.
//
// # Modes
//
// The [Mode] constants control selection behavior:
//
//   - [ModeFile]     — select a single file
//   - [ModeFolder]   — select a single folder
//   - [ModeAny]      — select either a file or folder
//   - [ModeMultiple] — select multiple files and/or folders across directories
//
// # Customization
//
// Every keybinding and visual style is overridable through [WithKeyMap] and
// [WithStyles]. See [DefaultKeyMap] and [DefaultStyles] for the defaults.
//
// # Interactive Mode
//
// Passing [WithInteractive] enables in-picker file management: press n to
// create a file, N to create a folder, and d to delete an entry. Typing a
// new file name ending in "/" creates a directory instead.
//
// # Preview
//
// [WithPreview] shows a pane beside the list that previews the highlighted
// entry: a file's head, a directory's listing, or metadata. [WithPreviewFunc]
// replaces the built-in preview with your own renderer. Its output is written
// to the terminal unmodified, so pass untrusted names and contents through
// [SanitizeText].
//
// # Embedding
//
// The Pick functions run their own Bubble Tea program. To use the picker inside
// yours (Bubble Tea v2, charm.land/bubbletea/v2), build a [Model] with [New].
// Like the components in Bubbles, it is a sub-model rather than a tea.Model:
// call its Init, forward messages to its Update and keep the Model it returns,
// place its View string in your own tea.View, and watch for a [DoneMsg] (or
// check [Model.State]) to read the result with [Model.SelectedPaths].
//
// # Filesystems
//
// By default the picker browses the host OS and returns absolute paths.
// [WithFS] browses any [io/fs.FS] instead, such as an embed.FS or
// fstest.MapFS; paths are then slash-separated and relative to its root, and
// interactive create/delete is unavailable. A custom [FileSystem] set in
// [Options].FS can support writes by implementing [WritableFileSystem].
//
// # Utilities
//
// The package also exposes path utilities that are useful outside the picker
// itself, including [ToWindowsPath], [ToWSLPath], [IsWSL], [ResolvePath],
// [NormalizePath], [ParentDir], and [FormatSize].
package finder
