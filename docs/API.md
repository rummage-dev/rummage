# API Reference

## Import

```go
import finder "github.com/rummage-dev/rummage"
```

## Public Functions

### `PickFile(opts ...Option) (string, error)`

Opens an interactive terminal-based file picker. Returns the path of the selected file, or `ErrCancelled` if the user quits without selecting. See [Returned paths](#returned-paths) for the form the path takes.

```go
path, err := finder.PickFile(
    finder.WithStartDir("/home/user/projects"),
    finder.WithFilter("*.go", "*.mod"),
)
```

### `PickFolder(opts ...Option) (string, error)`

Opens a folder picker. Only directories can be selected. Press `enter` on a highlighted directory to select it, or `s` to select the directory currently being browsed. Use `right`/`l` to navigate into directories.

```go
dir, err := finder.PickFolder()
```

### `PickAny(opts ...Option) (string, error)`

Opens a picker that allows selecting either a file or folder. Press `enter` to open directories or select files, `space`/`tab` to select the highlighted item directly, or `s` to select the current directory.

```go
path, err := finder.PickAny()
```

### `PickMultiple(opts ...Option) ([]string, error)`

Opens a multi-select picker. Use `space`/`tab` to toggle selection on individual items, `ctrl+a` to toggle all, `enter` on a directory to navigate into it (selections persist across directories), and `enter` on a file to confirm. If nothing is toggled, `enter` on a file selects just that file. The status bar shows the current selection count. Paths are returned in sorted order.

```go
paths, err := finder.PickMultiple(
    finder.WithFilter("*.log"),
    finder.WithHidden(true),
)
```

To restrict the picker to a set of document types (the common "only allow
`.pdf`, `.docx`, `.doc`" case), use `WithExtensions`, which matches
case-insensitively so `Report.PDF` is included:

```go
path, err := finder.PickFile(
    finder.WithExtensions("pdf", "docx", "doc"),
)
```

### Returned paths

On the default OS backend, paths are absolute: the start directory is resolved to an absolute path (with a leading `~` expanded), and with `WithExpandSymlinks(true)` symlinks are resolved too. Under `WithFS`, paths are slash-separated and relative to the root of that filesystem (for example `docs/readme.md`, or `.` for the root itself), ready to pass back to the same `fs.FS`.

If a directory cannot be read, the error is shown in the picker. The `Pick*` functions return that error instead of a selection if it is still present when the picker closes.

## Embedding in a Bubble Tea program

The `Pick*` functions own the terminal and run their own `tea.Program`. To use the picker as a sub-model inside your own Bubble Tea v2 program (`charm.land/bubbletea/v2`), build a `Model` instead.

A `Model` is not a `tea.Model` and cannot be passed to `tea.NewProgram`. It follows the shape of the components in Bubbles: `Update` returns a `Model`, and `View` returns a string that your model's `View` places in its `tea.View`, so your model also decides whether to use the alternate screen.

### `New(opts ...Option) Model`

Returns a picker model in embedded mode, starting from `DefaultOptions` with the given options applied. An embedded model never returns `tea.Quit`. When the user finishes, its `Update` returns a command that produces a `DoneMsg`. Call `Init` and run the returned command, forward messages (including `tea.WindowSizeMsg`, `tea.PasteMsg` and the picker's own directory-read and preview results) to `Update` and return the command it gives back, render with `View`, and watch for `DoneMsg`.

```go
type parent struct{ picker finder.Model }

func (m parent) Init() tea.Cmd { return m.picker.Init() }

func (m parent) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    if done, ok := msg.(finder.DoneMsg); ok {
        if done.State == finder.StateSelected {
            // use done.Paths
        }
        return m, nil
    }
    var cmd tea.Cmd
    m.picker, cmd = m.picker.Update(msg)
    return m, cmd
}

func (m parent) View() tea.View {
    v := tea.NewView(m.picker.View())
    v.AltScreen = true
    return v
}
```

See `examples/embedded` for a complete program.

### `NewModel(opts Options) Model`

Builds a model directly from an `Options` struct. It does not apply any defaults of its own, so start from `DefaultOptions()`. The model is standalone (it returns `tea.Quit` when done) unless `Options.Embedded` is set, which `New` and `WithEmbedded(true)` do. Either way it is driven from a parent model as shown above; a standalone model ends the parent's program when the user finishes.

### `Model`

`Model` is a Bubble Tea sub-model with these methods:

| Method | Description |
|---|---|
| `Init() tea.Cmd` | The command that reads the start directory |
| `Update(msg tea.Msg) (Model, tea.Cmd)` | Handles a message and returns the updated model and a command to run |
| `View() string` | Renders the picker |
| `State() State` | Lifecycle state: `StateBrowsing`, `StateSelected` or `StateCancelled` |
| `Done() bool` | Whether the user has finished, by selecting or cancelling |
| `SelectedPaths() []string` | The selected paths, or `nil` unless the state is `StateSelected`. Sorted in `ModeMultiple` |
| `SelectedPath() string` | The single selected path, or `""` unless the state is `StateSelected`. In `ModeMultiple` use `SelectedPaths` |
| `Err() error` | The most recent directory-read error, cleared by the next successful read |

### `DoneMsg` and `State`

```go
type DoneMsg struct {
    State State     // StateSelected or StateCancelled
    Paths []string  // same as SelectedPaths(); nil when cancelled
}

const (
    StateBrowsing State = iota  // still navigating
    StateSelected               // the user confirmed a selection
    StateCancelled              // the user dismissed the picker
)
```

`DoneMsg` is only sent by embedded models. The standalone `Pick*` API ends its own program instead.

Once a model is done, `Update` ignores key presses, pastes and directory reads that were still pending, so the result stays stable and `DoneMsg` is sent once even if the parent keeps forwarding messages. `tea.WindowSizeMsg` still applies.

## Options

All option functions follow the functional options pattern.

| Function | Description | Default |
|---|---|---|
| `WithStartDir(dir string)` | Set starting directory. Under `WithFS`, a relative slash-separated path within that filesystem; a custom `FileSystem` receives it unchanged | Current working directory (custom filesystem: its root) |
| `WithFilter(patterns ...string)` | Glob patterns to filter files, case-sensitive (dirs always shown) | Show all files |
| `WithExtensions(exts ...string)` | Limit files to these extensions, case-insensitive; accepts `"pdf"`, `".pdf"` or `"*.pdf"` (dirs always shown). A file matching either the filters or the extensions is shown | Show all files |
| `WithHidden(show bool)` | Show hidden files (force-on disables toggle key) | `false` |
| `WithTitle(title string)` | Header text | Mode-specific for `Pick*` functions |
| `WithHeight(h int)` | Max visible rows (0 = auto) | `0` |
| `WithMode(m Mode)` | Picker mode | Set by `Pick*` function; `ModeFile` for `New` |
| `WithInteractive(enabled bool)` | Enable create/delete actions | `false` |
| `WithExpandSymlinks(enabled bool)` | Resolve symlinks to real paths (ignored under `WithFS`) | `false` |
| `WithFuzzySearch(enabled bool)` | Ranked fuzzy search with match highlighting; `false` uses a case-insensitive substring match in directory order | `true` |
| `WithPreview(enabled bool)` | Show the preview pane beside the file list | `false` |
| `WithPreviewFunc(fn PreviewFunc)` | Custom preview renderer; also enables the pane. `nil` keeps the built-in preview | Built-in preview |
| `WithFS(fsys fs.FS)` | Browse an `io/fs.FS` (e.g. `embed.FS`, `fstest.MapFS`) instead of the host OS. Read-only | Host OS |
| `WithEmbedded(enabled bool)` | Signal completion with `DoneMsg` instead of quitting. `New` sets it; only needed with `NewModel` | `false` |
| `WithKeyMap(km KeyMap)` | Override default keybindings | Default key map |
| `WithStyles(s Styles)` | Override default visual styles | Default styles |

### `Options` and `DefaultOptions`

`Options` holds the same settings as plain fields (`StartDir`, `Filters`, `Extensions`, `ShowHidden`, `Mode`, `Title`, `Height`, `Interactive`, `ExpandSymlinks`, `FuzzySearch`, `Embedded`, `Preview`, `PreviewFunc`, `FS`, `KeyMap`, `Styles`). Each `Option` is a `func(*Options)`, so options can also be applied to a struct you build yourself before passing it to `NewModel`.

`DefaultOptions()` returns the current working directory as `StartDir`, `ModeFile`, the title `"Select a file"` and `FuzzySearch: true`; everything else is zero.

`Options.FS` takes a `FileSystem` rather than an `fs.FS`. `WithFS` wraps an `fs.FS` in a read-only adapter; to plug in your own backend, including a writable one, set the field directly and use `NewModel`.

## Types

### `Mode`

```go
const (
    ModeFile     Mode = iota  // Single file selection
    ModeFolder                // Single folder selection
    ModeAny                   // Select either a file or folder
    ModeMultiple              // Multi-select (files and/or folders across directories)
)
```

`Mode` has a `String()` method returning `"file"`, `"folder"`, `"any"` or `"multiple"`.

### `FileEntry`

```go
type FileEntry struct {
    Name     string
    Path     string
    IsDir    bool
    IsHidden bool
    Size     int64
    Mode     os.FileMode
}
```

### `KeyMap`

All keybindings are fully overridable. Each field is a `key.Binding` from `charm.land/bubbles/v2/key`. Keys are matched by their Bubble Tea v2 names, so the space bar is `"space"`, not `" "`.

```go
type KeyMap struct {
    Up, Down, PageUp, PageDown  key.Binding
    Home, End                   key.Binding
    Navigate, Back              key.Binding
    Select, SelectDir           key.Binding
    Toggle, ToggleAll           key.Binding
    Hidden, Cancel, Search      key.Binding
    NewFile, NewFolder, Delete  key.Binding
}
```

Example - rebind cancel to `x`:

```go
km := finder.DefaultKeyMap()
km.Cancel = key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "exit"))
path, err := finder.PickFile(finder.WithKeyMap(km))
```

### `Styles`

All visual styles are overridable via `lipgloss.Style` values from `charm.land/lipgloss/v2`. Start from `DefaultStyles()` and change the fields you need.

| Field | Used for |
|---|---|
| `Title` | Header text |
| `Path` | Current directory breadcrumb |
| `Cursor` | Cursor marker, error banner, delete prompt and status messages |
| `Selected` | Checked entries and their `[x]` marker in multi-select |
| `Directory`, `HiddenDir` | Directory names, normal and hidden |
| `File`, `HiddenFile` | File names, normal and hidden |
| `FileSize` | Size column |
| `StatusBar` | Position counter and selection count |
| `SearchPrompt`, `SearchText` | Search and new file/folder prompts, and the typed text |
| `Help` | Hints such as "press 's' to select this directory" and "(empty directory)" |
| `HelpKey`, `HelpDesc`, `HelpSep` | Help bar keys, descriptions and separators |
| `Preview` | Preview pane text |
| `PreviewBorder` | Preview pane border and padding |
| `Match` | Fuzzy-matched characters while searching |

### `PreviewFunc`

```go
type PreviewFunc func(e FileEntry, width, height int) string
```

Renders the preview pane for the highlighted entry, given the pane's size in terminal cells. The result is clipped to the pane but otherwise written to the terminal unmodified (see [Sanitizing untrusted text](#sanitizing-untrusted-text)). It runs in a `tea.Cmd`, off the event loop, so calls for successive entries may overlap and it must be safe for concurrent use. When the terminal shrinks, the last result is re-clipped; when the pane grows beyond the size the function was given, it is called again with the new size.

### `FileSystem` and `WritableFileSystem`

`FileSystem` is the backend the picker reads from and navigates: `Open`, `ReadDir`, and the path operations `Parent`, `Base`, `Join`, `Display` and `Root`. Every path the picker stores or returns comes from this interface, so it never assumes OS path semantics. `Parent` returning its argument unchanged marks the top level. `Parent(Join(dir, name))` must return the same `dir` string, even after the entry is deleted: the picker uses it to drop the contents of a deleted directory from a multi-selection.

`WritableFileSystem` adds `CreateFile`, `CreateDir` and `Remove`. Interactive create/delete only works on a backend that implements it; on any other, the `n`, `N` and `d` keys show "Filesystem is read-only". The default OS backend is writable; the adapter installed by `WithFS` is not.

With any backend other than the host OS, symlink expansion is disabled. The adapter installed by `WithFS` keeps `io/fs` rules for `StartDir`: an absolute path is replaced by `Root()`, and a relative one is cleaned as a slash-separated path. Any other `FileSystem` receives `StartDir` unchanged, so a backend with its own path syntax (absolute paths, backslashes) can start anywhere. It starts at `Root()` when `StartDir` is empty or still holds the working directory that `DefaultOptions` put there. A non-empty `StartDir` set with `WithStartDir` is always used as given, even if it equals the working directory.

### Errors

- `ErrCancelled` - returned when the user exits the picker without making a selection.

## Utility Functions

### Path Conversion (WSL)

```go
// Convert WSL path to Windows path
winPath := finder.ToWindowsPath("/mnt/c/Users/test")  // "C:\Users\test"

// Convert Windows path to WSL path
wslPath := finder.ToWSLPath(`C:\Users\test`)  // "/mnt/c/Users/test"

// Detect if running in WSL
if finder.IsWSL() {
    // handle WSL-specific logic
}
```

### Filesystem

These operate on the host OS only, independent of `WithFS`.

```go
// Read directory contents with filtering
entries, err := finder.ReadDir("/path/to/dir", showHidden, []string{"*.go"})

// Get parent directory
parent := finder.ParentDir("/home/user/projects")  // "/home/user"

// Normalize and resolve a path
abs := finder.NormalizePath("~/projects/../code")

// Resolve symlinks
real := finder.ResolvePath("/path/to/symlink")

// Human-readable file size
size := finder.FormatSize(1536)  // "1.5 KB"

// Create file or directory
err := finder.CreateFile("/path/to/dir", "newfile.txt")
err := finder.CreateDir("/path/to/dir", "newdir")

// Delete file or directory (recursive)
err := finder.DeletePath("/path/to/target")
```

### Sanitizing untrusted text

The picker sanitizes everything it renders except the output of a custom `PreviewFunc`, which is written to the terminal unmodified. Sanitize file names and contents there, and anywhere else you print them.

```go
// Replace control characters and invalid UTF-8 with '?' before writing a
// file name or file contents to the terminal yourself
safe := finder.SanitizeText(name)
text := finder.SanitizeText(contents, '\n', '\t')  // keep line structure
```

## Behavior Notes

### Hidden files with `-hidden`

When `ShowHidden` is set to `true` at construction (e.g. via `WithHidden(true)`), the toggle hidden keybind (`.`) is disabled and removed from the help bar. Hidden files are always shown with a distinct dim italic style to differentiate them from normal entries.

### Search filtering

Pressing `/` enters search mode. As you type or paste, entries that don't match are hidden in real time. By default matches are fuzzy, ranked best-match-first, with the matched characters highlighted; with `WithFuzzySearch(false)` they are plain substring matches in directory order. Matching is case-insensitive either way. Press `enter` to accept the filtered view, or `esc` to cancel and restore the full list.

### Preview pane

With `WithPreview(true)` or `WithPreviewFunc`, a pane to the right of the list previews the highlighted entry. The built-in preview shows the entry's name, mode and size, then either the directory's listing or the head of the file (`(binary file)` for files containing NUL bytes). The pane is hidden when the terminal is narrower than 80 columns or too narrow to fit both columns.

### Trailing slash creates directory

When using interactive mode (`n` to create a new file), typing a name ending with `/` (e.g. `config/`) creates a directory instead of a file. In `ModeFolder`, both `n` and `N` create a folder.

### Multi-select across directories

In multi-select mode, selections are preserved when navigating between directories. The status bar shows the total selection count. Press `enter` on a directory to navigate into it, `enter` on a file to confirm all selections.

### Long path/name truncation

Paths in the header are truncated from the left with `…` when they exceed terminal width. File and directory names in the list are truncated from the right with `…` to prevent line overflow.
