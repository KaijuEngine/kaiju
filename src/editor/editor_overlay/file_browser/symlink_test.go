package file_browser

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestReadFolderSymlinks(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Project")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "asset.bin"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	link := func(name, target string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			if runtime.GOOS == "windows" && os.IsPermission(err) {
				t.Skipf("creating symlinks requires Developer Mode or permission: %v", err)
			}
			t.Fatal(err)
		}
	}
	link("Alias", "Project")
	link("Chain", filepath.Join(root, "Alias"))
	link("Texture.png", filepath.Join("Alias", "asset.bin"))
	link("Missing.png", "missing")
	link("Loop.png", "Loop.png")
	for _, config := range []Config{{OnlyFolders: true}, {OnlyFiles: true, ExtFilter: []string{".png"}}, {}} {
		got, err := config.readFolder(root)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"Alias", "Chain", "Project"}
		if !config.OnlyFolders {
			want = append(want, "Texture.png")
		}
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i, name := range want {
			item := got[i]
			if item.name != name || item.symlink != (name != "Project") || item.dir != (name != "Texture.png") {
				t.Fatalf("unexpected classification for %s: %+v", name, item)
			}
		}
	}
	files := Config{OnlyFiles: true, ExtFilter: []string{".bin"}}
	got, err := files.readFolder(root)
	if err != nil || len(got) != 3 {
		t.Fatalf("filter must use the link name: %v, %v", got, err)
	}
	got, err = files.readFolder(filepath.Join(root, "Chain"))
	if err != nil || len(got) != 1 || got[0].name != "asset.bin" || got[0].symlink {
		t.Fatalf("reading through a directory link: %v, %v", got, err)
	}
}
