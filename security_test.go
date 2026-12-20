package finder_test

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	finder "github.com/rummage-dev/rummage"
)

// renderDir builds a model over dir, runs the initial directory read, and
// returns the rendered view — the exact bytes that would be written to the
// terminal.
func renderDir(t *testing.T, opts finder.Options) string {
	t.Helper()
	m := finder.NewModel(opts)
	m = send(t, m, m.Init()())
	return send(t, m, tea.WindowSizeMsg{Width: 120, Height: 40}).View()
}

// TestViewSanitizesMaliciousFilename verifies that a filename carrying terminal
// escape sequences cannot reach the rendered output. Without sanitization the
// raw ESC bytes would be written straight to the user's terminal, allowing
// window-title rewrites, cursor manipulation, or OSC 52 clipboard hijacking
// when browsing an attacker-controlled directory.
func TestViewSanitizesMaliciousFilename(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows forbids control characters in filenames")
	}
	dir := t.TempDir()
	// A name with an SGR sequence and an OSC set-window-title sequence.
	createFile(t, dir, "evil\x1b[31m\x1b]0;pwned\x07.txt", "x")

	opts := finder.DefaultOptions()
	opts.StartDir = dir
	out := renderDir(t, opts)

	// Legitimate lipgloss styling emits SGR (ESC [ … m) sequences, so the test
	// targets the markers an attacker needs that styling never produces: OSC
	// (ESC ]) and BEL (the OSC/title terminator).
	if strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") {
		t.Fatalf("view leaked a raw escape/control sequence from a filename:\n%q", out)
	}
}

// TestViewSanitizesPreviewContent verifies that escape sequences inside a
// previewed file's *contents* are neutralized before display. This is
// cross-platform because file contents (unlike filenames) may contain control
// bytes on every OS.
func TestViewSanitizesPreviewContent(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "notes.txt", "hello\x1b]0;pwned\x07\x1b[2Jworld")

	opts := finder.DefaultOptions()
	opts.StartDir = dir
	opts.Preview = true
	out := renderDir(t, opts)

	if strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") {
		t.Fatalf("view leaked a raw OSC/BEL sequence from preview content:\n%q", out)
	}
	// The benign text around the escapes should still be previewed.
	if !strings.Contains(ansi.Strip(out), "hello") || !strings.Contains(ansi.Strip(out), "world") {
		t.Errorf("expected preview to keep the readable text, got:\n%q", out)
	}
}

// TestViewSanitizesErrorBanner verifies that escape sequences reaching the
// error banner are neutralized. Filesystem errors embed the offending path —
// os.ReadDir returns a *PathError whose Error() contains it — so browsing to
// a directory whose *name* carries escapes would put them on the terminal
// through the error line even though the entry list itself is sanitized.
func TestViewSanitizesErrorBanner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows forbids control characters in path names")
	}
	// A path that cannot be read, carrying OSC set-window-title and BEL.
	missing := filepath.Join(t.TempDir(), "gone\x1b]0;pwned\x07")

	opts := finder.DefaultOptions()
	opts.StartDir = missing
	// Size the view to the path so a long temp dir (macOS) can't truncate the
	// banner before the error text.
	m := finder.NewModel(opts)
	updated, _ := m.Update(m.Init()())
	updated, _ = updated.Update(tea.WindowSizeMsg{Width: len(missing) + 80, Height: 40})
	out := updated.View()

	if !strings.Contains(ansi.Strip(out), "Error:") {
		t.Fatalf("expected the error banner to render, got:\n%q", out)
	}
	if strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") {
		t.Fatalf("view leaked a raw OSC/BEL sequence through the error banner:\n%q", out)
	}
	// Only the control bytes need to go. The surrounding text stays readable —
	// "gone?]0;pwned?" is inert once ESC and BEL are gone, and keeping it means
	// the user can still see which path failed.
	if !strings.Contains(ansi.Strip(out), "no such file or directory") {
		t.Errorf("expected the banner to still explain the failure, got:\n%q", out)
	}
}

// TestViewSanitizesRawC1InFilename verifies that a raw 0x9B byte, which 8-bit
// terminals read as CSI, cannot reach the view through an entry name or the
// preview header. 0x9B on its own is not valid UTF-8, so it decodes as U+FFFD
// rather than a control rune.
func TestViewSanitizesRawC1InFilename(t *testing.T) {
	dir := t.TempDir()
	name := "c1\x9b31mX.txt"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
		t.Skipf("filesystem rejects non-UTF-8 names: %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != name {
		t.Skip("filesystem does not store the raw 0x9B byte in names")
	}

	opts := finder.DefaultOptions()
	opts.StartDir = dir
	opts.Preview = true
	out := renderDir(t, opts)

	if strings.Contains(out, "\x9b") {
		t.Fatalf("view leaked a raw 0x9B byte from a filename:\n%q", out)
	}
	if !strings.Contains(ansi.Strip(out), "c1?31mX.txt") {
		t.Errorf("expected the name to render with the byte replaced, got:\n%q", out)
	}
}

// TestViewSanitizesRawC1InPreviewContent is the file-contents counterpart of
// TestViewSanitizesRawC1InFilename.
func TestViewSanitizesRawC1InPreviewContent(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "notes.txt", "body\x9b2J")

	opts := finder.DefaultOptions()
	opts.StartDir = dir
	opts.Preview = true
	out := renderDir(t, opts)

	if strings.Contains(out, "\x9b") {
		t.Fatalf("view leaked a raw 0x9B byte from preview content:\n%q", out)
	}
	if !strings.Contains(ansi.Strip(out), "body?2J") {
		t.Errorf("expected the preview to render with the byte replaced, got:\n%q", out)
	}
}

const oscTitle = "\x1b]0;pwned\x07"

// assertNoInjection fails if out carries a BEL, the 7-bit introducer of OSC,
// DCS, APC, PM or SOS, or any C1 control: a decoded rune in U+0080-U+009F or an
// invalid byte in 0x80-0x9F, which 8-bit terminals read as CSI, OSC and the
// like. Continuation bytes inside valid UTF-8 (語 ends in 0x9E) are not C1.
// ESC [ is not checked because lipgloss emits SGR.
func assertNoInjection(t *testing.T, what, out string) {
	t.Helper()
	for _, bad := range []string{"\x1b]", "\x1bP", "\x1b_", "\x1b^", "\x1bX", "\x07"} {
		if strings.Contains(out, bad) {
			t.Fatalf("%s leaked %q:\n%q", what, bad, out)
		}
	}
	for i := 0; i < len(out); {
		r, size := utf8.DecodeRuneInString(out[i:])
		if size == 1 && out[i] >= 0x80 && out[i] <= 0x9f || r >= 0x80 && r <= 0x9f {
			t.Fatalf("%s leaked C1 %q at byte %d:\n%q", what, out[i:i+size], i, out)
		}
		i += size
	}
}

// hostileFS is a writable FileSystem over a MapFS whose breadcrumb and failures
// echo attacker-controlled text, as a custom backend might. MapFS accepts names
// containing ESC and BEL, so these cases run on every OS.
type hostileFS struct {
	fstest.MapFS
	err error // returned by every write and by ReadDir below the root
}

func (h hostileFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if h.err != nil && name != "." {
		return nil, h.err
	}
	return h.MapFS.ReadDir(name)
}

func (hostileFS) Parent(p string) string         { return path.Dir(p) }
func (hostileFS) Base(p string) string           { return path.Base(p) }
func (hostileFS) Join(dir, name string) string   { return path.Join(dir, name) }
func (hostileFS) Display(p string) string        { return "/" + oscTitle + "/" + p }
func (hostileFS) Root() string                   { return "." }
func (h hostileFS) CreateFile(_, _ string) error { return h.err }
func (h hostileFS) CreateDir(_, _ string) error  { return h.err }
func (h hostileFS) Remove(string) error          { return h.err }

func newHostileModel(t *testing.T, h hostileFS, preview bool) finder.Model {
	t.Helper()
	opts := finder.DefaultOptions()
	opts.Mode = finder.ModeAny
	opts.Interactive = true
	opts.Preview = preview
	opts.FS = h
	m := finder.NewModel(opts)
	m = send(t, m, m.Init()())
	return send(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
}

// runes returns the key press for typing s: a single key, or for longer s the
// multi-rune event an input method can send.
func runes(s string) tea.KeyPressMsg {
	if r, size := utf8.DecodeRuneInString(s); size == len(s) {
		return tea.KeyPressMsg{Code: r, Text: s}
	}
	return tea.KeyPressMsg{Code: tea.KeyExtended, Text: s}
}

func paste(s string) tea.PasteMsg {
	return tea.PasteMsg{Content: s}
}

// TestViewSanitizesCustomDisplay verifies that the breadcrumb from a custom
// FileSystem.Display is sanitized like an OS path.
func TestViewSanitizesCustomDisplay(t *testing.T) {
	m := newHostileModel(t, hostileFS{MapFS: fstest.MapFS{"a.txt": {}}}, false)
	out := m.View()
	if !strings.Contains(ansi.Strip(out), "pwned") {
		t.Fatalf("expected the breadcrumb to render, got:\n%q", out)
	}
	assertNoInjection(t, "breadcrumb", out)
}

// TestViewSanitizesSearchText verifies that typed and bracketed-paste search
// text is sanitized in the search line.
func TestViewSanitizesSearchText(t *testing.T) {
	m := newHostileModel(t, hostileFS{MapFS: fstest.MapFS{"a.txt": {}}}, false)
	m = send(t, m, runes("/"))
	m = send(t, m, runes("x"+oscTitle))
	m = send(t, m, paste(oscTitle+"\u009b2J"))
	out := m.View()
	if !strings.Contains(ansi.Strip(out), "x?]0;pwned??]0;pwned??2J") {
		t.Fatalf("expected the typed and pasted search text to render, got:\n%q", out)
	}
	assertNoInjection(t, "search text", out)
}

// TestViewSanitizesSearchHighlight verifies that entries rendered through the
// fuzzy-match highlighter are sanitized.
func TestViewSanitizesSearchHighlight(t *testing.T) {
	name := "evil" + oscTitle + "\u009b31m.txt"
	m := newHostileModel(t, hostileFS{MapFS: fstest.MapFS{name: {}}}, false)
	m = send(t, m, runes("/"))
	m = send(t, m, runes("evil"))
	out := m.View()
	if !strings.Contains(ansi.Strip(out), "evil?]0;pwned?") {
		t.Fatalf("expected the highlighted entry to render, got:\n%q", out)
	}
	assertNoInjection(t, "highlighted entry", out)
}

// TestViewSanitizesNewEntryInput verifies that the new file and new folder
// prompts sanitize what the user types or pastes.
func TestViewSanitizesNewEntryInput(t *testing.T) {
	for _, tc := range []struct{ key, prompt string }{
		{"n", "New file:"},
		{"N", "New folder:"},
	} {
		m := newHostileModel(t, hostileFS{MapFS: fstest.MapFS{"a.txt": {}}}, false)
		m = send(t, m, runes(tc.key))
		m = send(t, m, paste("x"+oscTitle+"\u009b2J"))
		out := m.View()
		if !strings.Contains(ansi.Strip(out), tc.prompt+" x?]0;pwned??2J") {
			t.Fatalf("expected the %q prompt with the pasted name, got:\n%q", tc.prompt, out)
		}
		assertNoInjection(t, tc.prompt+" input", out)
	}
}

// TestViewSanitizesDeleteFlow verifies that the delete confirmation and the
// "Deleted:" status message sanitize the entry name.
func TestViewSanitizesDeleteFlow(t *testing.T) {
	m := newHostileModel(t, hostileFS{MapFS: fstest.MapFS{"evil" + oscTitle + ".txt": {}}}, false)
	m = send(t, m, runes("d"))
	out := m.View()
	if !strings.Contains(ansi.Strip(out), "Delete ") {
		t.Fatalf("expected the delete confirmation, got:\n%q", out)
	}
	assertNoInjection(t, "delete confirmation", out)

	// Render before the directory re-read, which clears the status line.
	updated, _ := m.Update(runes("y"))
	out = updated.View()
	if !strings.Contains(ansi.Strip(out), "Deleted: ") {
		t.Fatalf("expected the Deleted status, got:\n%q", out)
	}
	assertNoInjection(t, "Deleted status", out)
}

// TestViewSanitizesStatusErrors verifies that "Error: ..." status messages,
// which embed the backend's error text, are sanitized for both delete and
// create failures.
func TestViewSanitizesStatusErrors(t *testing.T) {
	h := hostileFS{
		MapFS: fstest.MapFS{"a.txt": {}},
		err:   &fs.PathError{Op: "write", Path: "evil" + oscTitle, Err: fs.ErrPermission},
	}

	m := newHostileModel(t, h, false)
	m = send(t, m, runes("d"))
	m = send(t, m, runes("y"))
	out := m.View()
	if !strings.Contains(ansi.Strip(out), "Error: ") {
		t.Fatalf("expected a delete error, got:\n%q", out)
	}
	assertNoInjection(t, "delete error", out)

	m = newHostileModel(t, h, false)
	m = send(t, m, runes("n"))
	m = send(t, m, runes("x"))
	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	out = m.View()
	if !strings.Contains(ansi.Strip(out), "Error: ") {
		t.Fatalf("expected a create error, got:\n%q", out)
	}
	assertNoInjection(t, "create error", out)
}

// TestViewSanitizesDirectoryPreview verifies that the built-in preview of a
// directory sanitizes its children's names.
func TestViewSanitizesDirectoryPreview(t *testing.T) {
	m := newHostileModel(t, hostileFS{MapFS: fstest.MapFS{
		"sub/evil" + oscTitle + ".txt": {},
		"sub/c1\u009b2J.txt":           {},
	}}, true)
	out := m.View()
	if !strings.Contains(ansi.Strip(out), "evil?]0;pwned?.txt") {
		t.Fatalf("expected the directory preview to list the children, got:\n%q", out)
	}
	assertNoInjection(t, "directory preview", out)
}

// TestViewSanitizesPreviewReadError verifies that the "(cannot read: err)"
// line of the built-in directory preview is sanitized; the error embeds a path.
func TestViewSanitizesPreviewReadError(t *testing.T) {
	m := newHostileModel(t, hostileFS{
		MapFS: fstest.MapFS{"locked/x.txt": {}},
		err:   &fs.PathError{Op: "open", Path: "locked" + oscTitle, Err: fs.ErrPermission},
	}, true)
	out := m.View()
	if !strings.Contains(ansi.Strip(out), "cannot read") {
		t.Fatalf("expected the preview read error, got:\n%q", out)
	}
	assertNoInjection(t, "preview read error", out)
}

// TestViewSanitizesStringEscapes verifies that DCS, APC, PM and SOS sequences
// and C1 control runes in a name are neutralized in the entry list and the
// directory preview.
func TestViewSanitizesStringEscapes(t *testing.T) {
	name := "a\x1bPq\x1b\\b\x1b_apc\x1b\\c\x1b^pm\x1b\\d\x1bXsos\x1b\\" +
		"e\u0090f\u0098g\u009dh\u009ei\u009fj.txt"
	m := newHostileModel(t, hostileFS{MapFS: fstest.MapFS{
		name:          {},
		"sub/" + name: {},
	}}, true)
	out := m.View()
	if strings.Count(ansi.Strip(out), "a?Pq?\\b?_apc?\\c?^pm?\\d?Xsos?\\e?f?g?h?i?j.txt") != 2 {
		t.Fatalf("expected the entry and its preview to render with the controls replaced, got:\n%q", out)
	}
	assertNoInjection(t, "string escapes", out)
}

// TestViewNonASCIINamesPassInjectionCheck guards assertNoInjection against
// flagging continuation bytes of valid UTF-8: 語 ends in 0x9E and Λ in 0x9B.
func TestViewNonASCIINamesPassInjectionCheck(t *testing.T) {
	m := newHostileModel(t, hostileFS{MapFS: fstest.MapFS{"日本語.md": {}, "Λ.txt": {}}}, false)
	out := m.View()
	if !strings.Contains(ansi.Strip(out), "日本語.md") || !strings.Contains(ansi.Strip(out), "Λ.txt") {
		t.Fatalf("expected both names in the entry list, got:\n%q", out)
	}
	assertNoInjection(t, "non-ASCII names", out)
}
