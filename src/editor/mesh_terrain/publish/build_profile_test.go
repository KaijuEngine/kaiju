package publish

import (
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
	"testing"
)

func TestBuildProfileRoundTrip(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	m, err := mt.Grid(2, 2, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	weights := make([]matrix.Float, len(m.Positions))
	for i := range weights {
		weights[i] = .25
	}
	m.Weights = map[string][]matrix.Float{"ice": weights}
	s, err := mt.New("Build", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.OutputChannels = "ice,,ice"
	s.Doc.GridSize = 2
	s.Doc.Collision = true
	if err := s.EditBuildProfile("add", "Desktop"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(d.Files.Root, ""); err != nil {
		t.Fatal(err)
	}
	s, err = mt.Open(d.Files.Root, s.Path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Doc.Profiles) != 1 || !s.Doc.Profiles[0].Collision {
		t.Fatal(s.Doc.Profiles)
	}
	res, err := Publish(d, &s.Doc)
	if err != nil || res.Sections != 4 {
		t.Fatal(res, err)
	}
	for _, id := range res.Assets {
		out, err := Convert(d.Files, d.Cache, id)
		if err != nil || len(out.Colors) == 0 || out.Colors[0] != (matrix.Color{.25, 1, .25, 1}) {
			t.Fatal(err, out.Colors)
		}
	}
	if len(s.Mesh.Colors) != 0 || len(s.Mesh.Weights["ice"]) == 0 {
		t.Fatal("compilation modified source")
	}
}
