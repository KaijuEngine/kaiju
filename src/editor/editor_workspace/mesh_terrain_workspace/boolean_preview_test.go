package mesh_terrain_workspace

import (
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestTerrainCutterBounds(t *testing.T) {
	op := mt.Operation{Tool: "boolean", Size: matrix.Vec3{2, 4, 6}, Center: matrix.Vec3{4, 2, 1}, Rotation: matrix.Vec3{0, 35, 0},
		CutterLocalBounds: true, CutterWorldBounds: true, HideCutterWire: true, OperatorPadding: matrix.Vec3{1, 2, 3}, CutterSolid: "always"}
	w := Workspace{op: op}
	var l previewLines
	m := w.cutterPreview(&l)
	if m == nil || len(l.indices) != 48 {
		t.Fatal("expected solid plus local and world boxes")
	}
	q := matrix.QuaternionFromEuler(op.Rotation)
	q.Conjugate()
	for _, v := range l.vertices[:24] {
		p := q.Rotate(v.Position.Subtract(op.Center)).Abs()
		if p.Distance(op.Size.Scale(.5)) > .0001 {
			t.Fatalf("local box corner %v", p)
		}
	}
	bounds := mt.BooleanBounds(m, op.OperatorPadding)
	for _, v := range l.vertices[24:] {
		for k, x := range v.Position {
			if x != bounds.Min[k] && x != bounds.Max[k] {
				t.Fatal("world box missed operator padding")
			}
		}
	}
}

func TestTerrainCutterMutedMCP(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "4")
	click("apply")
	h := inspectorMCP(w)
	run := func(script string) { t.Helper(); inspectorRun(t, h, script) }
	run(`t.set_tool{revision=t.inspector().revision,tool="boolean",settings={mode="subtract",size={3,2,3},operatorPadding={1,2,3},cutterSolid="muted",hideCutterWire=true,cutterLocalBounds=false,cutterWorldBounds=false}}`)
	var l previewLines
	if w.cutterPreview(&l) != nil || len(l.indices) != 0 {
		t.Fatal("muted-only cutter visible while editing")
	}
	run(`local i=t.inspector() assert(i.settings.cutterSolid=="muted" and i.settings.operatorPadding[2]==2)
	t.tool_action{revision=i.revision,action="apply"}`)
	if err := w.buildTo("muteOperation"); err != nil {
		t.Fatal(err)
	}
	w.op = mt.DefaultOperation("noise")
	if m := w.cutterPreview(&l); m == nil || len(m.Indices) != 36 {
		t.Fatal("mute must use the saved Boolean cutter")
	}
}
