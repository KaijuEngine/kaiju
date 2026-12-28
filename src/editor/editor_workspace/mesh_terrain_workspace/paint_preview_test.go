package mesh_terrain_workspace

import (
	"strings"
	"testing"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
)

func TestVertexPaintPreviewAndInput(t *testing.T) {
	w := Workspace{}
	w.view.w = &w
	w.op = terrain.DefaultOperation("vertexPaint")
	for key, want := range map[string]displayMode{"lit": diffuse, "original": shaded, "unlit": paint} {
		w.op.Brush.PaintView = key
		if got := w.view.surfaceMode(); got != want {
			t.Fatalf("vertex %s returned %v", key, got)
		}
	}
	hit := terrainHit{face: 0, weights: matrix.Vec3{.25, .25, .5}}
	for secondary, want := range map[string]string{"restore": "", "erase": "eraseColor", "soften": "soften", "smooth": "smooth"} {
		w.op.Brush.Secondary = secondary
		result := stampOptions(w.op, hit, hit, matrix.Vec3Up(), false, true)
		if result.Mode != want || (result.Strength < 0) != (secondary == "restore") {
			t.Fatalf("%s applied %q strength %v", secondary, result.Mode, result.Strength)
		}
	}
	w.op = terrain.DefaultOperation("paint")
	for key, want := range map[string]displayMode{"shaded": mask, "original": shaded, "colorOnly": mask} {
		w.op.Brush.PaintView = key
		if got := w.view.surfaceMode(); got != want {
			t.Fatalf("paint %s returned %v", key, got)
		}
	}
	m, err := terrain.Grid(2, 2, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Colors = make([]matrix.Color, len(m.Positions))
	for j, v := range m.Indices[:3] {
		m.Colors[v][j] = 1
		m.Colors[v][3] = 1
	}
	if got := hit.paintColor(&m); !strings.Contains(got, "0.250 0.250 0.500 1.000") {
		t.Fatalf("unexpected hit color %s", got)
	}
	verts, indices := previewGeometry(&m, mask, "")
	flat, ids := flatPaintPreview(verts, indices)
	if len(flat) != 6 || len(ids) != 6 || len(m.Positions) != 4 || flat[0].Normal != matrix.Vec3Up() {
		t.Fatal("flat preview changed editable geometry or normals")
	}
}

func TestPaintDefaultsAndErase(t *testing.T) {
	op := switchOperation("vertexPaint", terrain.DefaultOperation("offset"))
	if !op.Brush.Connected || op.Brush.FaceAngle != 180 || op.Strength != 1 || op.Color != matrix.ColorRed() || !op.Brush.StrengthPressure || !op.Brush.ErasePressure {
		t.Fatal("sculpt settings overwrote vertex paint defaults")
	}
	hit := terrainHit{face: 0}
	stamp := func(shift bool) terrain.Operation {
		return stampOptions(op, hit, hit, matrix.Vec3Up(), shift, !shift)
	}
	if stamp(true).Strength != .25 || stamp(false).Mode != "eraseColor" {
		t.Fatal("vertex secondary action")
	}
	op.Mode = "section"
	if got := stamp(false); got.Mode != "section" || got.Color != op.Brush.EraseColor {
		t.Fatal("section erase lost scope")
	}
	op = terrain.DefaultOperation("paint")
	if op.Brush.PaintView != "original" || !op.Brush.FlatShading {
		t.Fatal("attribute paint display")
	}
	if got := stamp(false); got.Value != 0 || got.Strength <= 0 {
		t.Fatal("Ctrl should target zero rather than restore the layer input")
	}
	op.Mode = "floodBrush"
	if stamp(false).Strength != 0 {
		t.Fatal("Ctrl flood should clear the island")
	}
}

func TestVertexPaintLiveChannelRoundTrip(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	submit("opSegments", "2")
	click("apply")
	inspectorRun(t, h, `local d=t.current()
 local c=t.tools{tool="vertexPaint"}.fields.brush.fields
 assert(c.colorBlend and c.eye and c.visibility and c.eraseColor)
 local r=t.patch{revision=d.revision,edits={
  {op="tool",tool="vertexPaint",mode="paintAll",color={.25,.5,.75,1}},
  {op="tool",tool="vertexPaint",mode="swapChannels",brush={sourceComponent="r",targetComponent="g"}}
 }}
 t.apply{revision=r.revision}`)
	click("loadOperation")
	if w.op.Mode != "swapChannels" || w.session.Mesh.Colors[0] != (matrix.Color{.5, .25, .75, 1}) {
		t.Fatal("initial swap failed")
	}
	w.el("brushTargetComponent").UI.ToSelect().PickOptionByLabel("b")
	click("updateOperation")
	inspectorRun(t, h, `local d=t.current()
 local op=d.layers[d.active].operations[2]
 assert(op.brush.targetComponent=="b")
 local r=t.patch{revision=d.revision,edits={
  {op="tool",tool="attribute",channel="Blue",brush={action="unpack",sourceComponent="b"}},
  {op="tool",tool="attribute",channel="Rock",brush={action="duplicateUV"}},
  {op="tool",tool="attribute",brush={action="clearUV"}},
  {op="tool",tool="attribute",channel="Rock",brush={action="restoreUV"}}
 }}
 local v=t.sample{vertex=1}
 assert(v.color[1]==.75 and v.color[3]==.25 and v.weights.Blue==.25 and v.uv[1]==v.weights["UV.Rock.U"])
 t.apply{revision=r.revision}`)
	if w.session.Mesh.Weights["Blue"][0] != .25 {
		t.Fatal("artist-to-MCP channel readback failed")
	}
}

func TestPaintLiveIsolation(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "2")
	click("apply")
	w.view.elements = elementSelection{Mode: "vertex", IDs: []int{2}}
	w.view.graph = newElementGraph(&w.session.Mesh, "vertex")
	w.selectTool("paint")
	w.el("opMode").UI.ToSelect().PickOptionByLabel("fill")
	control := w.el("brushIsolate").UI
	control.ToCheckbox().SetCheckedWithoutEvent(true)
	control.ExecuteEvent(ui.EventTypeChange)
	submit("opStrength", "1")
	if w.op.Selection == nil || len(w.op.Selection.Vertices) != 1 || w.op.Selection.Vertices[0] != 2 {
		t.Fatal("selection not captured")
	}
	click("apply")
	h := inspectorMCP(w)
	inspectorRun(t, h, `local d=t.current()
 local p=d.layers[d.active].operations[1]
 assert(p.selection.vertices[1]==2 and p.brush.isolate)
 local r=t.patch{revision=d.revision,edits={{op="update",index=1,selection={vertices={3}}}}}
 assert(t.sample{vertex=2}.weights.Grass==0 and t.sample{vertex=3}.weights.Grass==1)
 t.apply{revision=r.revision}`)
	click("loadOperation")
	if w.op.Selection == nil || w.op.Selection.Vertices[0] != 3 || !control.ToCheckbox().IsChecked() {
		t.Fatal("selection did not reload")
	}
}
