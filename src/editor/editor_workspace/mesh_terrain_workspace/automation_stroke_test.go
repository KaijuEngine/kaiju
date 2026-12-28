package mesh_terrain_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestTerrainPreviewStrokeParity(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	submit("opSegments", "8")
	submit("opSize0", "8")
	submit("opSize2", "8")
	click("apply")
	click("toolpaint")
	submit("opLabel", "Path")
	submit("opChannel", "Moss")
	submit("opRadius", "1")
	submit("opStrength", "1")
	submit("opValue", "1")
	w.op.Brush.StrengthPressure = true
	w.op.Brush.Spacing = .5
	w.op.Brush.RayDensity = 1
	w.op.Brush.Stroke = "spacing"
	begin := w.session.Revision
	inspectorRun(t, h, `t.tool_action{revision=t.inspector().revision,action="previewStroke",samples={
		{origin={-2,10,0},direction={0,-1,0},pressure=.5},
		{origin={2,10,0},direction={0,-1,0},ctrl=true}
	}}`)
	if w.session.Revision != begin || w.proposal == nil || w.session.Mesh.Weights["Moss"] != nil {
		t.Fatal("stroke bypassed explicit proposal")
	}
	review, err := w.TerrainProposal()
	if err != nil {
		t.Fatal(err)
	}
	ops := review.Layer(review.Active).Operations
	if len(ops) < 3 || ops[0].Strength != .5 || ops[len(ops)-1].Value != 0 {
		t.Fatalf("pressure, spacing or ctrl lost in %d stamps", len(ops))
	}
	click("acceptProposal")
	if w.proposal != nil || !reflect.DeepEqual(w.session.Mesh, review.Mesh) {
		t.Fatal("accepted result differs from preview")
	}
	click("undo")
	if len(w.session.Layer(w.session.Active).Operations) > 0 {
		t.Fatal("stroke undo left stamps")
	}
	for i, x := range []matrix.Float{-2, 2} {
		ray := geometry.Ray{Origin: matrix.Vec3{x, 10, 0}, Direction: matrix.Vec3Down()}
		hit, ok := w.view.pickBrush(ray, w.op)
		if !ok {
			t.Fatal("miss")
		}
		p := matrix.Float(1)
		if i == 0 {
			w.view.beginBrush(hit, ray)
			p = .5
		}
		if err := w.view.stampBrush(hit, ray, false, i == 1, p); err != nil {
			t.Fatal(err)
		}
		w.view.refresh()
	}
	w.view.finishStroke(false)
	if !reflect.DeepEqual(w.session.Mesh, review.Mesh) || !reflect.DeepEqual(ops, w.session.Layer(w.session.Active).Operations) {
		t.Fatal("brush and replay differ")
	}
	before := w.TerrainInspector()
	ray := automation.TerrainPointer{Origin: []matrix.Float{0, 10, 0}, Direction: []matrix.Float{0, -1, 0}}
	for _, bad := range []automation.TerrainPointer{
		{Screen: []matrix.Float{-1, 2}},
		{Origin: ray.Origin, Direction: []matrix.Float{0, 0, 0}},
		{Origin: ray.Origin, Direction: ray.Direction, Pressure: new(matrix.Float(2))},
	} {
		if err := w.previewStroke([]automation.TerrainPointer{ray, bad}); err == nil || !reflect.DeepEqual(before, w.TerrainInspector()) {
			t.Fatal("bad final sample changed workspace")
		}
	}
	inspectorRun(t, h, `t.tool_action{revision=t.inspector().revision,action="previewStroke",samples={{screen={250,150},shift=true}}}`)
	if w.proposal == nil {
		t.Fatal("screen stroke missing")
	}
	click("cancel")
	if w.proposal != nil || !reflect.DeepEqual(w.session.Mesh, review.Mesh) {
		t.Fatal("discard changed surface")
	}
}
