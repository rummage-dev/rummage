package finder

import (
	"fmt"

	"github.com/rummage-dev/rummage/internal/core"
)

// frame describes what the view shows for the model's current state.
func (m Model) frame() core.Frame {
	f := core.Frame{
		Width:      m.width,
		Height:     m.height,
		Title:      m.options.Title,
		Breadcrumb: core.Sanitize(m.fsys.Display(m.dir)),
		SelectHint: m.options.Mode == ModeFolder || m.options.Mode == ModeAny,
	}
	if m.err != nil {
		// Filesystem errors embed the path (os.ReadDir returns *PathError), so
		// the banner renders a file name and is sanitized like one.
		f.Error = core.Sanitize(fmt.Sprintf("Error: %v", m.err))
		return f
	}

	listW, prevW, prevH := m.layout()
	visible := m.visibleRows()
	f.ListWidth = listW
	f.Multi = m.options.Mode == ModeMultiple
	f.Empty = len(m.entries) == 0

	end := min(m.offset+visible, len(m.entries))
	for i := m.offset; i < end; i++ {
		e := m.entries[i]
		_, selected := m.selected[e.Path]
		row := core.Row{
			Name:     core.Sanitize(e.Name),
			Dir:      e.IsDir,
			Hidden:   e.IsHidden,
			Cursor:   i == m.cursor,
			Selected: selected,
		}
		if e.IsDir {
			row.Name = core.Sanitize(e.Name + "/")
		} else {
			row.Size = FormatSize(e.Size)
		}
		if m.searching && !selected {
			row.Match = core.MatchRunes(e.Name, m.matchIdx[e.Path])
		}
		f.Rows = append(f.Rows, row)
	}

	if prevW > 0 && prevH > 0 {
		text, raw := m.previewText, m.previewRaw
		if m.previewLoading {
			text, raw = core.Sanitize(previewPlaceholder), ""
		}
		f.Preview = &core.Preview{
			Width:      prevW,
			Height:     prevH,
			Text:       text,
			Raw:        raw,
			ClipWidth:  m.previewClipW,
			ClipHeight: m.previewClipH,
		}
	}

	if len(m.entries) > visible {
		f.Status = append(f.Status, fmt.Sprintf("%d/%d", m.cursor+1, len(m.entries)))
	}
	if m.options.Mode == ModeMultiple && len(m.selected) > 0 {
		f.Status = append(f.Status, fmt.Sprintf("%d selected", len(m.selected)))
	}

	if m.searching {
		f.Searching = true
		f.Search = core.Sanitize(m.searchTerm)
	}
	switch m.inputMode {
	case inputNewFile:
		f.Input = core.InputNewFile
		f.InputText = core.Sanitize(m.inputText)
	case inputNewFolder:
		f.Input = core.InputNewFolder
		f.InputText = core.Sanitize(m.inputText)
	case inputConfirmDelete:
		if m.cursor >= 0 && m.cursor < len(m.entries) {
			f.Input = core.InputDelete
			name := m.entries[m.cursor].Name
			if m.entries[m.cursor].IsDir {
				name += "/"
			}
			f.InputText = core.Sanitize(name)
		}
	}
	f.Message = core.Sanitize(m.statusMsg)
	f.Help = m.helpLines()
	return f
}
