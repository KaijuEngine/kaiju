package automation

import (
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestProductionPreviewReadsConvertedMesh(t *testing.T) {
	root, o := contentProject(t)
	file := filepath.Join(root, "tile.obj")
	obj := "o tile\nv 0 0 0\nv 1 0 0\nv 0 1 0\nvt 0 0\nvn 0 0 1\nf 1/1/1 2/1/1 3/1/1\n"
	if err := os.WriteFile(file, []byte(obj), 0600); err != nil {
		t.Fatal(err)
	}
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local a={source="tile.obj"}
 a.revision=kaiju.assets.plan_import(a).revision
 kaiju.assets.import(a)`)
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	cc, err := d.Cache.Resolve("Content/tile.obj")
	if err != nil {
		t.Fatal(err)
	}
	var preview previewAssets
	preview.setProject(d)
	data, err := preview.Read(cc.Id())
	if err != nil {
		t.Fatal(err)
	}
	set, err := kaiju_mesh.DeserializeSet(data)
	if err != nil || len(set.Meshes) != 1 || len(set.Meshes[0].Indexes) != 3 {
		t.Fatalf("expected one runtime triangle, got %d meshes, error %v", len(set.Meshes), err)
	}
	// A later preview must reject the old product if the source has changed.
	if err := os.WriteFile(filepath.Join(root, "Content", "tile.obj"), []byte(obj+"# changed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	preview.setProject(d)
	if _, err := preview.Read(cc.Id()); err == nil {
		t.Fatal("returned a stale mesh or raw OBJ after an external edit")
	}
}
