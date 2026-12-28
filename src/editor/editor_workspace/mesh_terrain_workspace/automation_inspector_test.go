package mesh_terrain_workspace

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
	mt "kaijuengine.com/editor/mesh_terrain"
)

func TestLiveToolTemplates(t *testing.T) {
	w, _, _ := inspectorControls(t)
	h := inspectorMCP(w)
	for _, entry := range mt.Tools() {
		t.Run(entry.ID, func(t *testing.T) {
			inspectorRun(t, h, fmt.Sprintf(`local i=t.inspector()
local edit=t.tools{tool=%q}.template
t.set_tool{revision=i.revision, tool=edit.tool, settings=edit}`, entry.ID))
			if w.op.Tool != entry.ID || w.loaded || w.session.Dirty || w.preview != nil {
				t.Fatalf("unexpected inspector %v", w.TerrainInspector())
			}
			verifyInspectorFields(t, w)
			// A raw request from a second client must get the same control values
			// as the artist, including explicit false and zero settings.
			r, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"terrain.inspector"}`))
			if err != nil {
				t.Fatal(err)
			}
			info := r.Data.(automation.Args)["result"].(automation.Args)
			if info["tool"] != entry.ID || info["busy"] != false || info["layer"] != 1 {
				t.Fatal(info)
			}
			for _, f := range toolFields {
				if w.el("row" + f.ID).HasClass("hidden") {
					continue
				}
				settings := info["settings"].(automation.Args)
				if strings.HasPrefix(f.ID, "brush") {
					settings, _ = settings["brush"].(automation.Args)
				}
				name := key(f.ID)
				name = strings.ToLower(name[:1]) + name[1:]
				got := settings[name]
				want := fieldValue(&w.op, f.ID)
				if f.Kind == "select" {
					if got != w.el(f.ID).UI.ToSelect().Value() {
						t.Fatalf("bad select %s: %v", f.ID, got)
					}
				} else if want.Kind() != reflect.Pointer && !reflect.DeepEqual(got, want.Interface()) {
					t.Fatalf("setting %s: got %v want %v", f.ID, got, want)
				}
			}
		})
	}
}

func TestLiveToolInspectorTransactions(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	run := func(script string) { t.Helper(); inspectorRun(t, h, script) }
	reject := func(script, reason string) {
		t.Helper()
		before := w.TerrainInspector()
		raw, err := json.Marshal(automation.Args{"script": "local t=kaiju.terrain local i=t.inspector() " + script})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("%s: %v", script, err)
		}
		if !reflect.DeepEqual(before, w.TerrainInspector()) {
			t.Fatal("failed request changed inspector")
		}
	}
	submit("opSegments", "4")
	run(`local i=t.inspector()
assert(i.tool=="rectangle" and i.settings.segments==4 and i.operation==0)
t.set_tool{revision=i.revision,settings={size={12,1,12},label="Plateau"}}`)
	reject(`t.set_tool{revision=i.revision,settings={size={1,2}}}`, "3 coordinates")
	reject(`t.set_tool{revision=i.revision,settings={radius=9}}`, "not available")
	reject(`t.set_tool{revision=i.revision,tool="boolean",settings={mode="misspelled"}}`, "choice")
	reject(`t.set_tool{revision=i.revision,operation=1}`, "invalid operation")
	reject(`t.set_tool{revision=i.revision,tool="noise"} error("abort")`, "abort")
	run(`t.tool_action{revision=t.inspector().revision,action="preview"}`)
	run(`local d=t.current()
assert(t.inspector().trial and t.trial().vertices==25 and d.vertices==0)
assert(t.trial{detail="topology"}.detail.boundaryEdges==16 and t.inspect().vertices==0)`)
	reject(`t.set_tool{revision=i.revision,tool="noise"}`, "preview")
	run(`t.set_tool{revision=t.inspector().revision,settings={segments=6}}`)
	reject(`t.set_tool{revision=i.revision,settings={segments=-1}}`, "invalid")
	run(`assert(t.trial().vertices==49 and t.current().vertices==0)`)
	if w.el("opSegments").UI.ToInput().Text() != "6" {
		t.Fatal("trial controls did not refresh")
	}
	click("apply")
	run(`assert(t.current().active==2)
 t.set_tool{revision=t.inspector().revision,tool="heightSculpt",
 settings={label="Summit",strength=4,radius=3,brush={profile="linear",sphereCenter={0,-3,0}}}}`)
	old := w.TerrainInspector()["revision"]
	submit("opStrength", "2")
	reject(fmt.Sprintf(`t.tool_action{revision=%q,action="apply"}`, old), "stale inspector")
	run(`local i=t.inspector()
 assert(i.settings.strength==2 and i.settings.brush.sphereCenter[2]==-3)
 t.set_tool{revision=i.revision,settings={brush={profile="tip"}}}`)
	click("preview")
	run(`local i=t.inspector()
 local a=t.trial().layers[2].operations[1]
 assert(a.strength==2 and a.brush.profile=="tip" and a.brush.sphereCenter[2]==-3)
 t.tool_action{revision=i.revision,action="discard"}`)
	run(`t.tool_action{revision=t.inspector().revision,action="apply"}`)
	run(`t.set_tool{revision=t.inspector().revision,layer=2,operation=1,settings={strength=3}}`)
	run(`assert(t.inspector().loaded) t.tool_action{revision=t.inspector().revision,action="previewUpdate"}`)
	reject(`t.tool_action{revision=i.revision,action="apply"}`, "use update")
	run(`local i=t.inspector()
 assert(i.replace and t.trial().layers[2].operations[1].strength==3)
 t.tool_action{revision=i.revision,action="update"}`)
	click("undo")
	run(`assert(t.current().layers[2].operations[1].strength==2)`)
	click("redo")
	run(`assert(t.current().layers[2].operations[1].strength==3)
 t.set_tool{revision=t.inspector().revision,tool="spline",point=2,settings={points={{0,0,0},{1,2,3}}}}`)
	submit("point1", "4")
	run(`local i=t.inspector() assert(i.point==2 and i.settings.points[2][2]==4)`)
	reject(`t.set_tool{revision=i.revision,point=3}`, "invalid control point")
	reject(`t.set_tool{revision=i.revision,output=2,settings={outputs={{channel="road"}}}}`, "invalid weight output")
	run(`t.set_tool{revision=t.inspector().revision,tool="texture",settings={raster={width=2,height=2,values={1,0,.25,.75}}}}`)
	run(`local r=t.inspector{detail="raster",offset=2,limit=1}
	assert(r.detail.total==4 and #r.detail.values==1 and r.detail.values[1]==.25 and r.raster.width==2)`)
	reject(`return t.inspector{detail="source"}`, "no source")
}

func TestLiveToolMeshSelections(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	run := func(script string) { t.Helper(); inspectorRun(t, h, script) }
	run(`t.set_tool{revision=t.inspector().revision,tool="convert",vertex=2,face=1,sourceChannel="sand",
	settings={source={positions={{5,0,0},{5,0,1},{6,0,0}},indices={0,1,2},weights={sand={0,.5,0}}}}}`)
	run(`local i=t.inspector{detail="source"}
	assert(i.vertex==2 and i.face==1 and i.sourceChannel=="sand" and i.detail.vertices[2].weights.sand==.5)
	t.set_tool{revision=i.revision,settings={inputEdits={{kind="vertex",index=2,position={5,2,1}}}}}`)
	run(`local i=t.inspector{detail="source"}
	assert(i.vertex==2 and i.sourceChannel=="sand" and i.detail.vertices[2].position[2]==2)`)
	click("apply")
	run(`t.set_tool{revision=t.inspector().revision,tool="inspect",vertex=3,face=1}`)
	if w.el("inspectVertex").UI.ToInput().Text() != "3" {
		t.Fatal("surface vertex was not selected")
	}
	submit("inspectVertex", "2")
	run(`local i=t.inspector()
	assert(t.current().vertices==3 and i.vertex==2 and i.face==1 and t.sample{vertex=i.vertex}.position[2]==2)`)
	bad := 4
	if err := w.SetTerrainTool(automation.TerrainToolInput{Revision: w.inspectorState()["revision"].(string), Vertex: &bad}); err == nil || w.inspectVertex != 2 {
		t.Fatal("invalid surface vertex changed the selection")
	}
}

func TestLiveToolUncommittedControls(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	submit("opSegments", "8")
	click("apply")
	click("toolheightSculpt")
	submit("opLabel", "Peak")
	submit("opStrength", "3")
	click("apply")
	click("loadOperation")
	submit("opStrength", "5")
	inspectorRun(t, h, `local d=t.current()
	local changed=t.patch{revision=d.revision,edits={{op="settings",collision=true}}}
	t.apply{revision=changed.revision}`)
	inspectorRun(t, h, `local i=t.inspector()
	assert(i.loaded and i.settings.strength==5 and t.current().layers[2].operations[1].strength==3)`)
	if w.el("opStrength").UI.ToInput().Text() != "5" {
		t.Fatal("uncommitted controls lost")
	}
	inspectorRun(t, h, `local d=t.current()
	local changed=t.patch{revision=d.revision,edits={{op="update",targetLabel="Peak",strength=4}}}
	t.apply{revision=changed.revision}`)
	// The edited row has changed. Keep the settings available without
	// letting an old Update button overwrite the newly accepted values.
	click("updateOperation")
	inspectorRun(t, h, `local i=t.inspector()
	assert(not i.loaded and i.settings.strength==5 and t.current().layers[2].operations[1].strength==4)`)
}
