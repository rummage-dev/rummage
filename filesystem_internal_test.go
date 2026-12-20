package finder

import (
	"runtime"
	"testing"
)

func TestIsFilesystemRoot(t *testing.T) {
	cases := map[string]bool{
		"/":          true,
		"/home":      false,
		"/home/user": false,
		`/\`:         false,
	}
	if runtime.GOOS == "windows" {
		cases = map[string]bool{
			`C:\`:                 true,
			`d:\`:                 true,
			`C:\Users`:            false,
			`\\server\share`:      true,
			`\\server\share\`:     true,
			`\\server\share\dir`:  false,
			`\\?\C:\`:             true,
			`\\?\C:\Windows`:      false,
			`\\?\UNC\srv\share\`:  true,
			`\\?\UNC\srv\share\x`: false,
		}
	}
	for p, want := range cases {
		if got := isFilesystemRoot(p); got != want {
			t.Errorf("isFilesystemRoot(%q) = %v, want %v", p, got, want)
		}
	}
}
