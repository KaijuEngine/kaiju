package mesh_terrain_workspace

import (
	"strings"
	"testing"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestTerrainSurfaceInspector(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	click("toolinspect")
	if !w.el("inspectionSelection").HasClass("hidden") || w.inspectVertex != 0 || w.inspectFace != 0 {
		t.Fatal("empty mesh displayed a stale selection")
	}
	inspectorRun(t, h, `local d=t.current()
local r=t.patch{revision=d.revision,edits={
 {op="tool",tool="convert",source={
  positions={{0,0,0},{0,0,2},{2,0,0},{2,0,2}},indices={0,1,2,1,3,2},
  uvs={{0,0},{0,1},{1,0},{1,1}},normalGroups={1,2,3,4},weights={Snow={0,.25,.75,1}}}},
 {op="tool",tool="split",center={1,0,0},normal={1,0,0},section=3},
 {op="tool",tool="attribute",channel="Snow",brush={action="pack",channels="b"}},
 {op="tool",tool="heightSculpt",radius=10,strength=1}
}}
local v=t.sample{vertex=3}
assert(v.position[2]==1 and v.normal[2]==1 and v.uv[1]==1 and v.weights.Snow==.75 and v.color[3]==.75)
local f=t.inspect{detail="surface",offset=1,limit=1}.detail.triangles[1]
assert(f.index==2 and f.section==3 and f.corners[1]==2 and f.corners[2]==4 and f.corners[3]==3)
t.apply{revision=r.revision}`)
	click("toolinspect")
	submit("inspectVertex", "3")
	submit("inspectFace", "2")
	if w.el("inspectionSelection").HasClass("hidden") || w.el("inspectFaceText").InnerLabel().Text() != "Corners  2, 4, 3\nSection  3" {
		t.Fatal("triangle corners and section disagree with terrain.inspect")
	}
	text := func() string { return w.el("inspectVertexText").InnerLabel().Text() }
	for _, want := range []string{"XYZ  2, 1, 0", "Normal  0, 1, 0", "Normal group  3", "UV  1, 0", "RGBA  1, 1, 0.75, 1", "Snow  0.75"} {
		if !strings.Contains(text(), want) {
			t.Fatalf("missing %q in %q", want, text())
		}
	}
	submit("inspectFace", "3")
	submit("inspectVertex", "0")
	if w.el("inspectVertex").UI.ToInput().Text() != "3" || w.el("inspectFace").UI.ToInput().Text() != "2" {
		t.Fatal("invalid input changed the selection")
	}
	w.inspectHit(terrainHit{face: 0, point: matrix.Vec3{.05, 1, 1.9}})
	if w.inspectFace != 1 || w.inspectVertex != 2 || !strings.Contains(text(), "Snow  0.25") {
		t.Fatal("surface pick did not select the nearest corner")
	}
	var overlay previewLines
	overlay.inspection(&w.session.Mesh, w.inspectVertex, w.inspectFace, .1)
	if len(overlay.indices) != 12 || len(overlay.vertices) != 12 {
		t.Fatal("missing vertex marker or triangle outline")
	}
	draft, err := w.TerrainSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Apply(terrain.Operation{Tool: "heightSculpt", Radius: 10, Strength: 2}); err != nil {
		t.Fatal(err)
	}
	if err := w.PreviewTerrain(draft); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text(), "XYZ  0, 3, 2") || w.session.Mesh.Positions[1][1] != 1 {
		t.Fatal("inspector did not follow the proposed surface")
	}
	if err := w.DiscardTerrain(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text(), "XYZ  0, 1, 2") {
		t.Fatal("discard left a stale sample")
	}
	w.Undo()
	if w.session.Dirty || w.inspectVertex != 0 || !w.el("inspectionSelection").HasClass("hidden") {
		t.Fatal("inspection changed history or left a stale selection")
	}
}
