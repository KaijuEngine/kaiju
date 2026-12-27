package publish

import (
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
)

func TestTerrainBuildSectionBudget(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	m, err := mt.Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Split", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Collision = true
	s.Doc.SectionTriangleLimit = 7
	if err = s.Save(d.Files.Root, ""); err != nil {
		t.Fatal(err)
	}
	out, err := Publish(d, &s.Doc)
	if err != nil || out.Sections != 5 {
		t.Fatal(err, out)
	}
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	reopened := openProject(t, root)
	n := 0
	for _, child := range reopened.Stage.Entities[0].Children {
		geo, err := Convert(reopened.Files, reopened.Cache, child.Mesh)
		if err != nil || len(geo.Indices) > 21 || !generatedCollider(child) {
			t.Fatal("missing split or section collision", err)
		}
		n += len(geo.Indices)
	}
	if n != len(m.Indices) {
		t.Fatal("lost input faces")
	}
	s.Doc.SectionTriangleLimit = 0
	out, err = Publish(reopened, &s.Doc)
	if err != nil || out.Sections != 1 || len(reopened.Stage.Entities[0].Children) != 1 {
		t.Fatal("stale split remained", err, out)
	}
}
