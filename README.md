# rummage

> A **TUI file picker, file explorer, and fuzzy finder for Go!** Browse, search, and select files or folders from the terminal like the ultimate superuser you are.

[![CI](https://github.com/rummage-dev/rummage/actions/workflows/ci.yml/badge.svg)](https://github.com/rummage-dev/rummage/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/rummage-dev/rummage.svg)](https://pkg.go.dev/github.com/rummage-dev/rummage)
[![Go Report Card](https://goreportcard.com/badge/github.com/rummage-dev/rummage)](https://goreportcard.com/report/github.com/rummage-dev/rummage)
[![codecov](https://codecov.io/gh/rummage-dev/rummage/graph/badge.svg)](https://codecov.io/gh/rummage-dev/rummage)

<p align="center">
  <img src="docs/demo/hero.gif" alt="rummage demo: fuzzy-searching files with live match highlighting and a side preview pane, then selecting one — all from the terminal" width="800">
</p>

A cross-platform, terminal-based (TUI) file and folder picker, explorer, and fuzzy finder for Go. Works consistently across Windows, macOS, Linux, BSD, WSL, and Git Bash with zero OS-specific dependencies.

```go
path, err := finder.PickFile()   // one import, one line
```

Most Go terminal pickers are *components* you wire into your own Bubble Tea
update/view loop. **rummage is the batteries-included alternative**: a single
call that returns the selected path — with fuzzy search, multi-select, a preview
pane, and interactive create/delete built in — yet it still embeds as a Bubble
Tea sub-model when you want full control.

## Why rummage?

| | rummage | [bubbles/filepicker](https://github.com/charmbracelet/bubbles) | [huh](https://github.com/charmbracelet/huh) file field | [go-fuzzyfinder](https://github.com/ktr0731/go-fuzzyfinder) |
|---|:---:|:---:|:---:|:---:|
| One-line standalone API | ✅ | ❌ | ❌ | ✅ |
| Embeddable Bubble Tea sub-model | ✅ | ✅ | ➖ form field | ❌ |
| Directory tree navigation | ✅ | ✅ | ✅ | ❌ list only |
| Fuzzy search + highlight | ✅ | ❌ | ❌ | ✅ |
| Multi-select | ✅ | ❌ | ❌ | ✅ |
| File-or-folder (`ModeAny`) | ✅ | ➖ | ❌ | ❌ |
| Interactive create / delete | ✅ | ❌ | ❌ | ❌ |
| Preview pane | ✅ | ❌ | ❌ | ✅ |
| Custom `io/fs.FS` backend | ✅ | ❌ | ❌ | ➖ |

See [`docs/POSITIONING.md`](docs/POSITIONING.md) for the full landscape analysis.

## See it in action

**Preview pane** — a file's head, a directory's listing, or metadata, beside the cursor:

<img src="docs/demo/preview.png" alt="rummage preview pane showing a README's contents beside the directory list" width="760">

**Multi-select across directories** — toggle with `space`/`tab`; selections persist as you navigate in and out of folders:

<img src="docs/demo/multi.png" alt="rummage multi-select with two files checked and a '2 selected' counter" width="760">

**Interactive create / delete** — make files and folders (or delete entries) without leaving the picker (`n` / `N` / `d`):

<img src="docs/demo/interactive.png" alt="rummage interactive mode after creating a new file" width="760">

> All recordings are reproducible — run `make demos` to regenerate them (see [`docs/demo/`](docs/demo)).

## Features

- **Four picker modes**: single file, single folder, any (file or folder), and multi-select
- **Fuzzy search filtering**: press `/` to filter entries in real time, ranked best-match-first with matched characters highlighted (opt out with `WithFuzzySearch(false)` for plain substring matching)
- **Interactive mode**: create files/folders and delete entries without leaving the picker
- **Glob-based file filtering** (`*.go`, `*.txt`, etc.), plus case-insensitive extension filtering with `WithExtensions`
- **Hidden file support**: toggle at runtime, or force-show with distinct dim styling
- **Symlink expansion**: optionally resolve symlinks to real paths
- **Pluggable filesystem**: browse any `io/fs.FS` (e.g. `embed.FS`, `fstest.MapFS`) via `WithFS` — defaults to the host OS
- **Preview pane**: optional side pane (`WithPreview`) showing a file's head, a directory's listing, or metadata; customizable via `WithPreviewFunc`, whose output is written to the terminal unmodified, so sanitize names and file contents with `SanitizeText`
- **Standalone or embeddable**: one-line `PickFile()` etc., or embed the picker as a Bubble Tea sub-model with `New` (reports completion via `DoneMsg`)
- **Smart truncation**: long paths and filenames are truncated with `…` to fit the terminal
- **Fully customizable**: override any keybinding or visual style
- **Vim-style navigation** (`h/j/k/l`) plus standard arrow keys
- **WSL path conversion** utilities (`/mnt/c/...` ↔ `C:\...`)
- **Alt-screen mode**: restores terminal on exit
- **No cgo**, no external dependencies beyond pure-Go TUI libraries

## Install

```bash
go get github.com/rummage-dev/rummage@latest
```

## Quick Start

```go
package main

import (
    "fmt"
    finder "github.com/rummage-dev/rummage"
)

func main() {
    path, err := finder.PickFile(
        finder.WithStartDir("~/projects"),
        finder.WithFilter("*.go"),
    )
    if err != nil {
        panic(err)
    }
    fmt.Println("Selected:", path)
}
```

### Pick a folder

```go
dir, err := finder.PickFolder()
```

### Pick a file or folder

```go
path, err := finder.PickAny()
```

### Multi-select

```go
paths, err := finder.PickMultiple(
    finder.WithFilter("*.log", "*.txt"),
    finder.WithHidden(true),
)
```

### Restrict to document types

`WithExtensions` limits the picker to a set of extensions, matched
case-insensitively (so `Report.PDF` is included). Use it instead of
`WithFilter("*.pdf")` when you want the common "only allow these file types"
behavior without worrying about case:

```go
path, err := finder.PickFile(
    finder.WithExtensions("pdf", "docx", "doc"),
)
```

### Interactive mode (create/delete)

```go
path, err := finder.PickFile(
    finder.WithInteractive(true),
)
```

### Custom keybindings and styles

```go
km := finder.DefaultKeyMap()
km.Cancel = key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "exit"))

s := finder.DefaultStyles()
s.Directory = lipgloss.NewStyle().Foreground(lipgloss.Color("82")).Bold(true)

path, err := finder.PickFile(
    finder.WithKeyMap(km),
    finder.WithStyles(s),
)
```

`key` is `charm.land/bubbles/v2/key` and `lipgloss` is `charm.land/lipgloss/v2`.

### Embed in your own Bubble Tea app

The `Pick*` functions run a standalone program. To embed the picker as a
sub-model in an existing Bubble Tea v2 program (`charm.land/bubbletea/v2`), use
`New`, which returns a model in embedded mode: it never quits your program and
reports completion via `finder.DoneMsg`.

Like the components in Bubbles, the picker's `Update` returns a `finder.Model`
and its `View` returns a string, so you call them from your own model rather
than passing the picker to `tea.NewProgram`. Your model's `View` decides
whether to use the alternate screen.

```go
type parent struct{ picker finder.Model }

func (m parent) Init() tea.Cmd { return m.picker.Init() }

func (m parent) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    if done, ok := msg.(finder.DoneMsg); ok {
        if done.State == finder.StateSelected {
            // use done.Paths
        }
        return m, tea.Quit // or switch to another view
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

// finder.New(finder.WithMode(finder.ModeFile), finder.WithPreview(true))
```

See [`examples/embedded`](examples/embedded) for a complete program.

## Keybindings

### Navigation

| Key | Action |
|---|---|
| `up` / `k` | Move cursor up |
| `down` / `j` | Move cursor down |
| `pgup` / `ctrl+u` | Page up |
| `pgdn` / `ctrl+d` | Page down |
| `g` / `home` | Jump to top |
| `G` / `end` | Jump to bottom |
| `right` / `l` | Open directory |
| `backspace` / `left` / `h` / `esc` | Go to parent directory |

### Selection

| Key | Action | Modes |
|---|---|---|
| `enter` | Select file / open directory (Folder: select directory; Multi-select: confirm on a file) | All modes |
| `space` / `tab` | Toggle selection / select item | Multi-select, Any |
| `ctrl+a` | Toggle all selections | Multi-select |
| `s` | Select current directory | Folder, Any |

### Other

| Key | Action |
|---|---|
| `/` | Search / filter entries (live) |
| `.` | Toggle hidden files (unavailable when forced on with `WithHidden(true)`) |
| `n` | New file (interactive mode; a folder in Folder mode) |
| `N` | New folder (interactive mode) |
| `d` / `delete` | Delete entry (interactive mode) |
| `q` / `ctrl+c` | Cancel and exit |

### Search mode

| Key | Action |
|---|---|
| Type characters | Filter entries live (fuzzy, ranked, matches highlighted) |
| Paste | Add the pasted text to the search |
| `backspace` | Remove last character (widens results) |
| `enter` | Accept filtered results |
| `esc` | Cancel search, restore full list |

### Interactive input (new file/folder)

| Key | Action |
|---|---|
| Type characters or paste | Enter name |
| `enter` | Create the file or folder |
| `esc` | Cancel |

Typing a name ending with `/` when creating a file (e.g. `mydir/`) creates a directory instead.

## Examples

```bash
# File picker (all flags)
go run ./examples/basic

# Folder picker
go run ./examples/folder

# Multi-select with filters
go run ./examples/multi

# Restrict to file extensions (case-insensitive, opt-in)
go run ./examples/extensions

# Interactive mode (create/delete)
go run ./examples/interactive

# Custom keybindings and styles
go run ./examples/custom

# Preview pane (built-in or custom)
go run ./examples/preview

# Embedded as a Bubble Tea sub-model
go run ./examples/embedded
```

The basic example supports flags for all options:

```bash
go run ./examples/basic -mode folder
go run ./examples/basic -mode multi -filter "*.go"
go run ./examples/basic -hidden
go run ./examples/basic -interactive
go run ./examples/basic -dir /tmp
go run ./examples/basic -expand -dir ~/symlink
go run ./examples/basic -preview
```

## Documentation

- [API Reference](docs/API.md)
- [Architecture](docs/ARCHITECTURE.md)

## Requirements

- Go 1.26+
- A terminal with ANSI escape code support (virtually all modern terminals)

## Acknowledgments

rummage stands on the shoulders of the excellent [Charm](https://charm.sh)
ecosystem and a few other great libraries:

- **[Bubble Tea](https://github.com/charmbracelet/bubbletea)** — the Elm-style
  TUI framework rummage is built on.
- **[Lip Gloss](https://github.com/charmbracelet/lipgloss)** — all styling and
  layout.
- **[Bubbles](https://github.com/charmbracelet/bubbles)** — its `key` package
  powers the overridable keybindings.
- **[sahilm/fuzzy](https://github.com/sahilm/fuzzy)** — scored fuzzy matching
  and match highlighting for search (the same matcher `bubbles/list` uses).
- **[golang.org/x/term](https://pkg.go.dev/golang.org/x/term)** — terminal size
  and capability detection.

A huge thank-you to [Charm](https://github.com/charmbracelet) for making
terminal UIs in Go a joy.

## Contributing

Contributions are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for the
development workflow, and please follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## License

MIT - see [LICENSE](LICENSE) for details.
