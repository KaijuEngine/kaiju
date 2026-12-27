package publish

import (
	"fmt"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestTerrainFoliageRVTPublishing(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	newAsset := func(name string) string {
		res, err := d.SaveRVT(t.Context(), authoring.RVTSource{Path: "Content/" + name + ".rvt", Settings: vt.DefaultAsset()})
		if err != nil {
			t.Fatal(err)
		}
		return res["id"].(string)
	}
	a, b := newAsset("Forest"), newAsset("Leaf")
	m, err := mt.Grid(4, 4, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Woods", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.RuntimeVirtualTexture = a
	s.Doc.Foliage = []mt.Foliage{{Name: "Moss", Mesh: "plane", RuntimeVirtualTexture: b, AdditionalVirtualTextures: [3]string{a}, MainPass: "from-volume", SkipMips: 1, MinCoverage: 3, SortPriority: 15}}
	if err := s.EditFoliage(0, mt.FoliageEdit{Action: "single"}); err != nil {
		t.Fatal(err)
	}
	publish := func() {
		t.Helper()
		if _, err := Publish(d, &s.Doc); err != nil {
			t.Fatal(err)
		}
		if len(d.Stage.Entities) != 3 {
			t.Fatal("expected terrain and two shared projections", len(d.Stage.Entities))
		}
	}
	plant := func() *entity {
		list := d.Stage.Entities[0].Children
		for i := range list {
			if strings.Contains(list[i].Id, "/foliage/") {
				return &list[i]
			}
		}
		return nil
	}
	check := func(priority int) {
		t.Helper()
		e := plant()
		if e == nil || len(e.DataBinding) != 1 {
			t.Fatal("missing generated writer")
		}
		w := e.DataBinding[0]
		if !generatedWriter(*e, w) || writerTargets(w) != s.Doc.Foliage[0].RVTTargets() || fmt.Sprint(w.Fields["SortPriority"]) != fmt.Sprint(priority) || w.Fields["MainPass"] != "from-volume" || fmt.Sprint(w.Fields["SkipMips"]) != "1" || fmt.Sprint(w.Fields["MinCoverage"]) != "3" {
			t.Fatalf("writer settings mismatch %+v", w.Fields)
		}
	}
	publish()
	check(15)
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d = openProject(t, root)
	check(15)
	s.Doc.Foliage[0].SortPriority = -12
	publish()
	check(-12)
	s.Doc.Foliage[0].RuntimeVirtualTexture = "missing"
	if _, err := Publish(d, &s.Doc); err == nil {
		t.Fatal("accepted missing foliage RVT")
	}
	s.Doc.Foliage[0].RuntimeVirtualTexture = ""
	s.Doc.Foliage[0].AdditionalVirtualTextures = [3]string{}
	publish()
	if e := plant(); e == nil || len(e.DataBinding) != 0 {
		t.Fatal("clearing targets must keep the plant")
	}
	s.Doc.Foliage[0].RuntimeVirtualTexture = b
	publish()
	check(-12)
	plant().DataBinding[0].Fields["Asset"] = a
	s.Doc.Foliage[0].Hidden = true
	if _, err := Publish(d, &s.Doc); err == nil {
		t.Fatal("removed artist-retargeted foliage")
	}
	plant().DataBinding[0].Fields["Asset"] = b
	publish()
	if plant() != nil {
		t.Fatal("generated writer blocked removal")
	}
}
