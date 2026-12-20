package finder_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	finder "github.com/rummage-dev/rummage"
)

// renderDir builds a model over dir, runs the initial directory read, and
// returns the rendered view — the exact bytes that would be written to the
// terminal.
func renderDir(t *testing.T, opts finder.Options) string {
	t.Helper()
	m := finder.NewModel(opts)
	msg := m.Init()()
	updated, _ := m.Update(msg)
	updated, _ = updated.(finder.Model).Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return updated.(finder.Model).View()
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
	if !strings.Contains(out, "hello") || !strings.Contains(out, "world") {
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
	updated, _ = updated.(finder.Model).Update(tea.WindowSizeMsg{Width: len(missing) + 80, Height: 40})
	out := updated.(finder.Model).View()

	if !strings.Contains(out, "Error:") {
		t.Fatalf("expected the error banner to render, got:\n%q", out)
	}
	if strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") {
		t.Fatalf("view leaked a raw OSC/BEL sequence through the error banner:\n%q", out)
	}
	// Only the control bytes need to go. The surrounding text stays readable —
	// "gone?]0;pwned?" is inert once ESC and BEL are gone, and keeping it means
	// the user can still see which path failed.
	if !strings.Contains(out, "no such file or directory") {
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

	opts := finder.DefaultOptions()
	opts.StartDir = dir
	opts.Preview = true
	out := renderDir(t, opts)

	if strings.Contains(out, "\x9b") {
		t.Fatalf("view leaked a raw 0x9B byte from a filename:\n%q", out)
	}
	if !strings.Contains(out, "c1?31mX.txt") {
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
	if !strings.Contains(out, "body?2J") {
		t.Errorf("expected the preview to render with the byte replaced, got:\n%q", out)
	}
}
