package finder

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rummage-dev/rummage/internal/core"
)

// View renders the full picker UI as a string.
func (m Model) View() string {
	if m.quitting {
		return ""
	}
	return m.render(m.frame())
}

// render styles and lays out a frame.
func (m Model) render(f core.Frame) string {
	var b strings.Builder

	b.WriteString(m.styles.Title.Render(truncate(f.Title, f.Width)))
	b.WriteString("\n")

	displayDir := f.Breadcrumb.String()
	maxPath := f.Width - 4
	if maxPath > 0 && lipgloss.Width(displayDir) > maxPath {
		displayDir = "…" + truncateTail(displayDir, maxPath-1)
	}
	b.WriteString(m.styles.Path.Render(displayDir))
	b.WriteString("\n")

	if f.SelectHint {
		b.WriteString(m.styles.Help.Render("  press 's' to select this directory"))
		b.WriteString("\n")
	}

	if f.Error.String() != "" {
		b.WriteString(m.styles.Cursor.Render(f.Error.String()))
		b.WriteString("\n")
		return clampView(b.String(), f.Width, f.Height)
	}

	var listLines []string
	if f.Empty {
		listLines = append(listLines, m.styles.Help.Render("  (empty directory)"))
	}
	for _, r := range f.Rows {
		listLines = append(listLines, m.renderRow(r, f.ListWidth, f.Multi))
	}

	if f.Preview != nil {
		b.WriteString(m.renderSplit(listLines, f.ListWidth, f.Preview))
	} else {
		b.WriteString(strings.Join(listLines, "\n"))
	}
	b.WriteString("\n")

	if len(f.Status) > 0 {
		b.WriteString(m.styles.StatusBar.Render("  " + strings.Join(f.Status, "  •  ")))
		b.WriteString("\n")
	}

	if f.Searching {
		b.WriteString(m.styles.SearchPrompt.Render("/"))
		b.WriteString(m.styles.SearchText.Render(f.Search.String()))
		b.WriteString(m.styles.SearchPrompt.Render("_"))
		b.WriteString("\n")
	}

	switch f.Input {
	case core.InputNewFile:
		b.WriteString(m.styles.SearchPrompt.Render("  New file: "))
		b.WriteString(m.styles.SearchText.Render(f.InputText.String()))
		b.WriteString(m.styles.SearchPrompt.Render("_"))
		b.WriteString("\n")
	case core.InputNewFolder:
		b.WriteString(m.styles.SearchPrompt.Render("  New folder: "))
		b.WriteString(m.styles.SearchText.Render(f.InputText.String()))
		b.WriteString(m.styles.SearchPrompt.Render("_"))
		b.WriteString("\n")
	case core.InputDelete:
		b.WriteString(m.styles.Cursor.Render(
			fmt.Sprintf("  Delete %s? (y/n)", f.InputText.String()),
		))
		b.WriteString("\n")
	}

	if f.Message.String() != "" {
		b.WriteString(m.styles.Cursor.Render("  " + f.Message.String()))
		b.WriteString("\n")
	}

	b.WriteString(m.renderHelp(f.Help))

	return clampView(b.String(), f.Width, f.Height)
}

// clampView hard-limits the rendered view to the terminal dimensions: each line
// is truncated to the width and the whole frame to the height. This guarantees
// no line wraps and the frame never exceeds the screen — which would otherwise
// make the terminal scroll and corrupt the display on every repaint.
func clampView(s string, width, height int) string {
	if width <= 0 || height <= 0 {
		return s
	}
	return lipgloss.NewStyle().MaxWidth(width).MaxHeight(height).Render(s)
}

// truncate shortens s to fit width display cells, appending an ellipsis when
// shortened. It measures and cuts by grapheme cluster, so wide runes, emoji
// sequences and combining marks are neither split nor miscounted.
func truncate(s string, width int) string {
	if width <= 0 {
		return s
	}
	return ansi.Truncate(s, width, "…")
}

// truncateTail returns the trailing portion of s that fits within width display
// cells, appending nothing. It drops whole grapheme clusters from the left, so
// it never splits a multibyte rune or an emoji sequence. Used for the
// breadcrumb, which is truncated from the left so the deepest directory stays
// visible. ansi.TruncateLeft is not used because it keeps a wide cluster that
// straddles the cut, overshooting the width by a cell.
func truncateTail(s string, width int) string {
	if width <= 0 {
		return ""
	}
	excess := ansi.StringWidth(s) - width
	for excess > 0 && s != "" {
		cluster, w := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		s = s[len(cluster):]
		excess -= w
	}
	return s
}

// SanitizeText replaces control characters (C0, DEL and C1) and bytes that are
// not valid UTF-8 in s with '?', so untrusted text such as a file name or file
// contents cannot inject terminal escape sequences. Runes listed in keep pass
// through unchanged; a PreviewFunc returning multi-line text keeps '\n' and
// '\t'. The picker already does this for everything it renders except
// PreviewFunc output.
func SanitizeText(s string, keep ...rune) string {
	return core.Sanitize(s, keep...).String()
}

// renderSplit lays the file list and the preview pane out side by side. Both
// columns are pinned to the pane height so the body's height stays constant as
// the selection changes — otherwise the footer would jump as previews vary in
// length.
func (m Model) renderSplit(listLines []string, listW int, p *core.Preview) string {
	left := lipgloss.NewStyle().Width(listW).Height(p.Height).Render(strings.Join(listLines, "\n"))
	text := p.Text.String()
	if p.Raw != "" {
		text = string(p.Raw)
	}
	content := m.styles.Preview.Render(strings.Join(clipLines(text, p.ClipWidth, p.ClipHeight), "\n"))
	right := m.styles.PreviewBorder.Width(p.Width).Height(p.Height).Render(content)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (m Model) renderRow(r core.Row, width int, multi bool) string {
	var prefix string
	if r.Cursor {
		prefix = m.styles.Cursor.Render("> ")
	} else {
		prefix = "  "
	}

	var marker string
	markerWidth := 0
	if multi {
		markerWidth = 4
		if r.Selected {
			marker = m.styles.Selected.Render("[x] ")
		} else {
			marker = "[ ] "
		}
	}

	sizeWidth := 10
	overhead := 2 + markerWidth + 2 + sizeWidth
	maxName := max(width-overhead, 10)
	displayName := truncate(r.Name.String(), maxName)

	var baseStyle lipgloss.Style
	switch {
	case r.Selected:
		baseStyle = m.styles.Selected
	case r.Dir && r.Hidden:
		baseStyle = m.styles.HiddenDir
	case r.Dir:
		baseStyle = m.styles.Directory
	case r.Hidden:
		baseStyle = m.styles.HiddenFile
	default:
		baseStyle = m.styles.File
	}

	var name string
	if len(r.Match) > 0 {
		name = highlight(displayName, r.Match, baseStyle, m.styles.Match)
	} else {
		name = baseStyle.Render(displayName)
	}

	return prefix + marker + name + "  " + m.styles.FileSize.Render(r.Size)
}

// highlight renders s, a possibly truncated display name, with the runes at
// the ascending positions in match in the match style and the rest in the
// base style. Positions beyond the truncated name are simply never reached.
func highlight(s string, match []int, base, hl lipgloss.Style) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if len(match) > 0 && match[0] == n {
			b.WriteString(hl.Render(string(r)))
			match = match[1:]
		} else {
			b.WriteString(base.Render(string(r)))
		}
		n++
	}
	return b.String()
}

func (m Model) renderHelp(lines [][]core.HelpItem) string {
	sep := m.styles.HelpSep.Render(" | ")
	out := make([]string, len(lines))
	for i, line := range lines {
		items := make([]string, len(line))
		for j, it := range line {
			items[j] = m.renderHelpItem(it)
		}
		out[i] = strings.Join(items, sep)
	}
	return strings.Join(out, "\n")
}

func (m Model) renderHelpItem(it core.HelpItem) string {
	return m.styles.HelpKey.Render(it.Key) + " " + m.styles.HelpDesc.Render(it.Desc)
}

// helpLines builds the help bar, wrapped to the terminal width. visibleRows
// uses its length to size the file list so the view never overflows the
// terminal when the help bar wraps.
func (m Model) helpLines() [][]core.HelpItem {
	var items []core.HelpItem

	switch m.options.Mode {
	case ModeFile:
		items = append(items,
			core.HelpItem{Key: m.keys.Select.Help().Key, Desc: "open/select"},
		)
	case ModeFolder:
		items = append(items,
			core.HelpItem{Key: m.keys.Select.Help().Key, Desc: "select dir"},
			core.HelpItem{Key: m.keys.Navigate.Help().Key, Desc: "open dir"},
			core.HelpItem{Key: m.keys.SelectDir.Help().Key, Desc: "select here"},
		)
	case ModeAny:
		items = append(items,
			core.HelpItem{Key: m.keys.Select.Help().Key, Desc: "open/select"},
			core.HelpItem{Key: m.keys.Toggle.Help().Key, Desc: "select item"},
			core.HelpItem{Key: m.keys.SelectDir.Help().Key, Desc: "select here"},
		)
	case ModeMultiple:
		items = append(items,
			core.HelpItem{Key: m.keys.Toggle.Help().Key, Desc: "toggle"},
			core.HelpItem{Key: m.keys.ToggleAll.Help().Key, Desc: "toggle all"},
			core.HelpItem{Key: m.keys.Navigate.Help().Key, Desc: "open dir"},
			core.HelpItem{Key: m.keys.Select.Help().Key, Desc: "confirm"},
		)
	}

	items = append(items,
		core.HelpItem{Key: m.keys.Back.Help().Key, Desc: m.keys.Back.Help().Desc},
		core.HelpItem{Key: m.keys.Search.Help().Key, Desc: m.keys.Search.Help().Desc},
	)
	if !m.hiddenForced {
		items = append(items,
			core.HelpItem{Key: m.keys.Hidden.Help().Key, Desc: m.keys.Hidden.Help().Desc},
		)
	}

	if m.options.Interactive {
		if m.options.Mode != ModeFolder {
			items = append(items,
				core.HelpItem{Key: m.keys.NewFile.Help().Key, Desc: m.keys.NewFile.Help().Desc},
				core.HelpItem{Key: m.keys.NewFolder.Help().Key, Desc: m.keys.NewFolder.Help().Desc},
			)
		} else {
			items = append(items,
				core.HelpItem{Key: m.keys.NewFile.Help().Key + "/" + m.keys.NewFolder.Help().Key, Desc: m.keys.NewFolder.Help().Desc},
			)
		}
		items = append(items,
			core.HelpItem{Key: m.keys.Delete.Help().Key, Desc: m.keys.Delete.Help().Desc},
		)
	}

	items = append(items,
		core.HelpItem{Key: m.keys.Cancel.Help().Key, Desc: "quit"},
	)

	itemWidth := func(it core.HelpItem) int { return lipgloss.Width(m.renderHelpItem(it)) }
	return core.WrapHelp(items, m.width, itemWidth, lipgloss.Width(m.styles.HelpSep.Render(" | ")))
}
