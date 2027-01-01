# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.6.2] - 2026-12-31

### Fixed

- **A delete could remove a file from the wrong directory.** Searching while a
  directory was still loading brought back the previous directory's list under
  the new path, and deleting an entry then acted on the previous directory. The
  same could happen without a search when deleting before a newly opened
  directory had loaded. A search now applies to the directory that was opened,
  and nothing can be deleted until the list matches the path shown.
- **`y` could delete while the delete prompt was off the screen**, for example
  with the preview open on a file with long lines, or with a very long file
  name. The prompt now stays visible and shortens long names. When the terminal
  is too small to show both the prompt and the highlighted entry, `y` deletes
  nothing. Custom `Cursor` styles that add rows or limit the width can still cut
  the prompt off.
- A slow directory read no longer switches the picker back to a directory the
  user has already left, or replaces the list with its error.
- A deleted entry leaves the list at once, so pressing enter right after a
  delete no longer returns it. Keys typed before the list is read again now act
  on the next entry.
- After a delete that fails partway, files that are already gone are removed
  from the selection, and the list is read again.
- The preview no longer grows taller than the list when search or a prompt
  opens, or when a file has long lines, which pushed the footer off the screen.
  The `… +N more` count of a directory preview stays correct as the pane changes
  size.

### Changed

- A custom `PreviewFunc` is called again when closing search or a prompt makes
  the pane taller than the preview was built for. The previous output stays
  until the new one is ready.

## [0.6.1] - 2026-12-31

### Fixed

- **The delete prompt could switch to another entry.** A directory read that
  finished while "Delete x? (y/n)" was open replaced the list under the prompt,
  and `y` then deleted a different entry, recursively. The prompt now stays on
  the entry it named, or closes if that entry is no longer listed. Slow or
  network drives made this most likely.
- Deleting an entry in multi-select mode removes it from the selection, along
  with everything selected below a deleted directory. Before, the picker could
  return paths that no longer existed.
- The cursor stays in place after a delete instead of jumping to the top of the
  list, and the highlighted entry stays visible while the delete prompt is open.
- The "Deleted: x" message stays until the next key press. It was cleared as
  soon as the directory had been read again.
- The built-in preview of a directory shows its `… +N more` line when entries do
  not fit. The line was always cut off.

### Changed

- The `FileSystem` documentation now says that `Parent(Join(dir, name))` must
  return the same `dir` string, even after the entry is deleted. The picker
  relies on this to update a multi-selection after a delete.
- `github.com/charmbracelet/x/ansi` is updated to v0.12.2.

## [0.6.0] - 2026-12-20

No public API or behavior changes.

### Changed

- The picker's state machine, entry building, filtering, preview cache and
  sanitizer moved into an internal package, `internal/core`, that does not
  depend on Charm. The root package is now a thin Bubble Tea v2 adapter around
  it. Raw `View()` output is byte-identical to v0.5.0 across a large recorded
  set of interactions.
- Sanitization is enforced by type inside the core: untrusted text reaches the
  render data only as a sanitized `SafeText` value, and the one deliberate
  exception, custom `PreviewFunc` output, is carried as an explicitly raw type.
- Code uses current Go idioms (`slices.Contains`, `min`/`max`,
  range-over-int), and the `modernize` and `depguard` linters keep it that way
  and keep Charm out of the core.

## [0.5.0] - 2026-12-20

### Changed

This release breaks the embedding API and custom keymaps; the `Pick*` functions
are unchanged.

- **Charm v2.** rummage now uses `charm.land/bubbletea/v2`, `charm.land/bubbles/v2`
  and `charm.land/lipgloss/v2` instead of the deprecated
  `github.com/charmbracelet/*` v1 modules. `KeyMap` fields are v2
  `key.Binding` values and `Styles` fields are v2 `lipgloss.Style` values, and
  embedding requires Bubble Tea v2.
- **`Model` is a sub-model, not a `tea.Model`.** `Update` returns
  `(Model, tea.Cmd)` and `View` returns a string, like the Bubbles v2
  components. Embedders store the result directly
  (`m.picker, cmd = m.picker.Update(msg)`), place `picker.View()` in their own
  `tea.View` and set `AltScreen` themselves. Code that passed `NewModel(...)`
  straight to `tea.NewProgram` needs a small wrapper that implements
  `tea.Model`. The `Pick*` functions are unchanged.
- The default Toggle binding is `"space", "tab"`. Custom keymaps that bind
  `" "` must use `"space"`.
- `alt+<letter>` no longer types the letter in search or the new-entry prompt.
- `View()` always contains full color codes; Bubble Tea reduces them to what
  the terminal supports.
- The preview pane loads asynchronously, so slow filesystems no longer block
  the UI. It shows `Loading…` until the result arrives and drops results for an
  entry the cursor has left. `PreviewFunc` runs inside a `tea.Cmd` and calls can
  overlap, so it must be safe for concurrent use; it is called again only when
  the pane grows beyond the size it last built for.
- A `FileSystem` assigned directly to `Options.FS` receives `StartDir`
  unchanged, in its own path syntax, and starts at its `Root()` only when
  `StartDir` is empty or still the working directory set by `DefaultOptions`.
  `WithFS` keeps its `io/fs` rules.

### Removed

- The unused `Permission` and `Border` fields of `Styles`; they were never
  rendered.

### Added

- Bracketed paste goes into the search term and the new-entry prompt like
  typed text, and is ignored while browsing, at the delete prompt and after the
  picker is done. Delete confirmation takes a single `y` key press, so a pasted
  `y` cannot confirm it.
- A weekly workflow opens an issue when a newer Go patch release is available
  for the pinned toolchain, and `govulncheck` runs weekly on `main`.

### Fixed

- An embedded picker kept handling keys and directory reads after it
  finished, so a parent that kept forwarding messages could change
  `SelectedPath()`, get a second `DoneMsg`, or in interactive mode delete the
  current directory.
- Names and the breadcrumb are truncated by grapheme cluster, so emoji, flags
  and combining marks are no longer cut apart or measured too wide.

## [0.4.0] - 2026-12-20

### Security

- **Raw C1 bytes in names and previews.** A raw `0x9B` byte (8-bit CSI) is
  not valid UTF-8, so it decoded as U+FFFD and passed the control-character
  check unchanged; lipgloss then read it as a CSI. The 0.3.0 entry's claim that
  C1 controls are stripped only held for encoded C1 characters. Invalid UTF-8
  is now replaced, so the byte no longer reaches the terminal through entry
  names or the built-in preview.
- `CreateFile` and `CreateDir` reject names that are not valid UTF-8, so they
  refuse a raw `0x9B` as well. Names in legacy 8-bit encodings such as Latin-1
  can no longer be created through them.
- The example programs and godoc examples sanitize the paths they print and
  the filenames they pass to a custom `PreviewFunc`.
- Release binaries are built with Go 1.26.12. Go 1.25 is out of upstream
  support and go1.25.14 lacks later standard-library fixes; `govulncheck`
  found none of them reachable from rummage.

### Added

- `SanitizeText`, the sanitizer used for every render path, for callers that
  write untrusted text themselves. Output from a custom `PreviewFunc` is still
  written unmodified, and the docs now say so.
- Contributing guide, code of conduct, issue and pull request templates, and
  `make ci`, which runs the same checks as CI.

### Changed

- **Go 1.26 is now required** (`go 1.26.0`). `golang.org/x/term` is updated to
  v0.49.0.
- `New(WithMode(...))` uses a title that matches the mode, as the `Pick*`
  functions already did, unless `WithTitle` is set.
- `SelectedPath()` in multi-select mode returns the first path in sorted order
  instead of an arbitrary selected path.
- `~user/...` is no longer expanded to the current user's home directory; only
  `~` and `~/...` are.
- `ToWindowsPath("/mnt/c")` returns `C:\` instead of `C:`, and `/mnt/<name>`
  paths whose first component is not a drive letter are left unchanged (before,
  `/mnt/cdrom` became `C:drom`).
- CI tests the current and previous Go releases and runs `govulncheck`, a
  `go mod tidy` check and a GoReleaser snapshot build on pull requests.
- API, architecture and package documentation updated to match the code.

### Fixed

- Preview lines are clipped by display width, so styled `PreviewFunc` output
  is no longer cut inside an escape sequence and wide characters no longer
  overflow the pane.
- The search box accepts spaces.
- Search highlights stay aligned after a sanitized character.
- The help bar measures key labels by display width.

## [0.3.3] - 2026-12-20

### Security

- **`DeletePath` could remove a Windows drive root.** The root check compared
  the resolved path against `/` only. On Windows, `filepath.Abs("/")` resolves
  to the root of the current drive, so `DeletePath("/")` or `DeletePath("\\")`
  passed the check and called `os.RemoveAll` on the whole drive. It now refuses
  any path without a parent: `/`, drive roots such as `C:\`, and UNC share
  roots. The interactive picker could not reach this, but the test suite's own
  `TestDeletePathRefusesRoot` did: do not run the test suite of v0.3.2 or
  earlier on Windows.

### Changed

- Dependency updates: `charmbracelet/bubbles` v1.0.1, `bubbletea` v1.3.11,
  `lipgloss` v1.1.1.
- CI actions bumped: `actions/checkout` v7.0.1, `actions/setup-go` v7.1.0,
  `codecov/codecov-action` v7.1.1, `goreleaser-action` v7.3.0.

## [0.3.2] - 2026-09-27

### Security

- **Escape sequences in the error banner.** Filesystem errors embed the
  offending path, and the error banner rendered them raw, so a directory whose
  name carried ANSI/OSC sequences reached the terminal through the banner even
  though the entry list was already sanitized. The banner now goes through the
  same control-character sanitization as every other render path.
- Release binaries are now built with Go 1.25.14 (`toolchain` directive) to pick
  up the fix for GO-2026-4602 in `os`. The minimum Go version for importers is
  unchanged at 1.25.0.

### Changed

- Dependency updates: `sahilm/fuzzy` v0.1.3, `golang.org/x/term` v0.45.0, and
  indirect updates to `x/sys`, `x/text`, `charmbracelet/x/ansi`,
  `go-runewidth`, `go-isatty`, `go-colorful` and `xo/terminfo`.
- CI actions bumped: `actions/checkout` v7, `actions/setup-go` v6.5.0,
  `codecov/codecov-action` v7, `golangci-lint-action` v9.3.0,
  `goreleaser-action` v7.2.3.

## [0.3.1] - 2026-05-29

### Changed

- README demo recordings (VHS).
- CI actions bumped: `codecov/codecov-action` v6, `goreleaser-action` v7.

## [0.3.0] - 2026-05-29

### Changed

- **Renamed `go-finder` → `rummage`.** The module path is now
  `github.com/rummage-dev/rummage` (previously
  `github.com/SREsAreHumanToo/go-finder`). The package name is unchanged
  (`finder`), so the public API is identical — only the import path changes:

  ```go
  import finder "github.com/rummage-dev/rummage"
  ```

  `finder.PickFile()` and every other call work exactly as before. Existing
  users on the old path continue to resolve via GitHub's repository redirect.

### Security

- **Terminal escape-sequence injection** — untrusted filenames and previewed
  file contents are now stripped of control characters (C0/C1/DEL, including the
  `ESC` that prefixes every ANSI/OSC sequence) before being rendered. Previously
  a crafted name or file in a browsed directory could emit raw escape sequences
  to the terminal (e.g. rewrite the window title via OSC 0, manipulate the
  cursor to spoof the UI, or hijack the clipboard via OSC 52). A custom
  `PreviewFunc` is trusted caller code and is left unsanitized. `validateName`
  also now rejects control characters in interactively created names.

### Fixed

- Breadcrumb and filename truncation are now rune/display-width aware, so a
  multibyte name is never sliced mid-rune into invalid UTF-8.

### Added

- **Extension filter** — `WithExtensions("pdf", "docx", "doc")` limits the
  picker to a set of file extensions, matched case-insensitively (so
  `Report.PDF` is included). Accepts values with or without a leading dot.
  Composes with `WithFilter`: a file is shown if it matches either. This is the
  ergonomic, case-correct path for the common "only allow these document types"
  use case, where the case-sensitive `WithFilter("*.pdf")` glob falls short.

## [0.2.0] - 2026-05-28

The biggest feature release yet: rummage goes from a one-line picker to the
batteries-included **and** embeddable terminal picker for Go, while staying fully
backward-compatible. Existing `PickFile`/`PickFolder`/`PickAny`/`PickMultiple`
code keeps working unchanged.

### Added

- **Fuzzy search** — `/` filters with scored fuzzy matching (via `sahilm/fuzzy`),
  ranked best-match-first, with matched characters highlighted as you type. Opt
  out with `WithFuzzySearch(false)` for plain substring matching.
- **Pluggable filesystem** — `WithFS(fs.FS)` browses any `io/fs.FS` (e.g.
  `embed.FS`, `fstest.MapFS`), not just the host OS. Introduces the `FileSystem`
  and `WritableFileSystem` interfaces. Custom filesystems are read-only, so
  interactive create/delete degrades gracefully.
- **Preview pane** — opt-in `WithPreview(true)` shows a side pane previewing the
  highlighted entry (file head, directory listing, or metadata). Customizable via
  `WithPreviewFunc` and the new `PreviewFunc` type.
- **Embeddable component** — `New(...Option)` returns a Bubble Tea sub-model you
  can nest in your own program; it reports completion via `DoneMsg` and `State()`
  (with `Done()`) instead of quitting. Also adds `WithEmbedded`.
- New styles: `Styles.Preview`, `Styles.PreviewBorder`, `Styles.Match`.
- New examples: `examples/preview` and `examples/embedded`; a `-preview` flag on
  `examples/basic`.
- README "Why rummage?" comparison table and `docs/POSITIONING.md`.

### Fixed

- Preview rendering no longer jumps or corrupts the display while scrolling:
  list and preview columns are fixed-height, the list is sized from the actual
  (wrap-aware) help-bar height, and a new `clampView` hard-limits every frame to
  the terminal width × height so no line can wrap and the frame can never
  overflow the screen at any terminal size.

### Compatibility

No breaking changes. Requires Go 1.25+.

## [0.1.2] - 2026-05-27

- Packaging and tooling: `doc.go` with runnable godoc examples, `.golangci.yml`,
  `SECURITY.md`, GoReleaser, and Codecov; CI test step uses bash on Windows.

## [0.1.1] - 2026-05-05

- Maintenance and dependency updates.

## [0.1.0] - 2026-03-11

- Initial release: cross-platform terminal file/folder picker built on Bubble
  Tea. File, folder, any, and multi-select modes; live search; interactive
  create/delete; hidden-file toggle; symlink expansion; WSL path helpers; and
  fully customizable keybindings and styles.

[Unreleased]: https://github.com/rummage-dev/rummage/compare/v0.6.2...HEAD
[0.6.2]: https://github.com/rummage-dev/rummage/compare/v0.6.1...v0.6.2
[0.6.1]: https://github.com/rummage-dev/rummage/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/rummage-dev/rummage/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/rummage-dev/rummage/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/rummage-dev/rummage/compare/v0.3.3...v0.4.0
[0.3.3]: https://github.com/rummage-dev/rummage/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/rummage-dev/rummage/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/rummage-dev/rummage/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/rummage-dev/rummage/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/rummage-dev/rummage/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/rummage-dev/rummage/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/rummage-dev/rummage/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/rummage-dev/rummage/releases/tag/v0.1.0
