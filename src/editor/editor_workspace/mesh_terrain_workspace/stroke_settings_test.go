package mesh_terrain_workspace

import (
	"testing"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func TestTerrainBrushStrokeSettingsMCP(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	submit("opSegments", "4")
	submit("opSize0", "8")
	submit("opSize2", "8")
	click("apply")
	inspectorRun(t, h, `local i=t.inspector()
local spec=t.tools{tool="move"}.fields.brush.fields
assert(spec.moveAxis.choices[1]=="xyz" and spec.stroke.choices[2]=="airbrush")
t.set_tool{revision=i.revision,tool="move",settings={delta={3,2,1},strength=1,
 brush={moveAxis="y",stroke="airbrush",flow=.25,shiftIterations=2,shiftStrength=.5,shiftFalloff=.25,
 adaptiveSize=.5,stampOpacity=.375,hitBackfaces=true,lockBoundaries=true,profile="boxLinear"}}}`)
	verifyInspectorFields(t, w)
	if w.el("rowbrushFlow").HasClass("hidden") || !w.el("rowbrushSpacing").HasClass("hidden") {
		t.Fatal("airbrush controls missing")
	}
	submit("brushFlow", ".625")
	click("apply")
	inspectorRun(t, h, `local d=t.current()
local op=d.layers[d.active].operations[1]
assert(op.brush.flow==.625 and op.brush.shiftIterations==2 and op.brush.stampOpacity==.375)
local p=t.sample{vertex=13}.position
assert(p[1]==0 and p[2]==2 and p[3]==0 and t.sample{vertex=1}.position[2]==0)
local r=t.patch{revision=d.revision,edits={{op="update",index=1,clear={"brush.stampOpacity"},brush={stroke="spacing",spacing=.125,rayDensity=2}}}}
t.apply{revision=r.revision}`)
	click("loadOperation")
	verifyInspectorFields(t, w)
	if w.op.Brush.StampOpacity != nil || w.el("rowbrushSpacing").HasClass("hidden") || !w.el("rowbrushFlow").HasClass("hidden") {
		t.Fatal("spacing settings were not restored")
	}
	hit := terrainHit{point: matrix.Vec3{.5, 0, .5}, normal: matrix.Vec3Right()}
	smooth := stampOptions(w.op, hit, hit, matrix.Vec3Down(), true, false)
	if smooth.Tool != "smooth" || smooth.Iterations != 2 || smooth.Strength != .5 || smooth.Falloff != .25 {
		t.Fatal("secondary smoothing overrides ignored")
	}
}

func TestTerrainBrushStrokeTiming(t *testing.T) {
	var d brushDrag
	b := terrain.BrushOptions{Stroke: "airbrush", Flow: .5}
	if d.nextStamp(b, true, .25) || !d.nextStamp(b, false, .25) || d.nextStamp(b, false, .1) {
		t.Fatal("airbrush cadence followed mouse motion")
	}
	b.Flow = 0
	if d.nextStamp(b, true, 1) {
		t.Fatal("single stamp airbrush repeated")
	}
	b.Stroke = "dots"
	if !d.nextStamp(b, true, 0) || !d.nextStamp(b, false, .5) {
		t.Fatal("dot placement skipped a held frame")
	}
	d.ray = geometry.Ray{Direction: matrix.Vec3Down()}
	next := geometry.Ray{Origin: matrix.Vec3Right(), Direction: matrix.Vec3Down()}
	filtered := d.lazyRay(next, .5)
	if filtered.Origin.X() <= 0 || filtered.Origin.X() >= 1 {
		t.Fatal("lazy stroke did not filter the pick ray")
	}
}

func TestTerrainBrushFrozenPicking(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "4")
	click("apply")
	click("tooloffset")
	ray := geometry.Ray{Origin: matrix.Vec3{1, 4, 1}, Direction: matrix.Vec3Down()}
	w.op.Brush.FreezeTarget = true
	first, ok := w.view.pickBrush(ray, w.op)
	if !ok {
		t.Fatal("missing frozen pick")
	}
	if err := w.session.Apply(terrain.Operation{Tool: "heightSculpt", Radius: 100, Strength: 1}); err != nil {
		t.Fatal(err)
	}
	w.view.refresh()
	frozen, ok := w.view.pickBrush(ray, w.op)
	if !ok || frozen.point != first.point {
		t.Fatal("target drifted with the edited surface")
	}
	w.op.Brush.FreezeTarget = false
	live, ok := w.view.pickBrush(ray, w.op)
	if !ok || !matrix.ApproxTo(live.point.Y(), 1, matrix.Tiny) {
		t.Fatal("live target did not resume")
	}
	ray.Origin[1] = -1
	ray.Direction = matrix.Vec3Up()
	w.op.Brush.HitBackfaces = false
	if _, ok = w.view.pickBrush(ray, w.op); ok {
		t.Fatal("hit a culled back face")
	}
	w.op.Brush.HitBackfaces = true
	if _, ok = w.view.pickBrush(ray, w.op); !ok {
		t.Fatal("missed a two-sided pick")
	}
	pen := &w.Host.Window.Stylus
	pen.SetActionState(hid.StylusActionDown)
	pen.Pressure = .375
	if w.view.penPressure() != .375 {
		t.Fatal("pen pressure ignored")
	}
	w.op.Brush.StrengthPressure, w.op.Brush.SizePressure = true, true
	w.session.BeginStroke()
	w.view.drag = &brushDrag{session: w.session, start: live, last: live.point}
	if err := w.view.stroke(live, ray, false, false); err != nil {
		t.Fatal(err)
	}
	w.view.finishStroke(false)
	operations := w.session.Layer(w.session.Active).Operations
	stamp := operations[len(operations)-1]
	if stamp.Radius != w.op.Radius*.375 || stamp.Strength != w.op.Strength*.375 {
		t.Fatal("resolved pen pressure lost from the saved stamp")
	}
	pen.SetActionState(hid.StylusActionNone)
	if w.view.penPressure() != 1 {
		t.Fatal("mouse inherited stale pressure")
	}
	op := terrain.DefaultOperation("heightSculpt")
	ray = geometry.Ray{Origin: matrix.Vec3{33, 10, 0}, Direction: matrix.Vec3Down()}
	if _, ok := w.view.pickBrush(ray, op); ok {
		t.Fatal("connected column fell outside the surface")
	}
	op.Brush.Connected = false
	if hit, ok := w.view.pickBrush(ray, op); !ok || hit.face != -1 || hit.point.Y() != 0 {
		t.Fatal("unrestricted column did not reach the reference plane")
	}
}

func TestTerrainBrushHeightWorkPlane(t *testing.T) {
	w, click, _ := inspectorControls(t)
	click("toolheightFlatten")
	first := terrainHit{point: matrix.Vec3{2, 0, 0}, normal: matrix.Vec3Right()}
	w.setHeightReference(first, true, false)
	if !w.op.Brush.ShowReference || *w.op.Brush.PlaneOrigin != first.point || w.op.Normal != first.normal {
		t.Fatal("reference placement failed")
	}
	op := w.op
	op.Brush.StrokeStart = true
	first.point[0] = 5
	next := terrainHit{point: matrix.Vec3Up(), normal: matrix.Vec3Up()}
	stamp := stampOptions(op, next, first, matrix.Vec3Down(), false, false)
	if stamp.Normal != matrix.Vec3Right() || stamp.Brush.StrokeStart || stamp.Value != 3 {
		t.Fatal("stroke plane followed the second hit")
	}
	var plane, sphere previewLines
	plane.heightGuide(stamp, 2)
	stamp.Brush.SphereCenter = &matrix.Vec3{}
	sphere.heightGuide(stamp, 2)
	if len(plane.vertices) < 4 || len(sphere.vertices) <= len(plane.vertices) {
		t.Fatal("height reference overlay missing")
	}
}
