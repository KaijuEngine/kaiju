package mesh_terrain_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/automation"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestTerrainPCGPanelRoundTrip(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	run := func(script string) { t.Helper(); inspectorRun(t, h, script) }
	value := func(id string) string { return w.el("pcg" + id).UI.ToInput().Text() }
	reopen := func() {
		t.Helper()
		if err := w.Save(); err != nil {
			t.Fatal(err)
		}
		s, err := mt.Open(w.ed.ProjectFileSystem().Root, w.session.Path)
		if err != nil {
			t.Fatal(err)
		}
		w.replace(s)
		click("pcgToggle")
		click("pcgLoad")
	}
	submit("opSegments", "4")
	submit("opSize0", "8")
	submit("opSize2", "8")
	click("apply")
	original := w.session.Revision
	click("pcgToggle")
	submit("pcgLabel", "Bluff")
	submit("pcgMin", "-1 -3 -1")
	submit("pcgMax", "1 3 1")
	submit("pcgChannels", "Rock, Moss")
	click("pcgQuery")
	if w.pcg.Index != 1 || len(w.pcg.Rows) != 1 || w.pcg.Rows[0].Vertex != 13 {
		t.Fatalf("query %+v", w.pcg)
	}
	submit("pcgPosition", "0 2 0")
	submit("pcgWeight", ".75")
	if w.session.Revision != original || w.session.Mesh.Positions[12].Y() != 0 {
		t.Fatal("draft leaked")
	}
	run(`local p=t.inspector{detail='pcg',offset=0,limit=1}
	assert(p.pcg.count==1 and p.pcg.label=="Bluff" and p.pcg.row.vertex==13)
	assert(p.detail.total==1 and p.detail.points[1].position[2]==2 and p.detail.points[1].weights.Rock==.75)
	t.set_tool{revision=p.revision,pcg={index=1,channel="Moss",weight=.25,strength=.5}}`)
	if value("Weight") != "0.25" || value("Strength") != "0.5" {
		t.Fatal("missing MCP field edit")
	}
	click("pcgWrite")
	if w.session.Mesh.Positions[12].Y() != 1 || w.session.Mesh.Weights["Moss"][12] != .125 {
		t.Fatalf("write %+v", w.pcg)
	}
	click("undo")
	if w.session.Mesh.Positions[12].Y() != 0 || len(w.session.Layer(1).Operations) != 0 {
		t.Fatal("point write not one undo")
	}
	click("redo")
	reopen()
	if value("Min") != "-1 -3 -1" || value("Max") != "1 3 1" || value("Position") != "0 2 0" || value("Strength") != "0.5" {
		t.Fatalf("lost source settings %+v", w.pcg)
	}
	submit("pcgPosition", "0 4 0")
	run(`local i=t.inspector()
	assert(i.pcg.row.position[2]==4)
	t.tool_action{revision=i.revision,action="writePoints"}`)
	if len(w.session.Layer(1).Operations) != 1 || w.session.Mesh.Positions[12].Y() != 2 {
		t.Fatal("replacement appended or had no effect")
	}
	reopen()
	if value("Position") != "0 4 0" {
		t.Fatal("edited point did not round-trip")
	}
	run(`local d=t.current()
	local o=t.inspect{detail='operation',layer=2,index=1}.detail.operation
	assert(o.pcgGroup=='Bluff' and o.pointBounds.min[2]==-3 and o.pointWrites[1].position[2]==4)
	local q=t.query{layer=2,subpriority=10,min=o.pointBounds.min,max=o.pointBounds.max,channels={'Rock','Moss'}}
	q.label=o.pcgGroup
	q.strength=.5
	q.points[1].position[2]=2
	q.points[1].weights={Rock=.75,Moss=.25}
	local r=t.write(q)
	t.apply{revision=r.revision}`)
	reopen()
	if value("Position") != "0 2 0" || w.session.Mesh.Positions[12].Y() != 1 {
		t.Fatal("headless-compatible write missing from reopened controls")
	}
	click("pcgClear")
	if len(w.session.Layer(1).Operations) != 0 {
		t.Fatal("clear did not remove group")
	}
	click("undo")
	if w.session.Mesh.Positions[12].Y() != 1 {
		t.Fatal("clear lost undo")
	}
}

func TestTerrainPCGSpawnAndSafety(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	run := func(script string) { t.Helper(); inspectorRun(t, h, script) }
	submit("opSegments", "4")
	submit("opSize0", "8")
	submit("opSize2", "8")
	click("apply")
	click("toolpatch")
	submit("opRadius", "1")
	run(`t.set_tool{revision=t.inspector().revision,pcg={action='query',min={0,0,0},max={2,0,0},label='Steps',subpriority=1,channels={'Dirt'}}}`)
	submit("pcgOffset", "0 3 0")
	submit("pcgWeight", ".875")
	click("pcgWeightAll")
	click("pcgNext")
	if len(w.pcg.Rows) != 2 || w.pcg.Index != 2 || w.pcg.Rows[1].Weights["Dirt"] != .875 {
		t.Fatalf("batch edit %+v", w.pcg)
	}
	submit("pcgPosition", "2 2 0")
	click("pcgSpawn")
	if w.session.Mesh.Positions[12].Y() != 3 || w.session.Mesh.Positions[13].Y() != 2 {
		t.Fatalf("patch placement failed %+v", w.pcg)
	}
	click("pcgLoad")
	click("pcgRemove")
	run(`t.tool_action{revision=t.inspector().revision,action="spawnPoints"}`)
	if w.session.Mesh.Positions[12].Y() != 0 || w.session.Mesh.Positions[13].Y() != 2 {
		t.Fatal("patch rerun did not remove old samples")
	}
	click("undo")
	if w.session.Mesh.Positions[12].Y() != 3 || !w.pcg.stale(w.session) {
		t.Fatal("stale points not detected")
	}
	if w.commitPoints("spawnPoints") == nil {
		t.Fatal("stale point draft committed")
	}
	click("pcgReset")
	run(`t.set_tool{revision=t.inspector().revision,tool="mesh",settings={source={positions={{-1,0,-1},{0,0,1},{1,0,-1}},indices={0,1,2}},falloff=0}}`)
	submit("pcgLabel", "Ledge")
	click("pcgAdd")
	submit("pcgPosition", "-2 4 0")
	submit("pcgRotation", "0 15 0")
	submit("pcgScale", "1 2 1")
	click("pcgSpawn")
	if w.session.Mesh.Positions[11].Y() != 4 {
		t.Fatalf("mesh projection failed %v", w.session.Mesh.Positions[11])
	}
	click("loadOperation")
	click("pcgLoad")
	if w.pcg.Rows[0].Rotation == nil || w.pcg.Rows[0].Rotation.Y() != 15 || w.pcg.Rows[0].Scale.Y() != 2 {
		t.Fatal("lost per-point transform")
	}
	click("pcgSpawn")
	if w.session.Mesh.Positions[11].Y() != 4 {
		t.Fatal("repeated mesh spawn accumulated transform")
	}
	click("loadOperation")
	before := w.TerrainInspector()
	for _, in := range []automation.TerrainPCGInput{{Index: new(0)}, {Scale: []matrix.Float{1, 0, 1}}, {Position: []matrix.Float{1, 2}}, {Channel: new("Dirt"), Weight: new(matrix.Float(-1))}} {
		if w.SetTerrainTool(automation.TerrainToolInput{Revision: before["revision"].(string), PCG: &in}) == nil || !reflect.DeepEqual(before, w.TerrainInspector()) {
			t.Fatal("invalid edit changed inspector")
		}
	}
	if err := w.TerrainToolAction(before["revision"].(string), "previewUpdate"); err != nil {
		t.Fatal(err)
	}
	if err := w.commitPoints("clearGroup"); err == nil || w.preview == nil || !w.previewFromAutomation {
		t.Fatal("panel overrode active automation preview")
	}
	click("cancel")
}
