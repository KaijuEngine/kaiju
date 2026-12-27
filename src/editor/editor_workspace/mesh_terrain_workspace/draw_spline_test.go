package mesh_terrain_workspace

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestDrawSplineInspectorMCP(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	submit("opSegments", "8")
	click("apply")
	inspectorRun(t, h, `t.set_tool{revision=t.inspector().revision,tool="drawSpline",point=1,
		settings={label="Trail",drawMode="tangent",segments=4,points={{-8,0,0},{8,0,0}},pathTangents={{16,4,0},{16,0,0}}}}`)
	if w.el("pointTangent").HasClass("hidden") || w.el("tangent1").UI.ToInput().Text() != "4" {
		t.Fatal("missing tangent controls")
	}
	submit("tangent1", "8")
	click("pointInsert")
	click("pointEarlier")
	click("pointRemove")
	if len(w.op.PathTangents) != 2 || w.op.PathTangents[0] != (matrix.Vec3{16, 8, 0}) {
		t.Fatal("knot order did not preserve tangents")
	}
	inspectorRun(t, h, `local i=t.inspector()
		assert(i.settings.pathTangents[1][2]==8)
		t.tool_action{revision=i.revision,action="apply"}`)
	inspectorRun(t, h, `local d=t.current()
		assert(d.layers[d.active].operations[1].pathTangents[1][2]==8)
		local r=t.patch{revision=d.revision,edits={{op='tool',tool='spline',pathLabel='Trail',radius=1,strength=1}}}
		t.apply{revision=r.revision}`)
	if w.session.Mesh.Positions[40].Y() != 1 {
		t.Fatal("linked spline failed to sample edited tangent", w.session.Mesh.Positions[40])
	}
	click("undo")
	if w.session.Mesh.Positions[40].Y() != 0 {
		t.Fatal("path alone deformed the terrain")
	}
}
