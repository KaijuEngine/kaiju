package filesystem

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDialogSelections(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "résumé's 2026 🐉.PNG")
	second := filepath.Join(dir, "two.txt")
	other := filepath.Join(dir, "other.png.bak")
	for _, path := range []string{first, second, other} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	newPath := filepath.Join(dir, "new.txt")
	for _, tc := range []struct {
		name  string
		mode  DialogMode
		multi bool
		paths []string
		valid bool
	}{
		{"cancel", DialogOpenFile, false, nil, true},
		{"file", DialogOpenFile, false, []string{first}, true},
		{"folder", DialogOpenFolder, false, []string{dir}, true},
		{"folder rejects file", DialogOpenFolder, false, []string{first}, false},
		{"files", DialogOpenFile, true, []string{first, second}, true},
		{"mixed", DialogOpenFileOrFolder, true, []string{dir, second}, true},
		{"file rejects folder", DialogOpenFile, true, []string{dir, first}, false},
		{"single", DialogOpenFile, false, []string{first, second}, false},
		{"unsupported extension", DialogOpenFile, true, []string{first, other}, false},
		{"missing", DialogOpenFile, false, []string{newPath}, false},
		{"save", DialogSaveFile, false, []string{newPath}, true},
		{"save folder", DialogSaveFile, false, []string{dir}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := DialogOptions{Mode: tc.mode, MultiSelect: tc.multi, StartingPath: ".", Extensions: []DialogExtension{{"", "PNG"}, {"", ".png"}, {"", ".txt"}}}
			if err := o.prepare(); err != nil {
				t.Fatal(err)
			}
			if !filepath.IsAbs(o.StartingPath) {
				t.Fatal("relative start path")
			}
			if tc.mode == DialogOpenFolder {
				if len(o.Extensions) != 0 {
					t.Fatal("folder filter")
				}
			} else if !slices.Equal(o.Extensions, []DialogExtension{{"", ".png"}, {"", ".txt"}}) {
				t.Fatal(o.Extensions)
			}
			if err := o.validate(tc.paths); (err == nil) != tc.valid {
				t.Fatalf("paths=%v err=%v", tc.paths, err)
			}
		})
	}
}

func TestDialogBadInput(t *testing.T) {
	for _, o := range []DialogOptions{{Title: "bad\x00title"}, {StartingPath: "bad\x00path"}, {FileName: "bad\x00name"}, {Extensions: []DialogExtension{{"", "*.txt;*"}}}} {
		if o.prepare() == nil {
			t.Fatalf("accepted %#v", o)
		}
	}
	if DialogAvailable(DialogOptions{Mode: DialogSaveFile, MultiSelect: true}) {
		t.Fatal("multi-save unsupported")
	}
}
