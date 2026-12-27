package mesh_terrain_workspace

import (
	"fmt"
	"testing"

	"kaijuengine.com/matrix"
)

func TestInspectorModifierInstances(t *testing.T) {
	for _, tc := range []struct {
		tool, settings string
		height         matrix.Float
	}{
		{"mesh", `instanceMode="axis",drawAffectedBox=true,drawGlobalBounds=true,source={positions={{-1,0,-1},{0,0,1},{1,0,-1}},indices={0,1,2}}`, 1},
		{"texture", `instanceMode="replace",value=0,raster={width=2,height=2,values={1,1,1,1}}`, 2},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			w, click, submit := inspectorControls(t)
			h := inspectorMCP(w)
			submit("opSegments", "4")
			submit("opSize0", "8")
			submit("opSize2", "8")
			click("apply")
			inspectorRun(t, h, fmt.Sprintf(`t.set_tool{revision=t.inspector().revision,tool=%q,settings={
mode="instances",strength=1,radius=1,falloff=0,points={{-2,1,0}},%s}}`, tc.tool, tc.settings))
			verifyInspectorFields(t, w)
			w.place(matrix.Vec3{2, 2, 0}, matrix.Vec3{1, 0, 0})
			click("apply")
			check := func(y, moved matrix.Float) {
				t.Helper()
				p := w.session.Mesh.Positions
				if p[11].Y() != y || p[12].Y() != 0 || p[13].Y() != moved {
					t.Fatalf("wrong placement %v, %s", p[11:14], w.el("status").InnerLabel().Text())
				}
			}
			check(tc.height, tc.height+1)
			click("loadOperation")
			verifyInspectorFields(t, w)
			inspectorRun(t, h, `local i=t.inspector()
assert(i.loaded and i.settings.mode=="instances" and #i.settings.points==2)
t.set_tool{revision=i.revision,point=2}`)
			submit("point1", "4")
			click("updateOperation")
			check(tc.height, tc.height+3)
			inspectorRun(t, h, `local op=t.current().layers[2].operations[1]
assert(op.points[2][2]==4 and op.instanceMode)
t.set_tool{revision=t.inspector().revision,layer=2,operation=1,settings={points={{-2,3,0},{2,4,0}}}}`)
			inspectorRun(t, h, `t.tool_action{revision=t.inspector().revision,action="update"}`)
			check(tc.height+2, tc.height+3)
			click("undo")
			check(tc.height, tc.height+3)
			click("undo")
			click("pcgReset")
			submit("pcgLabel", "Twin stamps")
			click("pcgAdd")
			submit("pcgPosition", "-2 1 0")
			click("pcgAdd")
			submit("pcgPosition", "2 2 0")
			click("pcgSpawn")
			check(tc.height, tc.height+1)
			click("loadOperation")
			click("pcgLoad")
			if !w.op.UsesInstanceCenters() || len(w.pcg.Rows) != 2 {
				t.Fatal("group did not reload two shared centers")
			}
			submit("pcgPosition", "-2 3 0")
			click("pcgSpawn")
			check(tc.height+2, tc.height+1)
		})
	}
}
