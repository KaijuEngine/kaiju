package editor_workspace_registry

import (
	"encoding/json"
	"slices"
	"testing"

	"kaijuengine.com/editor/editor_settings"
)

func TestWorkspacePresets(t *testing.T) {
	var tabs []editor_settings.WorkspaceConfig
	if err := json.Unmarshal([]byte(`[{"ID":"ui","Enabled":false},{"ID":"vfx","Enabled":true},{"ID":"stage","Enabled":true},{"ID":"plugin","Enabled":true},{"ID":"content","Enabled":true},{"ID":"dialogue","Enabled":true}]`), &tabs); err != nil {
		t.Fatal(err)
	}
	if tabs[0].Hidden {
		t.Fatal("legacy rows should default to visible")
	}
	expected := map[string][]string{
		"General":      {"stage", "content", "ui", "vfx", "plugin", "dialogue"},
		"2D":           {"stage", "content", "ui", "vfx"},
		"Visual Novel": {"stage", "dialogue", "ui", "content"},
		"Pixel Art":    {"stage", "content", "ui"},
	}
	if len(PresetNames()) != len(expected) {
		t.Fatal(PresetNames())
	}
	for _, name := range PresetNames() {
		if !ApplyPreset(name, tabs) {
			t.Fatal(name)
		}
		var visible []string
		for _, row := range tabs {
			if row.Enabled == (row.ID == "ui") {
				t.Fatalf("%s changed activation of %s", name, row.ID)
			}
			if !row.Hidden {
				visible = append(visible, row.ID)
			}
		}
		if !slices.Equal(visible, expected[name]) {
			t.Errorf("%s visible = %v", name, visible)
		}
	}
	tabs[0].Hidden = true
	snapshot := slices.Clone(tabs)
	if ApplyPreset("bad", tabs) || !slices.Equal(tabs, snapshot) {
		t.Fatal("unknown preset changed layout")
	}
	data, err := json.Marshal(tabs)
	if err != nil {
		t.Fatal(err)
	}
	tabs = nil
	if err = json.Unmarshal(data, &tabs); err != nil || !slices.Equal(tabs, snapshot) {
		t.Fatalf("failed to restore customized preset %v, %v", tabs, err)
	}
}
