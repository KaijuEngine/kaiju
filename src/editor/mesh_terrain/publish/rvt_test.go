package publish

import (
	"fmt"
	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	vt "kaijuengine.com/rendering/virtual_texture"
	"testing"
)

func TestRuntimeVirtualTexturePublication(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	r, err := d.SaveRVT(t.Context(), authoring.RVTSource{Path: "Content/Meadow.rvt", Settings: vt.DefaultAsset()})
	if err != nil {
		t.Fatal(err)
	}
	id := r["id"].(string)
	extra, err := d.SaveRVT(t.Context(), authoring.RVTSource{Path: "Content/Cliffs.rvt", Settings: vt.DefaultAsset()})
	if err != nil {
		t.Fatal(err)
	}
	id2 := extra["id"].(string)
	m, err := mt.Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Meadow", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.RuntimeVirtualTexture = id
	s.Doc.AdditionalVirtualTextures[0] = id2
	s.Doc.GridSize = 2
	if err = s.EditBuildProfile("add", "High"); err != nil {
		t.Fatal(err)
	}
	if err = s.Save(d.Files.Root, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = Publish(d, &s.Doc); err != nil {
		t.Fatal(err)
	}
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	d2 := openProject(t, root)
	if len(d2.Stage.Entities) != 3 {
		t.Fatalf("expected terrain and two editable volumes, got %v", len(d2.Stage.Entities))
	}
	s, err = mt.Open(d2.Files.Root, s.Path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Doc.RuntimeVirtualTexture != id || s.Doc.Profiles[0].RuntimeVirtualTexture != id {
		t.Fatal("lost RVT reference")
	}
	check := func(want bool) {
		t.Helper()
		list := d2.Stage.Entities[0].Children
		if len(list) < 2 {
			t.Fatal("missing sections")
		}
		for _, e := range list {
			found := false
			for _, b := range e.DataBinding {
				if b.RegistraionKey == response.TerrainVTKey() {
					if fmt.Sprint(b.Fields["WriterAsset2"]) != id2 {
						t.Fatalf("second target missing %v", b.Fields)
					}
					if found || b.Fields["Writer"] != true || b.Fields["Receiver"] != false || fmt.Sprint(b.Fields["Asset"]) != id {
						t.Fatal(b)
					}
					found = true
				}
			}
			if found != want {
				t.Fatal(e.Id, e.DataBinding)
			}
		}
	}
	check(true)
	if _, err = Publish(d2, &s.Doc); err != nil {
		t.Fatal(err)
	}
	check(true)
	s.Doc.RuntimeVirtualTexture = ""
	s.Doc.AdditionalVirtualTextures = [3]string{}
	if _, err = Publish(d2, &s.Doc); err != nil {
		t.Fatal(err)
	}
	check(false)
	s.Doc.RuntimeVirtualTexture = "missing"
	if _, err = Publish(d2, &s.Doc); err == nil {
		t.Fatal("accepted missing RVT")
	}
	check(false)
}
