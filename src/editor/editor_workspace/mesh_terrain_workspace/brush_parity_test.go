package mesh_terrain_workspace

import (
	"fmt"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestTerrainBrushLassoTransitions(t *testing.T) {
	for _, tool := range []string{"paint", "vertexPaint"} {
		t.Run(tool, func(t *testing.T) {
			w, click, submit := inspectorControls(t)
			h := inspectorMCP(w)
			submit("opSegments", "4")
			click("apply")
			click("tool" + tool)
			mode := w.el("opMode").UI.ToSelect()
			set := func(settings string, count int) {
				t.Helper()
				inspectorRun(t, h, fmt.Sprintf(`t.set_tool{revision=t.inspector().revision,settings={%s}}`, settings))
				if len(w.op.Points) != count {
					t.Fatalf("%s left %d points, want %d", settings, len(w.op.Points), count)
				}
			}
			const path = "points={{-2,0,-2},{2,0,-2},{2,0,2},{-2,0,2}}"
			set(path, 4)
			mode.PickOption(5) // fill
			set(`mode="smooth"`, 4)
			mode.PickOption(6) // lasso
			if len(w.op.Points) != 0 {
				t.Fatal("brush points became a polygon")
			}
			set(path, 4)
			mode.PickOption(0) // brush
			if len(w.op.Points) != 0 {
				t.Fatal("lasso corners became brush stamps")
			}
			set(`mode="lasso",`+path, 4)
			set(`mode="triangle"`, 0)
			set(`mode="brush",`+path, 4)
			set(`mode="lasso"`, 0)
			set(path, 4)
			click("apply")
			inspectorRun(t, h, `local d=t.current()
local function change(settings)
 settings.op="update"
 settings.index=1
 d=t.patch{revision=d.revision,edits={settings}}
 return t.inspect().layers[d.active].operations[1]
end
local polygon=d.layers[d.active].operations[1].points
assert(#polygon==4)
assert(change{mode="brush"}.points==nil)
assert(#change{mode="brush",points=polygon}.points==4)
assert(#change{mode="fill"}.points==4)
assert(not pcall(change,{mode="lasso"}))
assert(#change{mode="lasso",points=polygon}.points==4)
assert(#change{mode="brush",points={{0,0,0}}}.points==1)
t.apply{revision=d.revision}`)
			click("loadOperation")
			if w.op.Mode != "brush" || len(w.op.Points) != 1 {
				t.Fatal("explicit replacement points lost")
			}
		})
	}
}

// Exercise the real inspector, edit stack and Lua handler in both directions.
// A mask, a packed material channel and the sculpted surface all depend on the
// first operation. Editing it must reevaluate the remaining stack.
func TestTerrainBrushInspectorMCP(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	submit("opSegments", "4")
	submit("opSize0", "8")
	submit("opSize2", "8")
	click("apply")
	inspectorRun(t, h, `local d=t.current()
local r=t.patch{revision=d.revision,edits={
 {op="tool",tool="paint",label="Cover",channel="Rock",mode="brush",value=.25,strength=1,radius=.5,
  brush={profile="linear",connected=true},points={{0,0,0},{2,0,0}}},
 {op="tool",tool="vertexPaint",label="Tint",mode="fill",strength=1,color={.5,0,.25,0},brush={channels="rb"}},
 {op="tool",tool="attribute",label="Material",channel="Rock",brush={action="pack",channels="ga"}},
 {op="tool",tool="heightSculpt",label="Crest",strength=2,radius=1,falloff=.5,mask="Rock",
  brush={profile="tip",connected=true,invertMask=true,sphereCenter={0,-4,0}},
  raster={width=2,height=2,values={0,1,0,1}}}
}}
local v=t.sample{vertex=13}
assert(v.position[2]==.75 and v.weights.Rock==.25)
assert(v.color[1]==.5 and v.color[2]==.25 and v.color[3]==.25 and v.color[4]==.25)
assert(t.sample{vertex=14}.weights.Rock==.25)
t.apply{revision=r.revision}`)
	click("loadOperation")
	verifyInspectorFields(t, w)
	if !w.el("brushInvertMask").UI.ToCheckbox().IsChecked() || w.op.Raster == nil {
		t.Fatal("loaded brush lost mask inversion or alpha")
	}
	submit("opStrength", "4")
	submit("brushSphereCenter", "0 -8 0")
	w.el("brushProfile").UI.ToSelect().PickOption(3)
	click("tryUpdate")
	if w.preview == nil || w.preview.Mesh.Positions[12].Y() != 1.5 || w.session.Mesh.Positions[12].Y() != .75 {
		t.Fatal("masked preview did not preserve the accepted surface")
	}
	click("updateOperation")
	click("save")
	savedPath := w.session.Path
	click("new")
	w.OpenTerrainSource(savedPath)
	inspectorRun(t, h, `local d=t.current()
local op=d.layers[d.active].operations[4]
assert(op.label=="Crest" and op.strength==4 and op.mask=="Rock" and op.brush.invertMask)
assert(op.brush.profile=="sphere" and op.brush.sphereCenter[2]==-8 and op.brush.connected)
assert(t.inspect{detail="raster",layer=d.active,index=4}.detail.values[2]==1)
local r=t.patch{revision=d.revision,edits={
 {op="update",targetLabel="Cover",value=.5},
 {op="update",targetLabel="Material",brush={channels="a"}},
 {op="update",targetLabel="Crest",brush={invertMask=false},clear={"brush.sphereCenter"}}
}}
local v=t.sample{vertex=13}
assert(v.position[2]==1 and v.weights.Rock==.5 and v.color[2]==1 and v.color[4]==.5)
t.apply{revision=r.revision}`)
	click("loadOperation")
	verifyInspectorFields(t, w)
	if w.op.Brush.SphereCenter != nil || w.op.Brush.InvertMask || w.op.Brush.Profile != "sphere" || w.session.Mesh.Positions[12].Y() != 1 {
		t.Fatal("inspector did not receive the partial brush update")
	}
}

func TestTerrainBrushGestureMCP(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	submit("opSegments", "4")
	click("apply")
	click("toolpaint")
	submit("opLabel", "Trail")
	submit("opChannel", "Ash")
	submit("opStrength", "1")
	// Keep the tested vertex in the solid center of both stamps regardless
	// of the previous sculpt tool's inherited falloff.
	submit("opFalloff", "0.5")
	submit("opValue", "0.75")
	w.op.Brush.Connected = true
	// The viewport inserts a new stamp per hit, even for a reused tool.
	hit := terrainHit{normal: matrix.Vec3Up(), face: 10}
	w.session.BeginStroke()
	w.view.drag = &brushDrag{session: w.session, start: hit}
	if err := w.view.stroke(hit, geometry.Ray{}, false, false); err != nil {
		t.Fatal(err)
	}
	hit.point[0] = 1.5
	if err := w.view.stroke(hit, geometry.Ray{}, false, true); err != nil {
		t.Fatal(err)
	}
	w.view.finishStroke(false)
	inspectorRun(t, h, `local d=t.current()
local ops=d.layers[d.active].operations
assert(#ops==2 and ops[1].label=="Trail" and ops[2].label=="Trail 2")
assert(ops[1].brush.hitFace==11 and ops[2].strength==1 and (ops[2].value or 0)==0 and ops[2].center[1]==1.5)
assert(t.sample{vertex=13}.weights.Ash==0)
local r=t.patch{revision=d.revision,edits={{op="remove",targetLabel="Trail 2"}}}
assert(t.sample{vertex=13}.weights.Ash==.75)
t.apply{revision=r.revision}`)
	w.Undo()
	if len(w.session.Layer(w.session.Active).Operations) != 2 {
		t.Fatal("undo lost the artist's original stroke")
	}
	w.Undo()
	if len(w.session.Layer(w.session.Active).Operations) != 0 {
		t.Fatal("artist's stroke did not undo as one edit")
	}
}

func TestTerrainBrushShiftMCP(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	submit("opSegments", "4")
	click("apply")
	inspectorRun(t, h, `local d=t.current()
local r=t.patch{revision=d.revision,edits={
 {op="tool",tool="heightSculpt",strength=2,radius=1},
 {op="tool",tool="vertexPaint",mode="fill",strength=1,color={1,0,0,1},brush={channels="g"}}
}}
t.apply{revision=r.revision}`)
	click("loadOperation")
	hit := terrainHit{normal: matrix.Vec3Up(), point: matrix.Vec3{0, 2, 0}}
	for _, moving := range []bool{false, true} {
		if moving {
			click("toolmove")
			submit("opStrength", "1")
		}
		w.session.BeginStroke()
		w.view.drag = &brushDrag{session: w.session, start: hit, last: hit.point, moving: moving}
		if err := w.view.stroke(hit, geometry.Ray{}, true, false); err != nil {
			t.Fatal(err)
		}
		w.view.finishStroke(false)
	}
	inspectorRun(t, h, `local d=t.current()
local ops=d.layers[d.active].operations
assert(#ops==4 and ops[3].tool=="vertexPaint" and ops[3].mode=="smooth" and ops[3].radius>0)
assert(ops[3].brush.channels=="g" and ops[4].tool=="smooth" and ops[4].center[2]==2)
assert(t.sample{vertex=13}.position[2]==0)`)
}

func TestTerrainBrushGestureModes(t *testing.T) {
	w, click, _ := inspectorControls(t)
	click("toolpaint")
	w.el("opMode").UI.ToSelect().PickOption(6)
	w.op.Normal = matrix.Vec3Right()
	w.place(matrix.Vec3Zero(), matrix.Vec3Up())
	hit := terrainHit{point: matrix.Vec3Forward(), normal: matrix.Vec3Down(), face: 4}
	if !w.view.editKnot(hit, true, true, false) || w.op.Normal != matrix.Vec3Right() || w.op.Points[0] != hit.point {
		t.Fatal("editing the lasso changed its projection plane")
	}
	w.view.finishKnot(false)
	w.op.Mode = "triangle"
	w.op.Brush.HitFace = 100
	op := stampOptions(w.op, hit, hit, matrix.Vec3Down(), true, false)
	if op.Tool != "paintSmooth" || op.Mode != "" || op.Brush.HitFace != 0 || len(op.Points) != 0 {
		t.Fatal("shift smoothing inherited a face selection or path")
	}
	op = stampOptions(w.op, hit, hit, matrix.Vec3Down(), false, false)
	if op.Mode != "triangle" || op.Brush.HitFace != 5 || len(op.Points) != 0 {
		t.Fatal("triangle paint lost its picked face")
	}
}
