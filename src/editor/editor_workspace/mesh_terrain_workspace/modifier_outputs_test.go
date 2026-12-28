package mesh_terrain_workspace

import "testing"

func TestModifierOutputsArtistMCP(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "4")
	click("apply")
	h := inspectorMCP(w)
	run := func(script string) { t.Helper(); inspectorRun(t, h, script) }
	run(`t.set_tool{revision=t.inspector().revision,tool="texture",settings={
  radius=8,strength=2,mode="add",value=0,selfMask=0,raster={width=2,height=2,values={0,.5,0,.5}},
  outputs={{channel="grass",scale=2},{channel="rock",invert=true,opacity=.5}}
 }}`)
	run(`assert(#t.inspector().settings.outputs==2)
 t.tool_action{revision=t.inspector().revision,action="preview"}`)
	if w.preview == nil || w.preview.Mesh.Weights["grass"][12] != .5 || w.preview.Mesh.Weights["rock"][12] != .375 {
		t.Fatal("missing output preview")
	}
	before := w.TerrainInspector()["revision"]
	run(`t.set_tool{revision=t.inspector().revision,output=2}`)
	if w.outputIndex != 1 || w.el("outputChannel").UI.ToInput().Text() != "rock" || before == w.TerrainInspector()["revision"] {
		t.Fatal("selecting a weight output did not refresh the inspector")
	}
	submit("outputOpacity", "0.25")
	click("modifierAddOutput")
	submit("outputChannel", "ice")
	submit("outputSource", "constant")
	submit("outputValue", "0.75")
	run(`local s=t.inspector()
 assert(s.output==3 and s.settings.outputs[2].opacity==.25)
 local v=t.trial{detail="surface",offset=12,limit=1}.detail.vertices[1]
 assert(v.weights.rock==.1875 and v.weights.ice==.75)
 t.tool_action{revision=s.revision,action="apply"}`)
	click("loadOperation")
	w.el("modifierOutputList").UI.ToSelect().PickOption(2)
	click("modifierRemoveOutput")
	run(`assert(#t.inspector().settings.outputs==2)
 t.set_tool{revision=t.inspector().revision,settings={strength=3}}`)
	run(`assert(#t.inspector().settings.outputs==2)
 t.tool_action{revision=t.inspector().revision,action="update"}`)
	if w.session.Mesh.Weights["ice"] != nil || w.session.Mesh.Positions[12].Y() != .75 {
		t.Fatal("operation update lost independent settings")
	}
	click("undo")
	if w.session.Mesh.Weights["ice"][12] != .75 {
		t.Fatal("undo lost artist output")
	}
}
