//go:build linux && !android

package filesystem

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLinuxDialogHelpers(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", ":1")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	o := DialogOptions{Title: "Open 'images'", StartingPath: dir, MultiSelect: true, Extensions: []DialogExtension{{"", ".jpg"}, {"", ".png"}}}
	if DialogAvailable(o) {
		t.Fatal("unexpected helper")
	}
	for _, helper := range []string{"zenity", "kdialog"} {
		if err := os.WriteFile(filepath.Join(dir, helper), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
			t.Fatal(err)
		}
		if filepath.Base(dialogHelper(o)) != helper {
			t.Fatal("wrong desktop helper")
		}
		paths, err := OpenDialogWindow(o, nil)
		if err != nil || paths != nil {
			t.Fatalf("cancel returned %v, %v", paths, err)
		}
	}
	if DialogAvailable(DialogOptions{Mode: DialogOpenFileOrFolder}) {
		t.Fatal("mixed picker should use Kaiju")
	}
	if filepath.Base(dialogHelper(DialogOptions{Mode: DialogOpenFolder, MultiSelect: true})) != "zenity" {
		t.Fatal("expected multi-folder fallback")
	}
	patterns := "*.[jJ][pP][gG] *.[pP][nN][gG]"
	args, sep := dialogArgs("kdialog", o)
	if sep != "\n" || !slices.Contains(args, patterns) || !slices.Contains(args, "--multiple") {
		t.Fatal(args)
	}
	args, sep = dialogArgs("zenity", o)
	if sep == "" || !slices.Contains(args, "--file-filter=Supported Files | "+patterns) || !slices.Contains(args, "--title="+o.Title) {
		t.Fatal(args)
	}
	o = DialogOptions{Mode: DialogSaveFile, StartingPath: dir, FileName: "new 🐉.txt"}
	args, _ = dialogArgs("zenity", o)
	if !slices.Contains(args, "--save") || !slices.Contains(args, "--filename="+filepath.Join(dir, o.FileName)) {
		t.Fatal(args)
	}
}
