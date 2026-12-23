package file_browser

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"kaijuengine.com/platform/filesystem"
)

func TestMergeRecentFolders(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	previous := []string{"a", "b", "c", "d", "e"}
	got := mergeRecentFolders([]string{"c", "new", "./c"}, previous)
	want := []string{"c", "new", "a", "b", "d"}
	for i, name := range want {
		want[i] = filepath.Join(root, name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := mergeRecentFolders([]string{"Art", "art"}, nil); (len(got) == 1) != (runtime.GOOS == "windows") {
		t.Fatalf("unexpected case handling: %v", got)
	}
}

func TestRecentFolderSelections(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(root, "Roaming"))
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	dir, err := filesystem.GameDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(root, dir); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("history path is outside the test directory")
	}
	check := func(want ...string) {
		t.Helper()
		got, err := recentFolders(nil)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("history = %v, %v; want %v", got, err, want)
		}
	}
	check()
	var selected []string
	c := Config{OnConfirm: func(paths []string) { selected = paths }}
	folder := t.TempDir()
	file := filepath.Join(root, "sprite.png")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	paths := []string{file, folder}
	c.withRecentFolders().OnConfirm(paths)
	if !slices.Equal(selected, paths) {
		t.Fatalf("selection changed: %v", selected)
	}
	check(root, folder)
	c.OnlyFolders = true
	picker := c.withRecentFolders()
	open := func(filesystem.DialogOptions) ([]string, error) { return []string{folder}, nil }
	if err := picker.pick(c.dialogOptions(), open, func() {}); err != nil {
		t.Fatal(err)
	}
	check(folder, root)
	c.OnlyFolders, c.OnlyFiles = false, true
	picker = c.withRecentFolders()
	open = func(filesystem.DialogOptions) ([]string, error) { return []string{file, file}, nil }
	if err := picker.pick(c.dialogOptions(), open, nil); err != nil {
		t.Fatal(err)
	}
	check(root, folder)
	if _, err := recentFolders(func([]string) []string { return []string{} }); err != nil {
		t.Fatal(err)
	}
	check()
}
