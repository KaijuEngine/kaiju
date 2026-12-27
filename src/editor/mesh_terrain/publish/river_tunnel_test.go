package publish

import (
	"reflect"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

// One vertical line intersects the river bed, tunnel ceiling and dry floor.
// Moving the water spline must never move the lower sheet or leave duplicate
// water or vegetation children behind.
func TestRiverAboveTunnel(t *testing.T) {
	d := openProject(t, newProject(t))
	s, err := mt.New("Crossing", mt.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	stream := mt.DefaultOperation("water")
	stream.Points = []matrix.Vec3{{-9, 6, 0}, {9, 6, 0}}
	stream.WaterWidth, stream.WaterDepth, stream.ReachDown = 6, 1, 1.5
	stream.WaterBank = 1
	for _, op := range []mt.Operation{
		{Tool: "box", Center: matrix.Vec3{0, 2, 0}, Size: matrix.Vec3{16, 8, 20}},
		{Tool: "boolean", Mode: "subtract", Center: matrix.Vec3{0, 2, 0}, Size: matrix.Vec3{6, 4, 24}},
		{Tool: "remesh", Mode: "tessellate", Iterations: 4},
		stream,
	} {
		if err := s.Apply(op); err != nil {
			t.Fatal(op.Tool, err)
		}
	}
	if err := s.Edit(func(doc *mt.Document) error {
		doc.GridSize = 8
		doc.Foliage = []mt.Foliage{{Name: "Dry", Mesh: "cube", Density: .3, MinHeight: 4.5, MaxHeight: 10, ExcludeMask: "Water", ExcludeWeight: .25, Seed: 17}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var previous string
	for _, z := range []matrix.Float{0, 3} {
		if z != 0 {
			for i := range stream.Points {
				stream.Points[i][2] = z
			}
			if err := s.OperationAction(3, "update", stream); err != nil {
				t.Fatal(err)
			}
		}
		for _, probe := range []struct{ origin, direction, height, wet matrix.Float }{{8, -1, 5, 1}, {2, 1, 4, 0}, {2, -1, 0, 0}} {
			hits, err := s.Mesh.Project([]matrix.Vec3{{.11, probe.origin, z + .09}}, matrix.Vec3{0, probe.direction, 0}, 10, []string{"Water"}, true)
			if err != nil || !hits[0].Hit || matrix.Abs(hits[0].Position[1]-probe.height) > .001 || matrix.Abs(hits[0].Weights["Water"]-probe.wet) > .001 {
				t.Fatalf("probe %+v at z=%g got %+v %v", probe, z, hits, err)
			}
		}
		a, err := Publish(d, &s.Doc)
		if err != nil {
			t.Fatal(err)
		}
		b, err := Publish(d, &s.Doc)
		if err != nil || !reflect.DeepEqual(a, b) || a.Sections < 2 || a.Foliage == 0 || len(a.WaterAssets) != 1 || a.WaterAssets[0] == previous || len(d.Stage.Entities[0].Children) != a.Sections+a.Foliage+1 {
			t.Fatalf("repeat publish z=%g: sections %d foliage %d water %v %v", z, a.Sections, a.Foliage, a.WaterAssets, err)
		}
		previous = a.WaterAssets[0]
	}
}
