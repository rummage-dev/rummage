package core

import (
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"
	"unicode/utf8"
)

// TestFrameStringFieldsAreTrusted enforces the sanitize invariant as a type
// rule: a Frame may carry plain strings only in fields the picker or its
// caller controls. Anything that can hold a file name, file contents or an
// error must be a SafeText, and RawANSI is the one deliberate exception.
func TestFrameStringFieldsAreTrusted(t *testing.T) {
	trusted := map[string]bool{
		"Frame.Title":   true, // the caller's option
		"Frame.Status":  true, // counters
		"Row.Size":      true, // FormatSize
		"HelpItem.Key":  true, // the caller's KeyMap
		"HelpItem.Desc": true,
		"Preview.Raw":   true, // RawANSI: custom PreviewFunc output
	}
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type)
	walk = func(typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice:
			walk(typ.Elem())
			return
		case reflect.Struct:
		default:
			return
		}
		if typ == reflect.TypeFor[SafeText]() || seen[typ] {
			return
		}
		seen[typ] = true
		for f := range typ.Fields() {
			name := typ.Name() + "." + f.Name
			elem := f.Type
			for elem.Kind() == reflect.Slice || elem.Kind() == reflect.Pointer {
				elem = elem.Elem()
			}
			if elem.Kind() == reflect.String && !trusted[name] {
				t.Errorf("%s is a %s; untrusted text must be a SafeText", name, f.Type)
			}
			if f.Name == "Raw" && elem != reflect.TypeFor[RawANSI]() {
				t.Errorf("%s is a %s, want RawANSI", name, f.Type)
			}
			walk(f.Type)
		}
	}
	walk(reflect.TypeFor[Frame]())
}

const osc = "\x1b]0;pwned\x07"

// hostileFS echoes attacker-controlled text in its breadcrumb and errors.
type hostileFS struct {
	writableFS
}

func (hostileFS) Display(p string) string { return "/" + osc + "/" + p }

func (h hostileFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if strings.HasPrefix(name, "locked") {
		return nil, &fs.PathError{Op: "open", Path: name + osc, Err: fs.ErrPermission}
	}
	return h.writableFS.ReadDir(name)
}

// assertSafe fails if s carries a control character other than keep, or bytes
// that are not valid UTF-8, or does not show the '?' of a replaced payload.
func assertSafe(t *testing.T, what string, s SafeText, keep ...rune) {
	t.Helper()
	if !utf8.ValidString(s.String()) {
		t.Errorf("%s is not valid UTF-8: %q", what, s.String())
	}
	for _, r := range s.String() {
		if unicode.IsControl(r) && !slices.Contains(keep, r) {
			t.Errorf("%s leaked %U: %q", what, r, s.String())
		}
	}
	if !strings.Contains(s.String(), "?") {
		t.Errorf("%s does not show a replaced payload: %q", what, s.String())
	}
}

func newHostile(t *testing.T, err error, preview bool) *driver {
	t.Helper()
	h := hostileFS{writableFS{testFS: newTestFS(fstest.MapFS{
		"evil" + osc + ".txt":        {Data: []byte("body " + osc + "\x9b2J\n\tend")},
		"dir" + osc + "/child" + osc: {},
		"locked/x":                   {},
		"raw\x9b\xff\u0085x":         {},
	}), err: err}}
	cfg := newConfig(h, ModeAny)
	cfg.Interactive = true
	cfg.Preview = preview
	return newDriver(t, cfg)
}

func TestFrameSanitizesUntrustedText(t *testing.T) {
	d := newHostile(t, nil, true)
	f := d.s.Frame()
	assertSafe(t, "breadcrumb", f.Breadcrumb)
	for _, r := range f.Rows {
		if r.Name.String() != "locked/" {
			assertSafe(t, "row "+r.Name.String(), r.Name)
		}
	}
	assertSafe(t, "directory preview", f.Preview.Text, '\n', '\t')

	d.press(ActDown)
	d.press(ActDown)
	assertSafe(t, "file preview", d.s.Frame().Preview.Text, '\n', '\t')

	d.press(ActSearch)
	d.typeText("evil")
	d.send(Paste{Text: osc})
	f = d.s.Frame()
	assertSafe(t, "search", f.Search)
	d.edit(EditBackspace)
	f = d.s.Frame()
	if len(f.Rows) == 0 || f.Rows[0].Match == nil {
		t.Fatalf("expected a highlighted match, rows %+v", f.Rows)
	}
	assertSafe(t, "highlighted row", f.Rows[0].Name)
	d.edit(EditEnter)

	d.press(ActDelete)
	f = d.s.Frame()
	if f.Input != InputDelete {
		t.Fatal("expected the delete prompt")
	}
	assertSafe(t, "delete prompt", f.InputText)
	fx := d.apply(Key{Text: "y"})
	assertSafe(t, "Deleted message", d.s.Frame().Message)
	d.run(fx)

	for _, a := range []Action{ActNewFile, ActNewFolder} {
		d.press(a)
		d.send(Paste{Text: "x" + osc})
		assertSafe(t, "new entry input", d.s.Frame().InputText)
		d.edit(EditEscape)
	}

	d.press(ActHome)
	d.press(ActDown)
	if d.cursorName() != "locked/" {
		t.Fatalf("cursor on %q, want locked/", d.cursorName())
	}
	f = d.s.Frame()
	if !strings.Contains(f.Preview.Text.String(), "cannot read") {
		t.Fatalf("expected a preview read error: %q", f.Preview.Text.String())
	}
	assertSafe(t, "preview read error", f.Preview.Text, '\n', '\t')
	d.press(ActNavigate)
	assertSafe(t, "error banner", d.s.Frame().Error)
}

func TestFrameSanitizesWriteErrors(t *testing.T) {
	err := &fs.PathError{Op: "write", Path: "evil" + osc, Err: errors.New("denied")}
	d := newHostile(t, err, false)
	d.press(ActDelete)
	d.send(Key{Text: "y"})
	assertSafe(t, "delete error", d.s.Frame().Message)

	d.press(ActNewFile)
	d.typeText("x")
	d.edit(EditEnter)
	assertSafe(t, "create error", d.s.Frame().Message)
}

func TestMatchRunes(t *testing.T) {
	cases := []struct {
		name    string
		offsets []int
		want    []int
	}{
		{"alpha.go", []int{0, 6, 7}, []int{0, 6, 7}},
		{"café.txt", []int{0, 5}, []int{0, 4}},
		{"a\u0085bc", []int{3, 4}, []int{2, 3}},
		{"x", nil, nil},
	}
	for _, tc := range cases {
		if got := MatchRunes(tc.name, tc.offsets); !slices.Equal(got, tc.want) {
			t.Errorf("MatchRunes(%q, %v) = %v, want %v", tc.name, tc.offsets, got, tc.want)
		}
	}
}

func TestWrapHelp(t *testing.T) {
	items := []HelpItem{{Key: "a", Desc: "1"}, {Key: "b", Desc: "2"}, {Key: "c", Desc: "3"}}
	width := func(HelpItem) int { return 4 }
	cases := []struct {
		width int
		want  int
	}{
		{100, 1}, {18, 1}, {17, 2}, {11, 2}, {10, 3}, {1, 3}, {0, 1},
	}
	for _, tc := range cases {
		lines := WrapHelp(items, tc.width, width, 3)
		if len(lines) != tc.want {
			t.Errorf("WrapHelp at width %d: %d lines, want %d", tc.width, len(lines), tc.want)
		}
		var flat []HelpItem
		for _, l := range lines {
			flat = append(flat, l...)
		}
		if !slices.Equal(flat, items) {
			t.Errorf("WrapHelp at width %d reordered or dropped items: %v", tc.width, lines)
		}
	}
}

func TestFrameHelpFollowsConfig(t *testing.T) {
	keysOf := func(cfg Config) string {
		var keys []string
		s := New(cfg)
		for _, line := range s.Frame().Help {
			for _, it := range line {
				keys = append(keys, it.Key)
			}
		}
		return strings.Join(keys, " ")
	}
	fsys := newTestFS(fstest.MapFS{})
	cases := []struct {
		mode        Mode
		interactive bool
		hidden      bool
		want        string
	}{
		{ModeFile, false, false, "enter left / . q"},
		{ModeFolder, true, false, "enter right s left / . n/N d q"},
		{ModeAny, true, true, "enter space s left / n N d q"},
		{ModeMultiple, false, false, "space ctrl+a right enter left / . q"},
	}
	for _, tc := range cases {
		cfg := newConfig(fsys, tc.mode)
		cfg.Interactive = tc.interactive
		cfg.ShowHidden = tc.hidden
		if got := keysOf(cfg); got != tc.want {
			t.Errorf("mode %d interactive %v hidden %v: help keys %q, want %q", tc.mode, tc.interactive, tc.hidden, got, tc.want)
		}
	}
}
