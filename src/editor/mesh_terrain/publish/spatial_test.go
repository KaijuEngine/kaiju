package publish

import (
	mt "kaijuengine.com/editor/mesh_terrain"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
	"testing"
)

func TestTerrainSpatialPhysicsPublish(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	m, err := mt.Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	m.Weights = map[string][]matrix.Float{"Rock": make([]matrix.Float, len(m.Positions))}
	for i := range m.Weights["Rock"] {
		m.Weights["Rock"][i] = .7
	}
	s, err := mt.New("Valley", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Collision = true
	s.Doc.OutputChannels = ",Rock"
	s.Doc.CollisionSurfaces = "Rock:43:0.7:0.2"
	s.Doc.StreamDistance = 30
	s.Doc.GridSize = 2
	hit, err := s.Doc.BuildProfile().CollisionSurface(&s.Mesh, 1)
	if err != nil || hit != 43 {
		t.Fatal(hit, err)
	}
	if _, err = Publish(d, &s.Doc); err != nil {
		t.Fatal(err)
	}
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	reopened := openProject(t, root)
	if len(reopened.Stage.Entities[0].Children) != 4 {
		t.Fatal("expected four cells")
	}
	for _, e := range reopened.Stage.Entities[0].Children {
		if !generatedSpatial(e) || !generatedCollider(e) {
			t.Fatal(e.DataBinding)
		}
		for _, b := range e.DataBinding {
			if b.RegistraionKey == physics.BindingKey() && b.Fields["MeshSurfaces"] != "G:43:0.7:0.2" {
				t.Fatal(b)
			}
		}
		geo, err := Convert(reopened.Files, reopened.Cache, e.Mesh)
		if err != nil || len(geo.Colors) == 0 || matrix.Abs(matrix.Float(geo.Colors[0][1])-.7) > .005 {
			t.Fatal(err, geo.Colors)
		}
	}
	s.Doc.StreamDistance, s.Doc.GridSize = 0, 0
	s.Doc.Collision = false
	if _, err = Publish(reopened, &s.Doc); err != nil {
		t.Fatal(err)
	}
	remaining := reopened.Stage.Entities[0].Children
	if len(remaining) != 1 || len(remaining[0].DataBinding) != 0 {
		t.Fatal("stale section metadata", remaining)
	}
}
