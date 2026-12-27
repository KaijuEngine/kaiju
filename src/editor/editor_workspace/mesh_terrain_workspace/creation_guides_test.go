package mesh_terrain_workspace

import (
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
	"testing"
)

func TestCreateSnapTargetsAndFrames(t *testing.T) {
	grid, err := mt.Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	var p terrainPicker
	if err = p.sync(&grid); err != nil {
		t.Fatal(err)
	}
	var lines previewLines
	op := mt.Operation{Tool: "rectangle", Size: matrix.Vec3{4, 1, 4}, Center: matrix.Vec3{4, 0, 0}, SnapBoundary: true}
	p.snapGuides(&lines, op, .1)
	if len(lines.vertices) != 0 {
		t.Fatal("drew hidden snap targets")
	}
	op.ShowSnapTargets = true
	p.snapGuides(&lines, op, .1)
	if len(p.snapLines) != 4 || len(lines.indices) != 40 || lines.vertices[0].Position != (matrix.Vec3{2, 0, -2}) {
		t.Fatalf("unexpected boundary overlay %v", p.snapLines)
	}
	for i, q := range grid.Positions {
		grid.Positions[i][1] = q.X()
	}
	if err = p.sync(&grid); err != nil || p.snapLines != nil {
		t.Fatal("stale target cache", err)
	}
	op = mt.Operation{Tool: "drawSpline", FrameWidth: 2, FrameUp: "normal"}
	var f pathFrame
	lines = previewLines{}
	origin := matrix.Vec3{0, 1, 0}
	f.add(&lines, &p, op, origin, origin.Add(matrix.Vec3{0, 0, 1}), matrix.Vec3{})
	if f.up.X() > -.7 || f.up.Y() < .7 || len(lines.indices) != 4 || matrix.Abs(lines.vertices[0].Position.Distance(lines.vertices[1].Position)-2) > matrix.Tiny {
		t.Fatal("incorrect terrain frame", f)
	}
	before := f.up
	op.FrameUp = "previous"
	f.add(&lines, &p, op, origin, origin.Add(matrix.Vec3{0, 0, 4}), matrix.Vec3{})
	if f.up.Dot(before) < .999 {
		t.Fatal("previous up lost when the target had no hit")
	}
	op.FrameUp = "world"
	f.add(&lines, &p, op, origin, origin.Add(matrix.Vec3{0, 0, 1}), matrix.Vec3{})
	if f.up != matrix.Vec3Up() {
		t.Fatal("world orientation inherited the surface slope")
	}
}
