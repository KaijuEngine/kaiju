package mesh_terrain_workspace

import (
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/matrix"
)

func TestLiveTerrainPreset(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	run := func(script string) { t.Helper(); inspectorRun(t, h, script) }
	submit("opSegments", "7")
	click("presetToggle")
	w.el("presetName").UI.ToInput().SetTextWithoutEvent("Small")
	click("presetAdd")
	run(`local i=t.inspector()
 assert(i.presets[1].name=="Small" and t.current().vertices==0)
 t.set_tool{revision=i.revision,preset="Small",settings={segments=8}}`)
	if w.el("opSegments").UI.ToInput().Text() != "8" {
		t.Fatal(w.op)
	}
	run(`t.tool_action{revision=t.inspector().revision,action="addPreset",name="Medium",description="64 cells"}`)
	submit("opSegments", "10")
	click("presetLoad")
	if w.op.Segments != 8 || w.loaded || w.preview != nil {
		t.Fatal(w.op)
	}
	click("presetUp")
	run(`assert(t.current().presets[1].description=="64 cells")
 t.tool_action{revision=t.inspector().revision,action="updatePreset",preset="Medium",name="Default"}`)
	click("presetDelete")
	run(`assert(#t.current().presets==1)`)
	click("undo")
	run(`assert(t.current().presets[1].name=="Default")`)
	w.el("presets").UI.ToSelect().PickOptionByLabel("Default (Rectangle)")
	click("presetLoad")
	click("apply")
	run(`assert(t.current().vertices==81)`)
}

func TestLivePresetInput(t *testing.T) {
	w, click, _ := inspectorControls(t)
	h := inspectorMCP(w)
	run := func(script string) { t.Helper(); inspectorRun(t, h, script) }
	run(`t.set_tool{revision=t.inspector().revision,tool="heightmap",settings={raster={width=2,height=2,values={0,.5,1,.25}}}}`)
	run(`t.tool_action{revision=t.inspector().revision,action="addPreset",name="Grain"}`)
	click("tabSculpt")
	click("presetToggle")
	click("presetInput")
	run(`local i=t.inspector{detail="raster"}
		assert(i.tool=="offset" and i.detail.values[4]==.25)
		t.set_tool{revision=i.revision,tool="texture",inputPreset="Grain",settings={strength=.25}}`)
	run(`local i=t.inspector{detail="raster"}
		assert(i.tool=="texture" and i.settings.strength==.25 and i.detail.values[3]==1)`)
	run(`t.set_tool{revision=t.inspector().revision,tool="heightmap",settings={segments=3,raster={width=2,height=2,values={0,0,0,0}}}}`)
	click("preview")
	before := w.preview
	click("presetInput")
	if before == nil || w.preview == nil || before == w.preview || w.op.Raster.Values[3] != .25 || len(w.session.Mesh.Positions) != 0 {
		t.Fatal("reusing an input should replace just the trial")
	}
}

func TestLiveTerrainModeSettings(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	click("modeToggle")
	submit("modeGrid", "2")
	w.place(matrix.Vec3{3.5, 0, -1.1}, matrix.Vec3Up())
	inspectorRun(t, h, `local i=t.inspector()
 assert(i.workspace.grid==2 and i.settings.center[1]==4 and i.settings.center[3]==-2)
 t.set_tool{revision=i.revision,workspace={hideExperimental=true,allTools=true,shortLabels=true,acceptOnEscape=true,acceptOnExit=true},settings={segments=3}}`)
	if !w.el("toolarrow").HasClass("hidden") || w.el("paletteShapes").HasClass("hidden") || w.session.Dirty {
		t.Fatal("workspace visibility or history")
	}
	rev := w.inspectorState()["revision"].(string)
	if w.SetTerrainTool(automation.TerrainToolInput{Revision: rev, Workspace: automation.Args{"grid": -1}}) == nil || w.mode.Grid != 2 {
		t.Fatal("invalid grid accepted")
	}
	click("preview")
	if !w.finishModePreview(w.mode.AcceptOnEscape) || len(w.session.Mesh.Positions) != 16 {
		t.Fatal("Escape did not accept")
	}
	if err := w.PreviewTerrain(w.session.Clone()); err != nil {
		t.Fatal(err)
	}
	if w.finishModePreview(true) || w.proposal == nil {
		t.Fatal("automatically accepted a proposal")
	}
}

func TestLiveTerrainHLODLevels(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	click("profileToggle")
	submit("docGridSize", "4")
	submit("docStreamDistance", "100")
	submit("docHLODDistance", "20")
	click("hlodAdd")
	submit("hlod2CellSize", "12")
	submit("hlod2EdgeLength", "1.5")
	click("hlodAdd")
	click("hlodAdd")
	if w.el("hlod4Distance").UI.ToInput().Text() != "90" {
		t.Fatal(w.session.Doc.HLODLevels)
	}
	submit("hlod3Distance", "40")
	if w.el("hlod3Distance").UI.ToInput().Text() != "80" {
		t.Fatal("rejected edit left invalid HLOD distances")
	}
	submit("hlod4Distance", "95")
	inspectorRun(t, h, `local d=t.current()
 assert(#d.hlodLevels==3 and d.hlodLevels[1].cellSize==12 and d.hlodLevels[1].edgeLength==1.5)
 assert(d.hlodLevels[3].distance==95)
 local e=t.patch{revision=d.revision,edits={{op="settings",hlodLevels={{distance=50,cellSize=16,edgeLength=2}}}}}
 t.apply{revision=e.revision}`)
	if len(w.session.Doc.HLODLevels) != 1 || w.el("hlod2Distance").UI.ToInput().Text() != "50" {
		t.Fatal("MCP did not replace and refresh the hierarchy")
	}
	click("hlodRemove")
	if len(w.session.Doc.HLODLevels) != 0 || w.session.Doc.HLODDistance != 20 {
		t.Fatal("remove must preserve level one")
	}
	click("undo")
	submit("docHLODDistance", "0")
	if len(w.session.Doc.HLODLevels) != 0 || w.session.Doc.HLODDistance != 0 {
		t.Fatal("failed to disable HLOD")
	}
	click("undo")
	if len(w.session.Doc.HLODLevels) != 1 || w.session.Doc.HLODLevels[0].Distance != 50 {
		t.Fatal("undo did not restore levels")
	}
}

func TestLiveTerrainBuildProfile(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	click("profileToggle")
	submit("docGridSize", "8")
	submit("docHLODDistance", "256")
	submit("docHLODCellSize", "32")
	submit("docHLODEdgeLength", "4")
	submit("docSectionTriangleLimit", "32")
	w.el("profileName").UI.ToInput().SetTextWithoutEvent("Desktop")
	click("profileAdd")
	inspectorRun(t, h, `local d=t.current()
 assert(d.profiles[1].name=="Desktop" and d.profiles[1].gridSize==8 and d.profiles[1].sectionTriangleLimit==32)
 assert(d.profiles[1].hlodDistance==256 and d.profiles[1].hlodCellSize==32 and d.profiles[1].hlodEdgeLength==4)
 local e=t.patch{revision=d.revision,edits={{op="settings",gridSize=4,sectionTriangleLimit=16,hlodDistance=100,hlodCellSize=64,hlodEdgeLength=8},{op="profile",action="add",name="Mobile"}}}
 t.apply{revision=e.revision}`)
	if w.el("docGridSize").UI.ToInput().Text() != "4" || w.el("docHLODDistance").UI.ToInput().Text() != "100" ||
		w.el("docHLODCellSize").UI.ToInput().Text() != "64" || w.el("docHLODEdgeLength").UI.ToInput().Text() != "8" {
		t.Fatal("profile not refreshed")
	}
	click("buildProfileLoad")
	inspectorRun(t, h, `local d=t.current() assert(d.gridSize==8 and #d.profiles==2)
 assert(d.hlodDistance==256 and d.hlodCellSize==32 and d.hlodEdgeLength==4)
 local e=t.patch{revision=d.revision,edits={{op="profile",action="load",name="Mobile"},{op="profile",action="delete",name="Desktop"}}}
 t.apply{revision=e.revision}`)
	if w.session.Doc.SectionTriangleLimit != 16 || w.profileName != "Mobile" {
		t.Fatal(w.session.Doc.Profiles)
	}
	click("undo")
	if len(w.session.Doc.Profiles) != 2 {
		t.Fatal("profile undo")
	}
}
