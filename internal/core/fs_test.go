package core

import (
	"io/fs"
	"path"
	"testing/fstest"
)

// testFS is a FileSystem over a MapFS in slash-separated, root-relative paths.
type testFS struct {
	fstest.MapFS
}

func newTestFS(m fstest.MapFS) testFS { return testFS{MapFS: m} }

func (testFS) Parent(p string) string       { return path.Dir(p) }
func (testFS) Base(p string) string         { return path.Base(p) }
func (testFS) Join(dir, name string) string { return path.Join(dir, name) }
func (testFS) Display(p string) string      { return "/" + p }
func (testFS) Root() string                 { return "." }

// writableFS is a testFS that applies writes to its MapFS, or fails them all
// with err.
type writableFS struct {
	testFS
	err error
}

func (w writableFS) CreateFile(dir, name string) error {
	if w.err != nil {
		return w.err
	}
	w.MapFS[path.Join(dir, name)] = &fstest.MapFile{}
	return nil
}

func (w writableFS) CreateDir(dir, name string) error {
	if w.err != nil {
		return w.err
	}
	w.MapFS[path.Join(dir, name)] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
	return nil
}

func (w writableFS) Remove(p string) error {
	if w.err != nil {
		return w.err
	}
	for name := range w.MapFS {
		if name == p || len(name) > len(p) && name[:len(p)+1] == p+"/" {
			delete(w.MapFS, name)
		}
	}
	return nil
}
