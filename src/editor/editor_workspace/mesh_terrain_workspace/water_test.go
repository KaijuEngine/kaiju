package mesh_terrain_workspace

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestWaterInspectorMCP(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	submit("opSegments", "8")
	click("apply")
	inspectorRun(t, h, `t.set_tool{revision=t.inspector().revision,tool="water",point=1,
 settings={label="Stream",mode="river",points={{-8,0,0},{8,0,0}},waterWidth=4,waterDepth=1,waterSpeed=2,waterBank=1,waterKnots={{4,1,2},{6,3,-2}}}}`)
	if w.el("pointWater").HasClass("hidden") || w.el("waterKnot1").UI.ToInput().Text() != "1" {
		t.Fatal("missing knot controls")
	}
	submit("waterKnot1", "5")
	click("pointInsert")
	click("pointEarlier")
	click("pointRemove")
	if len(w.op.WaterKnots) != 2 || w.op.WaterKnots[0] != (matrix.Vec3{4, 5, 2}) {
		t.Fatal(w.op.WaterKnots)
	}
	inspectorRun(t, h, `local i=t.inspector()
 assert(i.settings.waterKnots[1][2]==5)
 t.tool_action{revision=i.revision,action="apply"}`)
	if len(w.session.Mesh.Water) != 1 || w.session.Mesh.Positions[40].Y() != -4 {
		t.Fatal("bed", w.session.Mesh.Positions[40])
	}
	click("undo")
	if len(w.session.Mesh.Water) != 0 || w.session.Mesh.Positions[40].Y() != 0 {
		t.Fatal("water undo")
	}
}
