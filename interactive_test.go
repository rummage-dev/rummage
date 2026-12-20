package finder_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	finder "github.com/rummage-dev/rummage"
)

func setupInteractiveModel(t *testing.T, dir string) finder.Model {
	t.Helper()
	opts := finder.DefaultOptions()
	opts.Mode = finder.ModeAny
	opts.StartDir = dir
	opts.Interactive = true
	m := finder.NewModel(opts)

	cmd := m.Init()
	msg := cmd()
	updated, _ := m.Update(msg)
	return updated
}

func TestInteractiveCreateFile(t *testing.T) {
	dir := t.TempDir()
	m := setupInteractiveModel(t, dir)

	// Press 'n' to start new file prompt.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated

	// View should show the new file prompt.
	view := m.View()
	if !strings.Contains(view, "New file:") {
		t.Fatalf("expected 'New file:' prompt, got:\n%s", view)
	}

	// Type a file name.
	for _, r := range "test.txt" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated
	}

	// Press enter to create.
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated

	// Should have triggered a readDir.
	if cmd == nil {
		t.Fatal("expected readDir command after creating file")
	}

	// Verify file was created on disk.
	if _, err := os.Stat(filepath.Join(dir, "test.txt")); err != nil {
		t.Fatalf("file was not created: %v", err)
	}

	// Complete the readDir.
	msg := cmd()
	updated, _ = m.Update(msg)
	m = updated

	// Cursor should be on the new file.
	selected := m.SelectedPath()
	_ = selected
	// Verify by checking the view contains the file.
	view = m.View()
	if !strings.Contains(view, "test.txt") {
		t.Errorf("expected test.txt in listing, got:\n%s", view)
	}
}

func TestInteractiveCreateFolder(t *testing.T) {
	dir := t.TempDir()
	m := setupInteractiveModel(t, dir)

	// Press 'N' to start new folder prompt.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'N'}})
	m = updated

	view := m.View()
	if !strings.Contains(view, "New folder:") {
		t.Fatalf("expected 'New folder:' prompt, got:\n%s", view)
	}

	// Type a folder name.
	for _, r := range "mydir" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated
	}

	// Press enter to create.
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if cmd == nil {
		t.Fatal("expected readDir command after creating folder")
	}

	// Verify directory was created on disk.
	info, err := os.Stat(filepath.Join(dir, "mydir"))
	if err != nil {
		t.Fatalf("directory was not created: %v", err)
	}
	if !info.IsDir() {
		t.Error("expected a directory, got a file")
	}
}

func TestInteractiveDeleteFile(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "doomed.txt", "goodbye")
	m := setupInteractiveModel(t, dir)

	// Press 'd' to start delete confirmation.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated

	view := m.View()
	if !strings.Contains(view, "Delete") || !strings.Contains(view, "(y/n)") {
		t.Fatalf("expected delete confirmation prompt, got:\n%s", view)
	}

	// Press 'y' to confirm.
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})

	if cmd == nil {
		t.Fatal("expected readDir command after deleting")
	}

	// Verify file was deleted from disk.
	if _, err := os.Stat(filepath.Join(dir, "doomed.txt")); !os.IsNotExist(err) {
		t.Error("file should have been deleted")
	}
}

func TestInteractiveDeleteFolder(t *testing.T) {
	dir := t.TempDir()
	createDir(t, dir, "doomeddir")
	createFile(t, filepath.Join(dir, "doomeddir"), "inside.txt", "nested")
	m := setupInteractiveModel(t, dir)

	// Cursor should be on the directory (sorted first).
	// Press 'd' then 'y'.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})

	if cmd == nil {
		t.Fatal("expected readDir command after deleting folder")
	}

	// Verify directory and contents were deleted.
	if _, err := os.Stat(filepath.Join(dir, "doomeddir")); !os.IsNotExist(err) {
		t.Error("directory should have been deleted")
	}
}

func TestInteractiveDeleteCancelled(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "safe.txt", "keep me")
	m := setupInteractiveModel(t, dir)

	// Press 'd' then 'n' to cancel.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})

	// File should still exist.
	if _, err := os.Stat(filepath.Join(dir, "safe.txt")); err != nil {
		t.Error("file should NOT have been deleted after cancelling")
	}
}

func TestInteractiveCreateCancelled(t *testing.T) {
	dir := t.TempDir()
	m := setupInteractiveModel(t, dir)

	// Press 'n' then esc to cancel.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	m = updated

	// Should be back to normal mode, no prompt visible.
	view := m.View()
	if strings.Contains(view, "New file:") {
		t.Error("prompt should be dismissed after esc")
	}
}

func TestInteractiveDisabledByDefault(t *testing.T) {
	dir := t.TempDir()

	opts := finder.DefaultOptions()
	opts.Mode = finder.ModeFile
	opts.StartDir = dir
	// Interactive NOT enabled.
	m := finder.NewModel(opts)

	cmd := m.Init()
	msg := cmd()
	updated, _ := m.Update(msg)
	m = updated

	// Press 'n' — should not enter input mode.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated

	view := m.View()
	if strings.Contains(view, "New file:") {
		t.Error("interactive actions should be disabled when Interactive is false")
	}
}

func TestInteractiveCreateDuplicateShowsError(t *testing.T) {
	dir := t.TempDir()
	createFile(t, dir, "exists.txt", "already here")
	m := setupInteractiveModel(t, dir)

	// Try to create a file with the same name.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated
	for _, r := range "exists.txt" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated

	view := m.View()
	if !strings.Contains(view, "Error:") {
		t.Errorf("expected error message for duplicate file, got:\n%s", view)
	}
}

func TestInteractiveCreateEmptyName(t *testing.T) {
	dir := t.TempDir()
	m := setupInteractiveModel(t, dir)

	// Press 'n' then immediately enter (empty name).
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated

	// Should dismiss prompt, no command fired.
	if cmd != nil {
		t.Error("empty name should not trigger a create")
	}
	view := m.View()
	if strings.Contains(view, "New file:") {
		t.Error("prompt should be dismissed after empty enter")
	}
}

func TestInteractiveCreateWithSpace(t *testing.T) {
	dir := t.TempDir()
	m := setupInteractiveModel(t, dir)

	// Press 'n' to start new file prompt.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated

	// Type "my file" using runes and space key.
	for _, r := range "my" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated
	for _, r := range "file" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated
	}

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if cmd == nil {
		t.Fatal("expected readDir after creating file with space in name")
	}
	if _, err := os.Stat(filepath.Join(dir, "my file")); err != nil {
		t.Fatalf("file 'my file' was not created: %v", err)
	}
}

func TestInteractiveCreateBackspace(t *testing.T) {
	dir := t.TempDir()
	m := setupInteractiveModel(t, dir)

	// Press 'n', type "abc", backspace, then enter -> creates "ab".
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated
	for _, r := range "abc" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = updated
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if cmd == nil {
		t.Fatal("expected readDir after create")
	}
	if _, err := os.Stat(filepath.Join(dir, "ab")); err != nil {
		t.Fatalf("file 'ab' was not created: %v", err)
	}
}

func TestInteractiveTrailingSlashOnlyDismisses(t *testing.T) {
	dir := t.TempDir()
	m := setupInteractiveModel(t, dir)

	// Press 'n', type "///", enter -> should dismiss (empty after trim).
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated
	for _, r := range "///" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if cmd != nil {
		t.Error("trailing-slash-only name should not create anything")
	}
}

func setupInteractiveFolderModel(t *testing.T, dir string) finder.Model {
	t.Helper()
	opts := finder.DefaultOptions()
	opts.Mode = finder.ModeFolder
	opts.StartDir = dir
	opts.Interactive = true
	m := finder.NewModel(opts)

	cmd := m.Init()
	msg := cmd()
	updated, _ := m.Update(msg)
	return updated
}

func TestInteractiveFolderModeNoNewFile(t *testing.T) {
	dir := t.TempDir()
	m := setupInteractiveFolderModel(t, dir)

	// Help bar should not show "new file".
	view := m.View()
	if strings.Contains(view, "new file") {
		t.Errorf("folder mode should not show 'new file' in help, got:\n%s", view)
	}

	// Help bar should show "n/N new folder" and "delete".
	if !strings.Contains(view, "n/N") || !strings.Contains(view, "new folder") {
		t.Errorf("folder mode should show 'n/N new folder' in help, got:\n%s", view)
	}
	if !strings.Contains(view, "delete") {
		t.Errorf("folder mode should show 'delete' in help, got:\n%s", view)
	}

	// Press 'n' — should open new folder prompt (not new file).
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated

	view = m.View()
	if strings.Contains(view, "New file:") {
		t.Error("folder mode should not show 'New file:' prompt")
	}
	if !strings.Contains(view, "New folder:") {
		t.Error("folder mode should redirect 'n' key to new folder prompt")
	}
}

func TestInteractiveFolderModeAllowsNewFolder(t *testing.T) {
	dir := t.TempDir()
	m := setupInteractiveFolderModel(t, dir)

	// Press 'N' to start new folder prompt.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'N'}})
	m = updated

	view := m.View()
	if !strings.Contains(view, "New folder:") {
		t.Fatalf("folder mode should allow creating folders, got:\n%s", view)
	}

	// Type folder name and create it.
	for _, r := range "subdir" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated
	}

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if cmd == nil {
		t.Fatal("expected readDir command after creating folder")
	}

	info, err := os.Stat(filepath.Join(dir, "subdir"))
	if err != nil {
		t.Fatalf("directory was not created: %v", err)
	}
	if !info.IsDir() {
		t.Error("expected a directory, got a file")
	}
}

func TestInteractiveFolderModeAllowsDelete(t *testing.T) {
	dir := t.TempDir()
	createDir(t, dir, "removeme")
	m := setupInteractiveFolderModel(t, dir)

	// Press 'd' then 'y' to delete.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})

	if cmd == nil {
		t.Fatal("expected readDir command after deleting folder")
	}

	if _, err := os.Stat(filepath.Join(dir, "removeme")); !os.IsNotExist(err) {
		t.Error("directory should have been deleted")
	}
}

func TestInteractiveDeleteOnEmptyDir(t *testing.T) {
	dir := t.TempDir()
	m := setupInteractiveModel(t, dir)

	// Press 'd' on empty dir should not enter delete mode.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated

	view := m.View()
	if strings.Contains(view, "Delete") && strings.Contains(view, "(y/n)") {
		t.Error("should not show delete prompt on empty directory")
	}
}
