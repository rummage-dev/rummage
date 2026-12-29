package core

import (
	"bytes"
	"fmt"
	"io"
	"strings"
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

// previewPlaceholder fills the preview pane while its content is loading.
const previewPlaceholder = "Loading…"

// previewCache is the preview of the highlighted entry.
type previewCache struct {
	// path is the entry the cache belongs to and seq the number of its latest
	// load; a PreviewLoaded is kept only if it matches both.
	path string
	seq  uint64
	text SafeText
	raw  RawANSI
	// w and h are the pane size the latest load was built for.
	w, h    int
	loading bool
	// clipW and clipH are the size the content was last fitted to.
	clipW, clipH int
}

// layout returns the content width of the file list, and the content width and
// height of the preview pane. When the preview is disabled or the terminal is
// too narrow, prevW and prevH are zero and listW spans the full width.
func (s *State) layout() (listW, prevW, prevH int) {
	if !s.cfg.Preview || s.width < previewMinTotalWidth {
		return s.width, 0, 0
	}
	const overhead = 2 // PreviewBorder left border + left padding

	prevW = max(s.width*2/5, previewMinPaneWidth)
	if s.width-prevW-overhead < listMinWidth {
		prevW = s.width - overhead - listMinWidth
	}
	if prevW < previewMinPaneWidth {
		return s.width, 0, 0
	}
	return s.width - prevW - overhead, prevW, s.visibleRows()
}

// loadPreview shows the placeholder for the highlighted entry and asks for its
// preview. It is called whenever the selection or directory changes.
func (s *State) loadPreview() *LoadPreview {
	p := &s.preview
	p.seq++
	p.path = ""
	p.text = SafeText{}
	p.raw = ""
	p.loading = false
	p.clipW, p.clipH = 0, 0

	if !s.cfg.Preview {
		return nil
	}
	_, prevW, prevH := s.layout()
	if prevW <= 0 || prevH <= 0 {
		return nil
	}
	if s.cursor < 0 || s.cursor >= len(s.entries) {
		return nil
	}

	e := s.entries[s.cursor]
	p.path = e.Path
	p.w, p.h = prevW, prevH
	p.loading = true
	p.clipW, p.clipH = prevW, prevH
	return &LoadPreview{Entry: e, Seq: p.seq, Width: prevW, Height: prevH, ShowHidden: s.showHidden}
}

// resizePreview re-clips the cached preview to the current pane size when the
// pane shrinks or keeps its size. It reloads when the pane grows beyond the
// size the preview was built for, or when the cache does not belong to the
// highlighted entry, e.g. when the pane first becomes visible.
func (s *State) resizePreview() Effects {
	_, prevW, prevH := s.layout()
	if s.preview.path == "" || s.preview.path != s.currentPath() || prevW > s.preview.w || prevH > s.preview.h {
		return Effects{Preview: s.loadPreview()}
	}
	s.clipPreview()
	return Effects{}
}

// clipPreview fits the cached preview, or the placeholder while it is loading,
// to the pane.
func (s *State) clipPreview() {
	_, s.preview.clipW, s.preview.clipH = s.layout()
}

// BuildPreview produces the built-in preview of an entry, sanitized but keeping
// '\n' and '\t': a metadata header followed by a directory listing or a
// file's head.
func BuildPreview(fsys FileSystem, e Entry, height int, showHidden bool) SafeText {
	return Sanitize(buildPreview(fsys, e, height, showHidden), '\n', '\t')
}

func buildPreview(fsys FileSystem, e Entry, height int, showHidden bool) string {
	var b strings.Builder

	name := e.Name
	if e.IsDir {
		name += "/"
	}
	fmt.Fprintf(&b, "%s\n%s  %s\n\n", name, e.Mode.String(), FormatSize(e.Size))

	if e.IsDir {
		limit := height - 3 // rows below the metadata header
		if limit <= 0 {
			return b.String()
		}
		raw, err := fsys.ReadDir(e.Path)
		if err != nil {
			fmt.Fprintf(&b, "(cannot read: %v)", err)
			return b.String()
		}
		children := BuildEntries(fsys, e.Path, raw, showHidden, nil, nil)
		if len(children) > limit {
			limit-- // reserve the last row for the remaining count
		}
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

	f, err := fsys.Open(e.Path)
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
