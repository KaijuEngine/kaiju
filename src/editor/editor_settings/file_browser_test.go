package editor_settings

import (
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/platform/filesystem"
)

func useTestSettingsDirectory(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(root, "Roaming"))
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	dir, err := filesystem.GameDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(root, dir); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("settings path is outside the test directory")
	}
	return dir
}

func TestSystemFileBrowserPreference(t *testing.T) {
	dir := useTestSettingsDirectory(t)
	var settings Settings
	if err := settings.Load(); err != nil {
		t.Fatal(err)
	}
	if settings.UseSystemFileBrowser {
		t.Fatal("new users should default to Kaiju")
	}
	if err := os.WriteFile(filepath.Join(dir, settingsFileName), []byte(`{"ShowGrid":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	settings.UseSystemFileBrowser = true
	if err := settings.Load(); err != nil {
		t.Fatal(err)
	}
	if settings.UseSystemFileBrowser {
		t.Fatal("existing users should default to Kaiju")
	}
	for _, enabled := range []bool{true, false} {
		settings.UseSystemFileBrowser = enabled
		if err := settings.Save(); err != nil {
			t.Fatal(err)
		}
		var loaded Settings
		if err := loaded.Load(); err != nil {
			t.Fatal(err)
		}
		if loaded.UseSystemFileBrowser != enabled {
			t.Fatalf("setting did not round trip: %v", enabled)
		}
	}
}
