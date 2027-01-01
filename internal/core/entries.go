package core

import (
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Entry is a file or directory in a listing. It has the same fields as the
// public finder.FileEntry, so the two convert to each other directly.
type Entry struct {
	Name     string
	Path     string
	IsDir    bool
	IsHidden bool
	Size     int64
	Mode     fs.FileMode
}

// FileSystem is the backend the picker reads from and navigates. Its method
// set matches the public finder.FileSystem, so every finder.FileSystem is one.
type FileSystem interface {
	Open(name string) (fs.File, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	Parent(path string) string
	Base(path string) string
	Join(dir, name string) string
	Display(path string) string
	Root() string
}

// WritableFileSystem matches the public finder.WritableFileSystem.
type WritableFileSystem interface {
	FileSystem
	CreateFile(dir, name string) error
	CreateDir(dir, name string) error
	Remove(path string) error
}

// BuildEntries turns raw directory entries into sorted Entry values, applying
// the hidden-file, glob, and extension filters. Paths are produced via the
// filesystem's Join so the result is correct for any backend. Directories sort
// before files; each group is sorted case-insensitively by name.
func BuildEntries(fsys FileSystem, dir string, des []fs.DirEntry, showHidden bool, filters, extensions []string) []Entry {
	var result []Entry
	for _, e := range des {
		name := e.Name()

		if !showHidden && isHidden(name) {
			continue
		}

		info, err := e.Info()
		if err != nil {
			continue
		}

		entry := Entry{
			Name:     name,
			Path:     fsys.Join(dir, name),
			IsDir:    e.IsDir(),
			IsHidden: isHidden(name),
			Size:     info.Size(),
			Mode:     info.Mode(),
		}

		if !entry.IsDir && !passesFilters(name, filters, extensions) {
			continue
		}

		result = append(result, entry)
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].IsDir != result[j].IsDir {
			return result[i].IsDir
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})

	return result
}

// isHidden checks whether a file name represents a hidden file.
func isHidden(name string) bool {
	return strings.HasPrefix(name, ".")
}

// matchesAnyFilter checks if the file name matches at least one glob pattern.
func matchesAnyFilter(name string, filters []string) bool {
	for _, pattern := range filters {
		matched, err := filepath.Match(pattern, name)
		if err == nil && matched {
			return true
		}
	}
	return false
}

// matchesAnyExtension reports whether the file name carries one of the given
// extensions, compared case-insensitively. Extensions are expected in
// normalized lowercase leading-dot form (see finder.WithExtensions).
func matchesAnyExtension(name string, extensions []string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return slices.Contains(extensions, ext)
}

// passesFilters reports whether a file name should be visible given the glob
// filters and extension restrictions. With neither set, every file passes;
// otherwise the file must match at least one filter or extension.
func passesFilters(name string, filters, extensions []string) bool {
	if len(filters) == 0 && len(extensions) == 0 {
		return true
	}
	return matchesAnyFilter(name, filters) || matchesAnyExtension(name, extensions)
}

// FormatSize returns a human-readable file size string.
func FormatSize(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)
	switch {
	case bytes >= GB:
		return formatFloat(float64(bytes)/float64(GB)) + " GB"
	case bytes >= MB:
		return formatFloat(float64(bytes)/float64(MB)) + " MB"
	case bytes >= KB:
		return formatFloat(float64(bytes)/float64(KB)) + " KB"
	default:
		return formatInt(bytes) + " B"
	}
}

func formatFloat(f float64) string {
	return strings.TrimRight(strings.TrimRight(stringFromFloat(f), "0"), ".")
}

func stringFromFloat(f float64) string {
	whole := int64(f)
	frac := int64((f - float64(whole)) * 10)
	if frac < 0 {
		frac = -frac
	}
	return formatInt(whole) + "." + formatInt(frac)
}

func formatInt(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// Gone returns the paths that no longer exist, for the WriteDone of a failed
// Remove. A path is gone when its nearest ancestor that can be listed lacks it,
// or lacks the directory leading to it. Anything less certain is not reported,
// since an error from a custom FileSystem need not say that a path is missing.
func Gone(fsys FileSystem, paths []string) []string {
	readable := make(map[string]bool)
	listed := make(map[string]bool)
	var gone []string
	for _, p := range paths {
		child := p
		for range maxPathDepth {
			dir := fsys.Parent(child)
			if dir == child {
				break
			}
			if _, seen := readable[dir]; !seen {
				des, err := fsys.ReadDir(dir)
				readable[dir] = err == nil
				for _, de := range des {
					listed[fsys.Join(dir, de.Name())] = true
				}
			}
			if readable[dir] {
				if !listed[child] {
					gone = append(gone, p)
				}
				break
			}
			child = dir
		}
	}
	return gone
}

// LoadDir performs a ReadDir effect.
func LoadDir(fsys FileSystem, r ReadDir) DirRead {
	raw, err := fsys.ReadDir(r.Dir)
	if err != nil {
		return DirRead{Dir: r.Dir, Seq: r.Seq, Err: err}
	}
	return DirRead{Dir: r.Dir, Seq: r.Seq, Entries: BuildEntries(fsys, r.Dir, raw, r.ShowHidden, r.Filters, r.Extensions)}
}
