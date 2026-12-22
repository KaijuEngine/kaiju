package project

import (
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/display"
)

func TestDisplayRoundTrip(t *testing.T) {
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	if err := fs.Mkdir("database", 0755); err != nil {
		t.Fatal(err)
	}
	p := new(Project)
	p.Settings.PreviewPresets = "Phone=9:20, Tablet=4:3"
	p.Settings.Display = display.Settings{Aspect: "16:9", Locked: true, Resolutions: "1280x720,1600x900", Restricted: true}
	for _, startup := range []string{"1280x720", "1600x900", "1280x720"} {
		p.Settings.Display.Startup = startup
		if err := p.Settings.Save(&fs); err != nil {
			t.Fatal(err)
		}
		var result Settings
		if err := result.load(&fs); err != nil {
			t.Fatal(err)
		}
		if result.Display != p.Settings.Display || result.PreviewPresets != p.Settings.PreviewPresets {
			t.Fatalf("settings lost: %+v", result.Display)
		}
	}
	p.Preview.Shared = "Phone"
	p.Preview.UI = "Tablet"
	if w, h := p.PreviewSize(&p.Preview.Stage); w != 576 || h != 1280 {
		t.Fatal(w, h)
	}
	if w, h := p.PreviewSize(&p.Preview.UI); w != 1280 || h != 960 {
		t.Fatal(w, h)
	}
	if w, h, err := SavedPreview(fs.Root, "", 960, 540); err != nil || w != 960 || h != 540 {
		t.Fatal(w, h, err)
	}
	if w, h, err := SavedPreview(fs.Root, "Phone", 960, 540); err != nil || w != 432 || h != 960 {
		t.Fatal(w, h, err)
	}
	p.Settings.PreviewPresets = "Phone=9:20"
	if w, h := p.PreviewSize(&p.Preview.UI); w != 576 || h != 1280 || p.Preview.UI != "" {
		t.Fatal("stale preset", w, h)
	}
	p.Settings.Display.Startup = "800x600"
	if err := p.Settings.Save(&fs); err == nil {
		t.Fatal("invalid settings saved")
	}
	var old Settings
	if err := old.load(&fs); err != nil || old.Display.Startup != "1280x720" {
		t.Fatal(err, old.Display)
	}
}
