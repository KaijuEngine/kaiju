package mesh_terrain_workspace

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestTerrainFlattenLockedPlane(t *testing.T) {
	op := defaultOperation("flatten")
	start := terrainHit{point: matrix.Vec3{1, 2, 3}, normal: matrix.Vec3Up()}
	next := terrainHit{point: matrix.Vec3{2, 3, 4}, normal: matrix.Vec3Right()}
	origin := matrix.Vec3{0, 0, 7}
	op.Normal = matrix.Vec3Forward()
	op.Brush.PlaneOrigin = &origin
	stamp := stampOptions(op, next, start, matrix.Vec3Down(), false, false)
	if !stamp.Brush.SculptStamp || stamp.Center != next.point || stamp.Normal != op.Normal || stamp.Brush.PlaneOrigin == nil || *stamp.Brush.PlaneOrigin != origin {
		t.Fatal("explicit flatten plane changed while dragging")
	}
	shift := stampOptions(op, next, start, matrix.Vec3Down(), true, false)
	if shift.Tool != "smooth" || shift.Normal != next.normal {
		t.Fatal("shift smoothing inherited a locked flatten normal")
	}
}

func TestTerrainSculptViewportStamp(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "4")
	submit("opSize0", "8")
	submit("opSize2", "8")
	click("apply")
	click("tooloffset")
	submit("opRadius", "1")
	click("toolmove")
	if w.op.Strength != 1 || w.op.Falloff != .5 || w.op.Radius != 1 {
		t.Fatal("move must retain radius and use its own strength and falloff")
	}
	start := terrainHit{normal: matrix.Vec3Up(), face: 10}
	w.session.BeginStroke()
	w.view.drag = &brushDrag{session: w.session, start: start, moving: true}
	for _, amount := range []matrix.Float{1, 2, 3, 0, 1} {
		hit := start
		hit.point[1] = amount
		if err := w.view.stroke(hit, geometry.Ray{}, false, false); err != nil {
			t.Fatal(err)
		}
		if w.session.Mesh.Positions[12].Y() != amount {
			t.Fatal("drag moved away from the initial footprint")
		}
	}
	w.view.finishStroke(false)
	ops := w.session.Layer(w.session.Active).Operations
	if len(ops) != 1 || !ops[0].Brush.SculptStamp || ops[0].Delta != matrix.Vec3Up() {
		t.Fatal("expected one recorded move")
	}
	w.Undo()
	if w.session.Mesh.Positions[12].Y() != 0 {
		t.Fatal("undo failed")
	}
	click("toolslopeErode")
	if w.op.Iterations != 20 || w.op.Brush.ErosionBias != .5 {
		t.Fatal("erosion inherited the wrong settings")
	}
	click("toolheightSculpt")
	w.session.BeginStroke()
	w.view.drag = &brushDrag{session: w.session, start: start}
	if err := w.view.stroke(start, geometry.Ray{}, false, false); err != nil {
		t.Fatal(err)
	}
	w.view.finishStroke(false)
	if !matrix.ApproxTo(w.session.Mesh.Positions[12].Y(), .03, .00001) {
		t.Fatal("height sculpt did not use viewport strength")
	}
}
