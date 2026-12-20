# Architecture

## Overview

rummage is a cross-platform, terminal-based file and folder picker built on the [Bubble Tea](https://github.com/charmbracelet/bubbletea) TUI framework. It provides a simple blocking API that spawns an interactive terminal UI and returns the user's selection, and the same model can be embedded as a sub-model in a larger Bubble Tea program.

## Design Decisions

### Why TUI instead of native dialogs?

Native file dialogs (Windows `IFileDialog`, macOS `NSOpenPanel`, Linux `zenity`/`kdialog`) require either cgo bindings or shelling out to OS-specific tools. This creates several problems:

1. **Cross-compilation breaks** with cgo
2. **WSL is unreliable** when calling PowerShell for dialogs
3. **Git Bash / SSH sessions** have no display server
4. **Dependency on external tools** (zenity may not be installed)

A TUI picker works identically everywhere a terminal exists.

### Elm Architecture (Bubble Tea)

The picker follows the Elm architecture via Bubble Tea:

1. **Model** (`model.go`) - Holds all state: current directory, file list, cursor position, selections, search term, input mode, cached preview, lifecycle state
2. **Update** (`model.go`) - Receives a `tea.Msg` (key press, paste, window size, directory-read or preview result), processes it, returns new state and optional command
3. **View** (`view.go`) - Pure function that takes model state and renders it to a string for display

`Model` has the sub-model shape of the components in Bubbles v2: `Update` returns a `Model` and `View` returns a string, so it is not itself a Bubble Tea v2 `tea.Model` (whose `View` returns a `tea.View`). The `Pick*` functions run it through `program`, a private wrapper in `finder.go` that implements `tea.Model` and requests the alternate screen in its `tea.View`; an embedding parent calls `Update` and `View` from its own model.

The cycle is: user input produces a `tea.Msg`, `Update` returns new state, `View` renders the new state.

### File Layout

```
doc.go            Package documentation (godoc overview)
finder.go         Public API (PickFile, PickFolder, PickAny, PickMultiple, New), program wrapper
options.go        Configuration types and functional options
model.go          Bubble Tea model, Init, Update logic, lifecycle state
view.go           Rendering / View function, sanitizeControl and SanitizeText
preview.go        Preview pane layout, built-in preview, clipping
keys.go           Keybinding definitions (fully overridable)
styles.go         Lipgloss style definitions (fully overridable)
filesystem.go     OS file operations, path utilities, filters
filesystem_fs.go  FileSystem interface, OS and io/fs backends, entry building

*_test.go         Tests (one per concern area; package finder_test,
                  *_internal_test.go in package finder)

examples/
  basic/          Full-featured demo with all flags
  folder/         Simple folder picker
  multi/          Multi-select with filters
  extensions/     Case-insensitive extension filtering
  interactive/    Create/delete file management
  custom/         Custom keybindings and styles
  preview/        Preview pane, built-in or custom PreviewFunc
  embedded/       Picker as a sub-model of a parent program

docs/
  API.md          Full API reference
  ARCHITECTURE.md This file
  POSITIONING.md  Ecosystem comparison and roadmap
  demo/           VHS tapes and recordings used in the README
```

### Separation of Concerns

| Layer | Responsibility |
|---|---|
| `finder.go` | Public API surface. Constructs model, runs Bubble Tea program, extracts results; `New` for embedding |
| `options.go` | Configuration. Data and option functions, with only light normalization (e.g. extensions) |
| `model.go` | All state transitions. Keyboard handling, cursor movement, directory navigation, search filtering, interactive input, completion |
| `view.go` | Pure rendering. Takes model state, returns string. Handles truncation, layout and sanitizing untrusted text |
| `preview.go` | Preview pane: split layout, built-in preview text, clipping to the pane |
| `keys.go` | Keybinding declarations only |
| `styles.go` | Visual styling declarations only (includes hidden file styles) |
| `filesystem_fs.go` | The `FileSystem` abstraction the model reads through: the OS backend, the read-only `io/fs` adapter, and building sorted, filtered entries |
| `filesystem.go` | OS helpers. Path conversion, WSL detection, glob and extension filters, file/dir creation and deletion |

### Key State Management

| State | Purpose |
|---|---|
| `fsys` / `dir` | Active filesystem backend and the directory being browsed (in that backend's path space) |
| `entries` / `allEntries` | Current (possibly filtered) file list / unfiltered backup during search |
| `cursor` / `offset` | Current selection position and scroll viewport |
| `selected` | Map of toggled paths (multi-select, persists across directories) |
| `searching` / `searchTerm` | Live search mode and current filter text |
| `matchIdx` | Fuzzy-matched byte offsets per entry path, used to highlight matches while searching |
| `inputMode` / `inputText` | Interactive create/delete prompt state |
| `returnTo` | Remembers child dir name when navigating back (cursor memory) |
| `statusMsg` | One-line message such as "Deleted: x" or a create/delete error; cleared by the next browsing key or successful directory read |
| `hiddenForced` | Tracks whether ShowHidden was set at construction (disables toggle) |
| `previewPath` / `previewSeq` / `previewText` / `previewW` / `previewH` / `previewLoading` / `previewLines` | Preview cache: the entry it belongs to, the number of its latest load, its unclipped text, the pane size it was built for, whether it is still loading, and the lines clipped to the pane |
| `state` / `standalone` | Lifecycle state (browsing, selected, cancelled) and whether finishing quits the program or emits `DoneMsg` |
| `err` | Last directory-read error, shown as a banner in place of the list |
| `width` / `height` | Terminal size, from `tea.WindowSizeMsg`; until the first one arrives, `term.GetSize` on stdin, else 80x24 |

### Async Directory and Preview Reading

Directory reads are performed as Bubble Tea commands (async). This prevents the UI from blocking on slow filesystems (network drives, large directories). The command reads the raw entries through the active `FileSystem`, turns them into sorted, filtered `FileEntry` values (`buildEntries`: hidden files, glob filters and extensions), and returns them in a `dirReadMsg`. `Update` swaps in the new list, restores the cursor via `returnTo`, and refreshes the preview.

The preview is loaded the same way, through a command that returns a `previewMsg` tagged with the path and load sequence number it was built for (see [Preview Pane](#preview-pane)).

### Mode Behavior Matrix

| Action | ModeFile | ModeFolder | ModeAny | ModeMultiple |
|---|---|---|---|---|
| `enter` on dir | Navigate into | Select dir | Navigate into | Navigate into |
| `enter` on file | Select file | - | Select file | Confirm selections |
| `right`/`l` on dir | Navigate into | Navigate into | Navigate into | Navigate into |
| `tab`/`space` | - | - | Select item | Toggle selection |
| `ctrl+a` | - | - | - | Toggle all |
| `s` | - | Select current dir | Select current dir | - |

### Pluggable Filesystem

The model never touches `os` directly. It reads and navigates through the `FileSystem` interface (`filesystem_fs.go`), which owns both directory access and path manipulation (`Parent`, `Base`, `Join`, `Display`, `Root`), so every stored path is in that backend's path space. The default `osFS` passes straight through to the OS helpers in `filesystem.go`. `WithFS` wraps any `io/fs.FS` in `fsAdapter`, which works in slash-separated, root-relative paths with `.` as the root.

Writes go through the optional `WritableFileSystem` extension. `osFS` implements it; `fsAdapter` does not, so on an `io/fs` backend the create/delete keys only show a read-only status message. For non-OS backends, `NewModel` disables symlink expansion. On `fsAdapter` it replaces an absolute start directory (such as the default working directory) with the root and cleans a relative one with `io/fs` rules. Any other backend gets `StartDir` unchanged, unless it is empty or still the working directory recorded by `DefaultOptions`, in which case it starts at `Root()`.

### Standalone and Embedded Mode

Every way out of the picker goes through `finish`, which records the lifecycle `state`. In standalone mode (the `Pick*` API, which owns its `tea.Program`) it returns `tea.Quit`, and `runPicker` reads `SelectedPaths` from the model inside the final `program`. In embedded mode (`New`, or `Options.Embedded`) it never quits; it returns a command yielding `DoneMsg`, and the parent program reacts in its own `Update` or polls `State`. Once the state leaves browsing, `Update` drops key presses and late `dirReadMsg`s (a paste has no effect outside search and the name prompt), so the result cannot change while a parent keeps forwarding messages; `tea.WindowSizeMsg` still applies.

### Preview Pane

When enabled, `layout` splits the width between the list and the pane, giving the pane about two fifths and dropping it entirely on terminals narrower than 80 columns or when either column would get too small. When the highlighted entry or the directory changes, `loadPreview` records the entry's path, shows a `Loading…` placeholder, and returns a command that builds the preview text off the event loop: the `PreviewFunc` if set, otherwise `buildPreview` (a metadata header, then a directory listing or the first 64 KiB of the file, with NUL bytes marking a binary file). Each load also takes the next `previewSeq`, and `Update` keeps a `previewMsg` only if both its path and its sequence number match the latest load, so results for entries the cursor has already left, and older results for the same entry, are dropped. The pane size each load was built for is recorded with it. On a resize, `resizePreview` re-clips the cached text without touching the filesystem when the pane shrinks or keeps its size, and reloads when the pane grows beyond the recorded size (so a directory listing's `… +N more` cutoff or a `PreviewFunc`'s output matches the larger pane) or when the cache does not belong to the highlighted entry (for example when the pane first appears). `renderSplit` pins both columns to the same height so the footer does not jump as previews change length.

### Sanitizing Untrusted Text

File names and file contents are attacker-controlled, and raw control sequences reaching the terminal can rewrite the window title, move the cursor or set the clipboard (OSC 52). Every untrusted string must pass through `sanitizeControl` (`view.go`) before it is written to the output. It replaces C0, DEL and C1 control characters and invalid UTF-8 bytes with `?`, one rune per replaced rune, so match highlighting offsets stay aligned.

It is applied to the breadcrumb, entry names, search and input text, the delete prompt, the status message, the built-in preview (keeping `\n` and `\t`) and the error banner. Errors need it too: filesystem errors embed the path, so the banner renders a file name. `validateName` additionally rejects control characters when creating entries.

Output from a custom `PreviewFunc` is deliberately not sanitized, since it is caller code that may emit its own styling; the exported `SanitizeText` lets callers apply the same treatment to names and contents they include. `security_test.go` covers each render path, and a new one needs a case there.

### Display Features

- **Path truncation**: Long directory paths in the header are truncated from the left with `…`
- **Name truncation**: Long file/directory names are truncated from the right with `…` based on available width
- **Hidden file styling**: Hidden entries (dotfiles) use dim italic styling when visible
- **Selection count**: Multi-select mode shows "N selected" in the status bar
- **Scroll indicator**: Shows position (e.g. "5/23") when entries exceed visible rows
- **Match highlighting**: Fuzzy-matched characters use the `Match` style while searching
- **Preview pane**: Optional right-hand pane beside the list
- **Dynamic help bar**: Wraps keybinding hints based on terminal width, hides irrelevant bindings

## Platform Notes

| Platform | Status | Notes |
|---|---|---|
| Linux | Full support | Primary development target |
| macOS | Full support | Terminal.app and iTerm2 tested |
| Windows | Full support | Windows Terminal recommended |
| WSL | Full support | Path conversion utilities included |
| Git Bash | Full support | ANSI escape support required (mintty OK) |
| BSD | Full support | Same as Linux path |
| cmd.exe | Partial | Older versions may lack ANSI support |
