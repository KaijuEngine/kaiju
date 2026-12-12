package project

import (
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestVirtualizedGeometryProjectDefaults(t *testing.T) {
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	if err := fs.Mkdir(pfs.DatabaseFolder, 0755); err != nil {
		t.Fatal(err)
	}
	var settings Settings
	for _, tc := range []struct {
		json    string
		enabled bool
	}{
		{`{}`, true},
		{`{"VirtualizedGeometry":{"Enabled":false}}`, false},
		{`{"Name":"Existing project"}`, true},
	} {
		if err := fs.WriteFile(pfs.ProjectConfigFile, []byte(tc.json), 0644); err != nil {
			t.Fatal(err)
		}
		want := vg.DefaultSettings()
		want.Enabled = tc.enabled
		// Settings.load also writes the migrated project back to disk.
		for range 2 {
			if err := settings.load(&fs); err != nil {
				t.Fatal(err)
			}
			if got := settings.VirtualizedGeometry; got != want {
				t.Errorf("loaded %s as %+v, want %+v", tc.json, got, want)
			}
		}
	}
}
