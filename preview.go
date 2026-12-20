package finder

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rummage-dev/rummage/internal/core"
)

const (
	// previewMaxBytes caps how much of a file is read for the preview.
	previewMaxBytes = 64 * 1024
	// previewMinTotalWidth is the minimum terminal width at which the preview
	// pane is shown; below this the picker stays single-column.
	previewMinTotalWidth = 80
	// previewMinPaneWidth is the minimum content width of the preview pane.
	previewMinPaneWidth = 24
	// listMinWidth is the minimum width reserved for the file list when the
	// preview pane is visible.
	listMinWidth = 30
)

// layout returns the content width of the file list, and the content width and
// height of the preview pane. When the preview is disabled or the terminal is
// too narrow, prevW and prevH are zero and listW spans the full width.
func (m Model) layout() (listW, prevW, prevH int) {
	if !m.options.Preview || m.width < previewMinTotalWidth {
		return m.width, 0, 0
	}
	const overhead = 2 // PreviewBorder left border + left padding

	prevW = max(m.width*2/5, previewMinPaneWidth)
	if m.width-prevW-overhead < listMinWidth {
		prevW = m.width - overhead - listMinWidth
	}
	if prevW < previewMinPaneWidth {
		return m.width, 0, 0
	}
	return m.width - prevW - overhead, prevW, m.visibleRows()
}

// previewPlaceholder fills the preview pane while its content is loading.
const previewPlaceholder = "Loading…"

// previewMsg carries the preview built in the background for path by the load
// numbered seq: the sanitized built-in preview in text, or a custom
// PreviewFunc's output in raw.
type previewMsg struct {
	path string
	seq  uint64
	text core.SafeText
	raw  core.RawANSI
}

// loadPreview shows the placeholder for the highlighted entry and returns a
// command that builds its preview off the event loop. It is called whenever
// the selection or directory changes.
func (m *Model) loadPreview() tea.Cmd {
	m.previewSeq++
	m.previewPath = ""
	m.previewText = core.SafeText{}
	m.previewRaw = ""
	m.previewLoading = false
	m.previewClipW, m.previewClipH = 0, 0

	if !m.options.Preview {
		return nil
	}
	_, prevW, prevH := m.layout()
	if prevW <= 0 || prevH <= 0 {
		return nil
	}
	if m.cursor < 0 || m.cursor >= len(m.entries) {
		return nil
	}

	e := m.entries[m.cursor]
	m.previewPath = e.Path
	m.previewW, m.previewH = prevW, prevH
	m.previewLoading = true
	m.previewClipW, m.previewClipH = prevW, prevH

	pm := *m
	seq := m.previewSeq
	return func() tea.Msg {
		msg := previewMsg{path: e.Path, seq: seq}
		if pm.options.PreviewFunc != nil {
			// A custom PreviewFunc is trusted caller code and may emit its own ANSI
			// styling, so its output is not sanitized. The built-in preview reads
			// untrusted file contents and must be, preserving the line/tab structure
			// that clipLines relies on.
			msg.raw = core.RawANSI(pm.options.PreviewFunc(FileEntry(e), prevW, prevH))
		} else {
			msg.text = core.Sanitize(pm.buildPreview(e, prevW, prevH), '\n', '\t')
		}
		return msg
	}
}

// resizePreview re-clips the cached preview to the current pane size when the
// pane shrinks or keeps its size. It reloads when the pane grows beyond the
// size the preview was built for, or when the cache does not belong to the
// highlighted entry, e.g. when the pane first becomes visible.
func (m *Model) resizePreview() tea.Cmd {
	_, prevW, prevH := m.layout()
	if m.previewPath == "" || m.previewPath != m.currentPath() || prevW > m.previewW || prevH > m.previewH {
		return m.loadPreview()
	}
	m.clipPreview()
	return nil
}

// clipPreview fits the cached preview text, or the placeholder while it is
// loading, to the pane.
func (m *Model) clipPreview() {
	_, m.previewClipW, m.previewClipH = m.layout()
}

// buildPreview produces the default preview text for an entry: a metadata
// header followed by a directory listing or a file's head.
func (m Model) buildPreview(e core.Entry, _, height int) string {
	var b strings.Builder

	name := e.Name
	if e.IsDir {
		name += "/"
	}
	fmt.Fprintf(&b, "%s\n%s  %s\n\n", name, e.Mode.String(), FormatSize(e.Size))

	if e.IsDir {
		raw, err := m.fsys.ReadDir(e.Path)
		if err != nil {
			fmt.Fprintf(&b, "(cannot read: %v)", err)
			return b.String()
		}
		children := core.BuildEntries(m.fsys, e.Path, raw, m.options.ShowHidden, nil, nil)
		limit := max(height-3, 1)
		for i, ce := range children {
			if i >= limit {
				fmt.Fprintf(&b, "… +%d more", len(children)-i)
				break
			}
			cn := ce.Name
			if ce.IsDir {
				cn += "/"
			}
			b.WriteString(cn)
			b.WriteString("\n")
		}
		return b.String()
	}

	f, err := m.fsys.Open(e.Path)
	if err != nil {
		fmt.Fprintf(&b, "(cannot preview: %v)", err)
		return b.String()
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, previewMaxBytes))
	if err != nil {
		fmt.Fprintf(&b, "(cannot preview: %v)", err)
		return b.String()
	}
	if isBinary(data) {
		b.WriteString("(binary file)")
		return b.String()
	}
	b.Write(data)
	return b.String()
}

// isBinary reports whether data looks like a binary file. A NUL byte is a
// strong, truncation-safe signal (unlike a UTF-8 validity check, which a byte
// cap could split mid-rune).
func isBinary(data []byte) bool {
	return bytes.IndexByte(data, 0) != -1
}

// clipLines splits text into at most height lines, expands tabs, and clips each
// line to width cells. Clipping measures display width, so escape sequences
// cost nothing and are never cut, and wide runes count as two cells.
func clipLines(text string, width, height int) []string {
	expanded := strings.ReplaceAll(text, "\t", "    ")
	raw := strings.Split(strings.TrimRight(expanded, "\n"), "\n")
	lines := make([]string, 0, height)
	for _, ln := range raw {
		if len(lines) >= height {
			break
		}
		lines = append(lines, ansi.Truncate(ln, width, "…"))
	}
	return lines
}
