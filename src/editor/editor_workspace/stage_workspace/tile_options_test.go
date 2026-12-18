package stage_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/authoring"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/systems/tilemap"
)

func TestTileBrushLibrary(t *testing.T) {
	root := t.TempDir()
	fs, err := pfs.New(root)
	if err != nil {
		t.Fatal(err)
	}
	saved := authoring.TileEdit{Tool: "scatter", Rotation: 90, FlipY: true, Seed: -42, Density: 70, Stamp: []tilemap.Cell{{Tile: "moss"}, {X: 1, Tile: "birch"}}}
	if err = writeBrush(&fs, "one", "Trees", &saved); err != nil {
		t.Fatal(err)
	}
	if err = writeBrush(&fs, "two", "Trees", &saved); err != nil {
		t.Fatal(err)
	}
	if err = writeBrush(&fs, "two", "Trees", nil); err != nil {
		t.Fatal(err)
	}
	fs.Close()
	opened, err := pfs.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	lib, err := readBrushes(&opened)
	if err != nil || !reflect.DeepEqual(lib["one"]["Trees"], saved) || len(lib["two"]) != 0 {
		t.Fatal(lib, err)
	}
	if err = opened.WriteFile(brushFile, []byte("bad file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = writeBrush(&opened, "two", "Trees", &saved); err == nil {
		t.Fatal("overwrote a damaged library")
	}
}
