# Contributing

Thanks for your interest in rummage. This guide covers the development setup,
the checks CI runs, and how to submit a change. By participating you agree to
follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Development setup

Prerequisites:

- Go, the version in `go.mod` or newer
- [golangci-lint](https://golangci-lint.run/) v2, for linting. CI pins the
  exact version in `.github/workflows/ci.yml`.
- Optional: [vhs](https://github.com/charmbracelet/vhs) (with ffmpeg and ttyd),
  only if you need to regenerate the README demos with `make demos`

```sh
git clone https://github.com/<your-username>/rummage.git
cd rummage
go build ./...
go test -race -count=1 ./...
```

rummage is a single Go module with no cgo and no OS-specific dependencies.
The library (package `finder`) lives at the repository root, runnable example
programs live under `examples/`, and longer documentation lives in `docs/`.

To try a change interactively, run an example:

```sh
go run ./examples/basic                     # file picker with flags for every option
go run ./examples/basic -mode multi -filter "*.go"
make build                                  # builds every example into bin/
```

## Checks

Run the same checks CI runs before you open a pull request:

```sh
make ci
```

That runs, in order:

```sh
gofmt -l .                    # must print nothing; `make fmt` fixes formatting
go vet ./...                  # `make vet`
golangci-lint run ./...       # `make lint`; configured in .golangci.yml
go test -race -count=1 ./...  # `make test`
```

The race detector needs cgo and a C toolchain on Linux and Windows; that
applies only to the test run, not to the library. `make cover`
writes an HTML coverage report to `bin/coverage.html`.

CI runs the tests on Linux, macOS and Windows. Keep code portable: use
`path/filepath` for host paths, and remember that Windows forbids some
characters in filenames that are legal elsewhere (skip such tests on Windows,
as `security_test.go` does).

## Code style

- Code is formatted with `gofmt` and must pass golangci-lint with the
  repository's `.golangci.yml` (the `standard` linter set plus all staticcheck
  checks).
- Pure Go only: no cgo and no OS-specific dependencies.
- Configuration uses functional options (`WithStartDir`, `WithFilter`, ...).
  Keybindings and styles stay overridable through `KeyMap` and `Styles`.
- Exported identifiers need godoc comments. If you change public API, update
  `README.md` and `docs/API.md` to match, and add a runnable example to
  `example_test.go` where it helps.
- Black-box tests use `package finder_test`. Tests that need unexported
  internals go in a `*_internal_test.go` file in `package finder`.

## Security invariant: sanitize untrusted strings

Filenames and file contents are attacker-controlled. Raw ANSI or OSC escape
sequences reaching the terminal allow window-title rewrites, cursor
manipulation and OSC 52 clipboard hijacking. Every untrusted string must pass
through the sanitizer before it is rendered. The picker logic in
`internal/core` enforces this with types: text reaches a `core.Frame` only as a
`core.SafeText`, which only `core.Sanitize` can produce, and a test fails if a
`Frame` field holds a plain string that is not on its short trusted list. Keep
it that way when adding fields.

- Errors embed paths. `os.ReadDir` returns a `*PathError` whose message
  contains the path, so rendering an error means rendering a filename.
- The built-in preview is sanitized while keeping newlines and tabs. Output from
  a caller-supplied `PreviewFunc` is intentionally passed through raw, because
  it is the caller's own code and may emit its own styling. Do not change that.
- `validateName` (in `filesystem.go`) rejects control characters when creating
  files, as defense in depth. It does not replace sanitizing on render.

Any new render path needs a case in `security_test.go`, and a new `Frame` field
that carries untrusted text needs one in `internal/core/frame_test.go`. Assert
with `assertNoInjection` rather than checking for the payload text, since
lipgloss legitimately emits SGR sequences (`ESC [ ... m`).

`internal/core` must not import Charm or terminal packages; a `depguard` rule in
`.golangci.yml` enforces that.

To report a vulnerability, follow [SECURITY.md](SECURITY.md). Do not open a
public issue.

## Submitting changes

- rummage uses trunk-based development on `main`. Fork the repository and
  create a branch from `main`, named with a prefix: `feat/`, `fix/`, `chore/`,
  `docs/`, or `test/` (for example `fix/preview-tabs`).
- Keep commits small and focused: one logical change per commit, and one
  logical change per pull request.
- Run the checks above before pushing. CI must pass before a pull request is
  merged.
- Open a pull request against `main` and fill in the template with what
  changed, why, and how you tested it.

Bug reports and feature requests go through the issue templates.

By contributing, you agree that your contributions are licensed under the
project's [MIT License](LICENSE).
