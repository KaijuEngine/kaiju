package mesh_terrain_workspace

import (
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
)

func TestTerrainStackInspector(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "4")
	click("apply")
	if err := w.operationAction("load"); err == nil {
		t.Fatal("loading the empty sculpt layer succeeded")
	}
	op := terrain.Operation{Tool: "heightSculpt", Radius: 3, Strength: 2, Brush: terrain.BrushOptions{SphereCenter: &matrix.Vec3{0, -20, 0}}}
	if err := w.session.Apply(op); err != nil {
		t.Fatal(err)
	}
	w.layerAction("group")
	// Select the child through its row and load the operation.
	rows := w.el("layers").Children
	child, parent := rows[3], rows[2]
	child.Children[1].UI.ExecuteEvent(ui.EventTypeClick)
	click("loadOperation")
	if !w.loaded || w.op.Brush.SphereCenter == w.session.Layer(2).Operations[0].Brush.SphereCenter {
		t.Fatal("inspector controls still refer to the live brush")
	}
	parent.Children[2].UI.ExecuteEvent(ui.EventTypeClick)
	if !strings.Contains(child.Children[2].Attribute("title"), "parent") {
		t.Fatal("inherited lock is not indicated")
	}
	child.Children[2].UI.ExecuteEvent(ui.EventTypeClick)
	if w.session.Active != 1 || !w.session.LayerLocked(2) {
		t.Fatal("failed unlock changed selection")
	}
	child.Children[1].UI.ExecuteEvent(ui.EventTypeClick)
	click("loadOperation")
	submit("opStrength", "7")
	if w.operationAction("update") == nil || w.session.Layer(2).Operations[0].Strength != 2 {
		t.Fatal("operation update bypassed inherited lock")
	}
	click("undo")
	if w.session.Active != 2 || w.session.LayerLocked(2) || w.loaded {
		t.Fatal("undo failed to restore selection or invalidate stale controls")
	}
	parent.Children[1].UI.ExecuteEvent(ui.EventTypeClick)
	submit("layerOpacity", "0")
	if !child.HasClass("muted") || !strings.Contains(child.Children[0].Attribute("title"), "parent") {
		t.Fatal("zero opacity on a parent did not dim its children")
	}
	submit("layerOpacity", "1")
	if child.HasClass("muted") {
		t.Fatal("restoring opacity did not clear the inherited indicator")
	}
}

func TestTerrainReplaceOperation(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "4")
	click("apply")
	w.selectTool("attribute")
	click("apply")
	w.layerAction("add")
	w.selectTool("heightSculpt")
	submit("opMask", "Grass")
	click("apply")
	if len(w.session.Layer(2).Operations) != 1 || w.session.Layer(2).Operations[0].Mask != "Grass" {
		t.Fatal("expected a dependent sculpt operation")
	}
	w.el("layers").Children[2].Children[1].UI.ExecuteEvent(ui.EventTypeClick)
	click("loadOperation")
	w.selectTool("heightSculpt")
	before := w.session.Revision
	click("tryReplace")
	click("replaceOperation")
	if w.preview != nil || w.session.Revision != before || w.session.Layer(1).Operations[0].Tool != "attribute" {
		t.Fatal("replacement removed a mask needed by a downstream layer")
	}
	w.selectTool("paint")
	submit("opLabel", "Grass edges")
	if w.operationAction("update") == nil || w.tryTool(true) == nil {
		t.Fatal("Update allowed replacing an operation with a different tool")
	}
	click("tryReplace")
	if w.preview == nil || !w.previewRetool || w.preview.Layer(1).Operations[0].Tool != "paint" || w.session.Revision != before {
		t.Fatal("replacement preview changed the accepted source")
	}
	submit("opStrength", "0.25")
	if w.preview == nil || !w.previewRetool || w.preview.Layer(1).Operations[0].Strength != .25 {
		t.Fatal("replacement preview did not follow the inspector")
	}
	trial := w.preview
	rev := w.TerrainInspector()["revision"].(string)
	err := w.SetTerrainTool(automation.TerrainToolInput{Revision: rev, Settings: automation.Args{"channel": "New"}})
	if err == nil || w.preview != trial || w.TerrainInspector()["revision"] != rev {
		t.Fatal("an invalid live edit discarded or changed the artist's replacement preview")
	}
	click("apply")
	got := w.session.Layer(1).Operations
	if len(got) != 1 || got[0].Tool != "paint" || got[0].Label != "Grass edges" || got[0].Strength != .25 || !w.loaded || w.preview != nil || w.previewRetool {
		t.Fatal("replacement did not install the new tool as one loaded operation")
	}
	click("undo")
	if w.session.Layer(1).Operations[0].Tool != "attribute" || len(w.session.Layer(2).Operations) != 1 {
		t.Fatal("replacement undo changed downstream edits")
	}
	click("redo")
	if w.session.Layer(1).Operations[0].Tool != "paint" {
		t.Fatal("replacement redo failed")
	}
	click("tryReplace")
	click("cancel")
	click("preview")
	if w.preview == nil || w.previewReplace || w.previewRetool || len(w.preview.Layer(1).Operations) != 2 {
		t.Fatal("a discarded replacement changed the next append preview")
	}
}

func TestTerrainReplaceToolAction(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "4")
	click("apply")
	w.selectTool("heightSculpt")
	click("apply")
	if err := w.operationAction("hide"); err != nil {
		t.Fatal(err)
	}
	h := inspectorMCP(w)
	run := func(script string) { t.Helper(); inspectorRun(t, h, script) }
	run(`t.set_tool{revision=t.inspector().revision,tool="noise",settings={label="Relief",strength=2}}`)
	run(`t.tool_action{revision=t.inspector().revision,action="previewReplace"}`)
	run(`local i=t.inspector()
 assert(i.replace and i.previewAction=="previewReplace" and not i.loaded)
 local op=t.trial().layers[2].operations[1]
 assert(op.hidden and op.label=="Relief" and op.tool=="noise")
 assert(t.current().layers[2].operations[1].tool=="heightSculpt")`)
	for _, action := range []string{"apply", "update"} {
		if w.TerrainToolAction(w.TerrainInspector()["revision"].(string), action) == nil || w.preview == nil {
			t.Fatalf("%s accepted an explicit replacement preview", action)
		}
	}
	run(`t.set_tool{revision=t.inspector().revision,settings={strength=4}}`)
	run(`assert(t.inspector().previewAction=="previewReplace" and t.trial().layers[2].operations[1].strength==4)
 t.tool_action{revision=t.inspector().revision,action="replace"}`)
	run(`local i=t.inspector()
 assert(i.loaded and not i.trial and not i.previewAction)
 assert(t.current().layers[2].operations[1].hidden)
 t.set_tool{revision=i.revision,settings={strength=3}}`)
	run(`t.tool_action{revision=t.inspector().revision,action="previewUpdate"}`)
	run(`local i=t.inspector()
 assert(i.previewAction=="previewUpdate" and t.trial().layers[2].operations[1].strength==3)
 t.tool_action{revision=i.revision,action="update"}`)
	if op := w.session.Layer(1).Operations[0]; op.Tool != "noise" || op.Strength != 3 || !op.Hidden {
		t.Fatal("subsequent normal update failed or changed row visibility")
	}
}
