package core

import (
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
