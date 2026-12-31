package finder

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rummage-dev/rummage/internal/core"
)

// loadPreview returns the command that builds a preview off the event loop,
// delivered to Update as a core.PreviewLoaded.
func (m Model) loadPreview(p core.LoadPreview) tea.Cmd {
	fsys, fn := m.fsys, m.previewFunc
	return func() tea.Msg {
		ev := core.PreviewLoaded{Path: p.Entry.Path, Seq: p.Seq}
		if fn != nil {
			// A custom PreviewFunc is trusted caller code and may emit its own
			// ANSI styling, so its output is deliberately not sanitized.
			ev.Raw = core.RawANSI(fn(FileEntry(p.Entry), p.Width, p.Height))
		} else {
			ev.Text, ev.Children = core.BuildPreview(fsys, p.Entry, p.Height, p.ShowHidden)
		}
		return ev
	}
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
