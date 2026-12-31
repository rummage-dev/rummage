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
	// children is the number of entries in the directory text lists.
	children int
	// w and h are the pane size the latest load was built for.
	w, h    int
	loading bool
}

// layout returns the content width of the file list, and the content width and
// height of the preview pane. When the preview is disabled or the terminal is
// too narrow, prevW and prevH are zero and listW spans the full width.
func (s *State) layout() (listW, prevW, prevH int) {
	if !s.cfg.Preview || s.width < previewMinTotalWidth {
		return s.width, 0, 0
	}
	prevW = max(s.width*2/5, previewMinPaneWidth)
	if s.width-prevW-s.cfg.PreviewFrame < listMinWidth {
		prevW = s.width - s.cfg.PreviewFrame - listMinWidth
	}
	if prevW < previewMinPaneWidth {
		return s.width, 0, 0
	}
	return s.width - prevW - s.cfg.PreviewFrame, prevW, s.visibleRows()
}

// loadPreview shows the placeholder for the highlighted entry and asks for its
// preview. It is called whenever the selection or directory changes.
func (s *State) loadPreview() *LoadPreview {
	p := &s.preview
	p.seq++
	p.path = ""
	p.text = SafeText{}
	p.raw = ""
	p.children = 0
	p.loading = false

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
	return &LoadPreview{Entry: e, Seq: p.seq, Width: prevW, Height: prevH, ShowHidden: s.showHidden}
}

// resizePreview keeps the cached preview, which Frame fits to the pane, when
// the pane shrinks or keeps its size. It reloads when the pane grows beyond the
// size the preview was built for, showing the cached one meanwhile, or when the
// cache does not belong to the highlighted entry, e.g. when the pane first
// becomes visible.
func (s *State) resizePreview() Effects {
	_, prevW, prevH := s.layout()
	p := &s.preview
	if p.path == "" || p.path != s.currentPath() {
		return Effects{Preview: s.loadPreview()}
	}
	if prevW > p.w || prevH > p.h {
		old := *p
		fx := Effects{Preview: s.loadPreview()}
		p.text, p.raw, p.children, p.loading = old.text, old.raw, old.children, old.loading
		return fx
	}
	return Effects{}
}

// previewHeaderRows is the height of the metadata header of a built-in preview.
const previewHeaderRows = 3

func moreChildren(n int) string {
	return fmt.Sprintf("… +%d more", n)
}

// fitListing cuts the preview of a directory with the given number of children
// to height rows, the last one counting the children it leaves out.
func fitListing(text SafeText, children, height int) SafeText {
	lines := strings.Split(strings.TrimSuffix(text.String(), "\n"), "\n")
	shown := height - previewHeaderRows - 1
	if children == 0 || shown < 0 || len(lines) <= height {
		return text
	}
	lines = append(lines[:height-1], moreChildren(children-shown))
	return Sanitize(strings.Join(lines, "\n"), '\n', '\t')
}

// BuildPreview produces the built-in preview of an entry, sanitized but keeping
// '\n' and '\t': a metadata header followed by a directory listing or a
// file's head. For a listing it also returns the number of children.
func BuildPreview(fsys FileSystem, e Entry, height int, showHidden bool) (SafeText, int) {
	text, children := buildPreview(fsys, e, height, showHidden)
	return Sanitize(text, '\n', '\t'), children
}

func buildPreview(fsys FileSystem, e Entry, height int, showHidden bool) (string, int) {
	var b strings.Builder

	name := Sanitize(e.Name).String()
	if e.IsDir {
		name += "/"
	}
	fmt.Fprintf(&b, "%s\n%s  %s\n\n", name, e.Mode.String(), FormatSize(e.Size))

	if e.IsDir {
		limit := height - previewHeaderRows
		if limit <= 0 {
			return b.String(), 0
		}
		raw, err := fsys.ReadDir(e.Path)
		if err != nil {
			fmt.Fprintf(&b, "(cannot read: %v)", err)
			return b.String(), 0
		}
		children := BuildEntries(fsys, e.Path, raw, showHidden, nil, nil)
		if len(children) > limit {
			limit-- // reserve the last row for the remaining count
		}
		for i, ce := range children {
			if i >= limit {
				b.WriteString(moreChildren(len(children) - i))
				break
			}
			cn := Sanitize(ce.Name).String()
			if ce.IsDir {
				cn += "/"
			}
			b.WriteString(cn)
			b.WriteString("\n")
		}
		return b.String(), len(children)
	}

	f, err := fsys.Open(e.Path)
	if err != nil {
		fmt.Fprintf(&b, "(cannot preview: %v)", err)
		return b.String(), 0
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, previewMaxBytes))
	if err != nil {
		fmt.Fprintf(&b, "(cannot preview: %v)", err)
		return b.String(), 0
	}
	if isBinary(data) {
		b.WriteString("(binary file)")
		return b.String(), 0
	}
	b.Write(data)
	return b.String(), 0
}

// isBinary reports whether data looks like a binary file. A NUL byte is a
// strong, truncation-safe signal (unlike a UTF-8 validity check, which a byte
// cap could split mid-rune).
func isBinary(data []byte) bool {
	return bytes.IndexByte(data, 0) != -1
}
