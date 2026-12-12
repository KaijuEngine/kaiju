package file_browser

import (
	"errors"
	"slices"
	"testing"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/platform/filesystem"
)

type browserTestEditor struct{ settings editor_settings.Settings }

func (ed *browserTestEditor) Settings() *editor_settings.Settings { return &ed.settings }

func TestSystemPreference(t *testing.T) {
	ed := new(browserTestEditor)
	if preferSystem(ed) || preferSystem(nil) {
		t.Fatal("Kaiju should be the default")
	}
	ed.settings.UseSystemFileBrowser = true
	if !preferSystem(ed) {
		t.Fatal("setting not applied")
	}
	ed.settings.UseSystemFileBrowser = false
	if preferSystem(ed) {
		t.Fatal("stale setting")
	}
}

func TestPickerModes(t *testing.T) {
	c := Config{Title: "Import", StartingPath: "here", MultiSelect: true, ExtFilter: []string{"png", ".txt"}}
	if !c.matchesFile("A.PNG") || !c.matchesFile("b.TxT") || c.matchesFile("test.txt.bak") {
		t.Fatal("overlay filters")
	}
	o := c.dialogOptions()
	if o.Title != "Import" || o.StartingPath != "here" || !o.MultiSelect || len(o.Extensions) != 2 || o.Mode != filesystem.DialogOpenFileOrFolder {
		t.Fatal(o)
	}
	c.OnlyFiles = true
	if c.dialogOptions().Mode != filesystem.DialogOpenFile {
		t.Fatal("expected files")
	}
	c.OnlyFiles, c.OnlyFolders = false, true
	if o = c.dialogOptions(); o.Mode != filesystem.DialogOpenFolder || len(o.Extensions) > 0 {
		t.Fatal(o)
	}
}

func TestPickerCompletion(t *testing.T) {
	for _, nested := range []bool{false, true} {
		for _, result := range []string{"confirm", "cancel", "fail"} {
			var events []string
			paths := []string{"one", "two"}
			c := Config{OnCancel: func() { events = append(events, "cancel") }, OnConfirm: func(got []string) {
				if !slices.Equal(got, paths) {
					t.Fatal(got)
				}
				events = append(events, "confirm")
			}}
			var closeOverlay func()
			if nested {
				closeOverlay = func() { events = append(events, "close") }
			}
			err := c.pick(c.dialogOptions(), func(filesystem.DialogOptions) ([]string, error) {
				switch result {
				case "confirm":
					return paths, nil
				case "cancel":
					return nil, nil
				default:
					return nil, errors.New("failed")
				}
			}, closeOverlay)
			var want []string
			if result == "confirm" {
				if nested {
					want = append(want, "close")
				}
				want = append(want, "confirm")
			} else if result == "cancel" && !nested {
				want = []string{"cancel"}
			}
			if !slices.Equal(events, want) || (err != nil) != (result == "fail") {
				t.Fatalf("nested=%v %s events=%v err=%v", nested, result, events, err)
			}
		}
	}
}
