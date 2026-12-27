package mesh_terrain_workspace

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestTerrainInspectorUVSets(t *testing.T) {
	w := terrainCameraFixture(t)
	h := inspectorMCP(w)
	for _, name := range []string{"Rock.Moss", "Detail"} {
		if err := w.session.Apply(mt.Operation{Tool: "attribute", Channel: name, Brush: mt.BrushOptions{Action: "addUV"}}); err != nil {
			t.Fatal(err)
		}
	}
	w.selectTool("inspect")
	rev := w.session.Revision
	before := w.session.Mesh.Clone()
	inspectorRun(t, h, `local v=t.view()
 assert(#v.uvSets==2 and v.uvSets[1]=="Detail" and v.uvSets[2]=="Rock.Moss")
 t.set_view{diagnostics={uvSet="Rock.Moss",material="checkerboard",missingUVs=true}}`)
	inspectorRun(t, h, `local v=t.view()
 local p=t.pick{origin={1,4,0},direction={0,-1,0}}
 assert(v.diagnostics.uvSet=="Rock.Moss" and p.uvSet=="Rock.Moss" and p.uv[1]==0 and p.activeUV[1]==.75)`)
	menu := w.el("diaguvSet").UI.ToSelect()
	if menu.Value() != "Rock.Moss" || !strings.Contains(w.el("inspectVertexText").InnerLabel().Text(), "UV Rock.Moss  0, 0") {
		t.Fatal("named UV selection failed to reach the inspector")
	}
	o := w.view.diagnostics
	preview := o.uvPreview(w.session.Mesh)
	if len(o.scan(&preview).groups[diagMissing].indices) != 12 || len(o.scan(&before).groups[diagMissing].indices) != 0 {
		t.Fatal("missing UVs did not follow the selector")
	}
	verts, indices := previewGeometry(&preview, shaded, "")
	verts, _, _ = o.surface(&preview, verts, indices, "")
	if verts[3].UV0 != (matrix.Vec2{}) {
		t.Fatal("checkerboard used active UVs")
	}
	menu.PickOptionByLabel("Detail")
	inspectorRun(t, h, `assert(t.view().diagnostics.uvSet=="Detail")`)
	menu.PickOptionByLabel("Active UV0")
	if w.view.diagnostics.UVSet != "" || !reflect.DeepEqual(w.session.Mesh, before) || rev != w.session.Revision {
		t.Fatal("UV preview mutated document")
	}
	if _, err := w.SetTerrainView(map[string]any{"mode": "Mask", "diagnostics": map[string]any{"uvSet": "missing"}}); err == nil || w.view.mode != shaded {
		t.Fatal("accepted missing set or partially applied invalid request")
	}
	menu.PickOptionByLabel("Detail")
	if err := w.session.Apply(mt.Operation{Tool: "attribute", Channel: "Detail", Brush: mt.BrushOptions{Action: "deleteUV"}}); err != nil {
		t.Fatal(err)
	}
	w.view.refresh()
	if w.view.diagnostics.UVSet != "" || menu.Value() != "" {
		t.Fatal("stale UV set after deletion")
	}
	delete(before.Weights, "UV.Rock.Moss.V")
	before.Weights["UV.Detail.V"] = []matrix.Float{0}
	if len(inspectorUVSets(&before)) != 0 || !slices.Equal(o.uvPreview(before).UVs, before.UVs) {
		t.Fatal("incomplete UV pairs must fall back to UV0")
	}
}
