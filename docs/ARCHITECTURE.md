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

The picker follows the Elm architecture via Bubble Tea, split into two layers:

1. **Core** (`internal/core`) - The picker without its terminal UI. `core.State` holds all state: current directory, file list, cursor position, selections, search term, input mode, cached preview, lifecycle state. `State.Apply` takes a `core.Event` (a key press already matched against the bindings, a paste, a resize, a directory-read or preview result) and returns `core.Effects`, the I/O it needs next. `State.Frame` describes what to show as a `core.Frame` of plain data. The core never produces escape sequences and imports no Charm or terminal package.
2. **Adapter** (the root package `finder`) - The Bubble Tea v2 side. `Update` turns a `tea.Msg` into a core event using the `KeyMap`, applies it, and turns the effects into `tea.Cmd`s. `View` renders the frame with the `Styles`, truncating by display width with Lip Gloss and `x/ansi`.

`Model` has the sub-model shape of the components in Bubbles v2: `Update` returns a `Model` and `View` returns a string, so it is not itself a Bubble Tea v2 `tea.Model` (whose `View` returns a `tea.View`). The `Pick*` functions run it through `program`, a private wrapper in `finder.go` that implements `tea.Model` and requests the alternate screen in its `tea.View`; an embedding parent calls `Update` and `View` from its own model.

The cycle is: user input produces a `tea.Msg`, the adapter applies it to the core as an event, the core returns effects that the adapter runs as commands, and `View` renders the core's frame.

### File Layout

```
doc.go            Package documentation (godoc overview)
finder.go         Public API (PickFile, PickFolder, PickAny, PickMultiple, New), program wrapper
options.go        Configuration types and functional options
model.go          Bubble Tea adapter: Model, NewModel, Update (messages to core events, effects to commands)
view.go           Rendering a core.Frame with Styles, truncation, SanitizeText
preview.go        Preview command, clipping preview text to the pane
keys.go           Keybinding definitions (fully overridable)
styles.go         Lipgloss style definitions (fully overridable)
filesystem.go     OS file operations, path utilities
filesystem_fs.go  FileSystem interface, OS and io/fs backends

internal/core/
  state.go        State machine: Config, State, Apply, navigation, selection, search, create/delete
  event.go        Events (Key, Paste, Resize, DirRead, PreviewLoaded, WriteDone) and Effects
  frame.go        Frame, Row, Preview, help bar; State.Frame
  preview.go      Pane layout, preview cache, built-in preview
  entries.go      Entry, FileSystem mirror, building and loading sorted, filtered entries, FormatSize
  filter.go       Fuzzy and substring search
  sanitize.go     SafeText, RawANSI, Sanitize

*_test.go         Tests (one per concern area; package finder_test,
                  *_internal_test.go in package finder, core tests in internal/core)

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
| `model.go` | The adapter. Resolves the start directory and builds a `core.Config`, maps key presses to `core.Key` (every matching binding), pastes and resizes to events, runs effects as commands, performs writes at once, and emits `tea.Quit` or `DoneMsg` |
| `view.go` | Pure rendering of a `core.Frame`: styling, display-width truncation, layout, help bar |
| `preview.go` | The preview command (built-in or `PreviewFunc`) and clipping preview text to the pane |
| `keys.go` | Keybinding declarations only |
| `styles.go` | Visual styling declarations only (includes hidden file styles) |
| `filesystem_fs.go` | The `FileSystem` abstraction the picker reads through: the OS backend and the read-only `io/fs` adapter |
| `filesystem.go` | OS helpers. Path conversion, WSL detection, file/dir creation and deletion |
| `internal/core` | All state transitions and what to show. Cursor movement, directory navigation, search filtering, interactive input, completion, pane layout, entry building and filters, the built-in preview, sanitizing. No Charm or terminal imports, enforced by a depguard rule in `.golangci.yml` |

### Key State Management

The state lives in `core.State`:

| State | Purpose |
|---|---|
| `cfg` | The fixed `core.Config`: backend, mode, filters, options, help text and how to measure it, symlink resolver |
| `dir` | The directory being browsed (in the backend's path space) |
| `listedDir` | Directory the entries belong to; differs from `dir` while a newly opened directory loads, when deleting is refused |
| `entries` / `allEntries` | Current (possibly filtered) file list / unfiltered backup during search |
| `cursor` / `offset` | Current selection position and scroll viewport |
| `selected` | Map of toggled paths (multi-select, persists across directories) |
| `showHidden` | Whether hidden entries are listed; toggled unless `cfg.ShowHidden` forces it |
| `searching` / `searchTerm` | Live search mode and current filter text |
| `matchIdx` | Fuzzy-matched byte offsets per entry path, used to highlight matches while searching |
| `input` / `inputText` | Interactive create/delete prompt state |
| `returnTo` | Remembers child dir name when navigating back (cursor memory) |
| `readSeq` | Number of the latest directory read; results of other reads are dropped |
| `statusMsg` | One-line message such as "Deleted: x" or a create/delete error; cleared by the next browsing key |
| `pending` | A create or delete waiting for its `WriteDone` |
| `preview` | Preview cache: the entry it belongs to, the number of its latest load, its text (or raw custom output), the number of entries in a listed directory, the pane size it was built for, and whether it is still loading |
| `status` | Lifecycle state (browsing, selected, cancelled) |
| `err` | Last directory-read error, shown as a banner in place of the list |
| `width` / `height` | Terminal size, from `tea.WindowSizeMsg`; until the first one arrives, `term.GetSize` on stdin (read by the adapter), else 80x24 |

The adapter's `Model` keeps only what is about the terminal: the `KeyMap` and `Styles`, the backend and `PreviewFunc` its commands call, whether it is standalone, and whether it has quit.

### Async Directory and Preview Reading

Directory reads are performed as Bubble Tea commands (async). This prevents the UI from blocking on slow filesystems (network drives, large directories). The core asks for one with a `ReadDir` effect; the adapter's command calls `core.LoadDir`, which reads the raw entries through the active `FileSystem` and turns them into sorted, filtered `core.Entry` values (`BuildEntries`: hidden files, glob filters and extensions), and delivers them to `Update` as a `core.DirRead`. Each read the core asks for takes the next sequence number, and a `DirRead` whose number is not the latest is dropped, so a slow read of a directory the user has left changes nothing. `Init` reuses the latest number instead of taking a new one, because `Model.Init` runs on a copy whose changes are lost. For the latest read, the core swaps in the new list, restores the cursor via `returnTo`, and asks for the preview.

The preview is loaded the same way: a `LoadPreview` effect becomes a command that returns a `core.PreviewLoaded` tagged with the path and load sequence number it was built for (see [Preview Pane](#preview-pane)).

Creating and deleting are not asynchronous: a `Write` effect is performed by the adapter inside the same `Update`, and its result is applied at once as a `WriteDone`, so the file is gone and the status message shows by the time `Update` returns.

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

The picker never touches `os` directly. It reads and navigates through the `FileSystem` interface (`filesystem_fs.go`), which owns both directory access and path manipulation (`Parent`, `Base`, `Join`, `Display`, `Root`), so every stored path is in that backend's path space. `internal/core` declares interfaces with the same method sets, so any `FileSystem` is a `core.FileSystem`; the core uses only the path methods and a check for `WritableFileSystem`, and leaves reads and writes to effects. The default `osFS` passes straight through to the OS helpers in `filesystem.go`. `WithFS` wraps any `io/fs.FS` in `fsAdapter`, which works in slash-separated, root-relative paths with `.` as the root.

Writes go through the optional `WritableFileSystem` extension. `osFS` implements it; `fsAdapter` does not, so on an `io/fs` backend the create/delete keys only show a read-only status message. For non-OS backends, `NewModel` disables symlink expansion. On `fsAdapter` it replaces an absolute start directory (such as the default working directory) with the root and cleans a relative one with `io/fs` rules. Any other backend gets `StartDir` unchanged, unless it is empty or still the working directory recorded by `DefaultOptions`, in which case it starts at `Root()`.

### Standalone and Embedded Mode

Every way out of the picker goes through the core's `finish`, which records the lifecycle status and returns a `Finish` effect. In standalone mode (the `Pick*` API, which owns its `tea.Program`) the adapter returns `tea.Quit`, and `runPicker` reads `SelectedPaths` from the model inside the final `program`. In embedded mode (`New`, or `Options.Embedded`) it never quits; it returns a command yielding `DoneMsg`, and the parent program reacts in its own `Update` or polls `State`. Once the status leaves browsing, the core drops key presses and late `DirRead`s (a paste has no effect outside search and the name prompt), so the result cannot change while a parent keeps forwarding messages; `tea.WindowSizeMsg` still applies.

### Preview Pane

When enabled, the core's `layout` splits the width between the list and the pane, giving the pane about two fifths and dropping it entirely on terminals narrower than 80 columns or when either column would get too small. When the highlighted entry or the directory changes, `loadPreview` records the entry's path, shows a `Loading…` placeholder, and returns a `LoadPreview` effect; the adapter builds the preview text off the event loop: the `PreviewFunc` if set, otherwise `core.BuildPreview` (a metadata header, then a directory listing or the first 64 KiB of the file, with NUL bytes marking a binary file). Each load also takes the next sequence number, and the core keeps a `PreviewLoaded` only if both its path and its sequence number match the latest load, so results for entries the cursor has already left, and older results for the same entry, are dropped. The pane size each load was built for is recorded with it. After a resize and whenever a prompt opens or closes, `resizePreview` keeps the cached text without touching the filesystem when the pane shrinks or keeps its size, and reloads when the pane grows beyond the recorded size (so a directory listing's `… +N more` cutoff or a `PreviewFunc`'s output matches the larger pane; the cached text stays until the result arrives) or when the cache does not belong to the highlighted entry (for example when the pane first appears). Each `Frame` fits the text to the current pane: the core cuts a directory listing itself, so that its last row still counts the entries left out, and the adapter's `clipLines` cuts everything else when rendering; `renderSplit` pins both columns to the same height so the footer does not jump as previews change length.

### Sanitizing Untrusted Text

File names and file contents are attacker-controlled, and raw control sequences reaching the terminal can rewrite the window title, move the cursor or set the clipboard (OSC 52). Every untrusted string must pass through `core.Sanitize` before it is written to the output. It replaces C0, DEL and C1 control characters and invalid UTF-8 bytes with `?`, one rune per replaced rune, so match highlighting positions stay aligned.

The rule is enforced by types. `Sanitize` returns a `core.SafeText`, which nothing outside the core can give content and nothing inside it does except `Sanitize`, and every `Frame` field that can hold untrusted text is a `SafeText`: the breadcrumb, entry names, search and input text, the delete prompt, the status message, the built-in preview (sanitized by `core.BuildPreview`, keeping `\n` and `\t`) and the error banner. Errors need it too: filesystem errors embed the path, so the banner renders a file name. A core test walks the `Frame` type and fails on any plain string field outside a short list of trusted ones (the caller's title and help text, counters, formatted sizes). `validateName` additionally rejects control characters when creating entries.

Output from a custom `PreviewFunc` is deliberately not sanitized, since it is caller code that may emit its own styling. It travels as `core.RawANSI`, so that exception is visible wherever it is handled; the exported `SanitizeText` lets callers apply the same treatment to names and contents they include. `security_test.go` covers each render path end to end, `internal/core/frame_test.go` each `Frame` field that carries untrusted text, and a new render path needs a case in both.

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
