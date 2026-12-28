package mesh_terrain_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/platform/hid"
)

func TestTerrainLifecycleDefaults(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	experimental := []string{"pattern", "duplicate", "arrow", "stairs", "lattice", "patch"}
	check := func(hidden bool) {
		t.Helper()
		for _, name := range experimental {
			if w.el("tool"+name).HasClass("hidden") != hidden {
				t.Errorf("%s hidden should be %t", name, hidden)
			}
		}
	}
	check(true)
	inspectorRun(t, h, `local i=t.inspector()
assert(i.workspace.hideExperimental and i.workspace.acceptOnEscape and i.workspace.acceptOnExit)
t.set_tool{revision=i.revision,workspace={hideExperimental=false}}`)
	check(false)
	submit("opSegments", "3")
	click("preview")
	w.Host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
	w.view.update(0)
	if w.preview != nil || len(w.session.Mesh.Positions) != 16 {
		t.Fatal("default Escape did not accept the artist preview")
	}
	click("toolnoise")
	click("preview")
	w.Close()
	if len(w.session.Layer(1).Operations) != 1 {
		t.Fatal("exiting the mode did not accept the artist preview")
	}
	w.Open()
	w.mode.AcceptOnExit = false
	click("preview")
	w.Close()
	if len(w.session.Layer(1).Operations) != 1 || w.preview != nil {
		t.Fatal("disabled exit acceptance must discard the preview")
	}
}

func TestTerrainLifecycleExplicitReview(t *testing.T) {
	w, _, _ := inspectorControls(t)
	h := inspectorMCP(w)
	rev := w.session.Revision
	inspectorRun(t, h, `t.tool_action{revision=t.inspector().revision,action="preview"}`)
	if !w.previewFromAutomation || w.preview == nil {
		t.Fatal("missing handoff trial")
	}
	w.Host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
	w.view.update(0)
	if w.session.Revision != rev || w.preview != nil {
		t.Fatal("Escape committed a handed-off trial")
	}
	inspectorRun(t, h, `t.tool_action{revision=t.inspector().revision,action="preview"}`)
	w.Close()
	if w.session.Revision != rev {
		t.Fatal("exit committed a handed-off trial")
	}
	w.Open()
	draft := w.session.Clone()
	if err := draft.ApplyBase(defaultOperation("rectangle")); err != nil {
		t.Fatal(err)
	}
	if err := w.PreviewTerrain(draft); err != nil {
		t.Fatal(err)
	}
	if err := w.relaunchTool(); err == nil || w.proposal == nil {
		t.Fatal("relaunch interrupted a pending proposal")
	}
	w.Close()
	if w.session.Revision != rev || len(w.session.Mesh.Indices) != 0 {
		t.Fatal("exit accepted a pending proposal")
	}
}

func TestTerrainRelaunchLastTool(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	if w.relaunchTool() == nil {
		t.Fatal("empty workspace had a previous tool")
	}
	submit("opSegments", "4")
	click("apply")
	rev := w.session.Revision
	click("modeToggle")
	click("relaunchTool")
	if w.session.Active != 0 || !w.loaded || w.op.Tool != "rectangle" || w.op.Segments != 4 || w.session.Revision != rev {
		t.Fatal("relaunch failed to reselect the original terrain layer and operation")
	}
	submit("opSegments", "5")
	click("tryUpdate")
	if err := w.relaunchTool(); err == nil || w.preview == nil {
		t.Fatal("relaunch displaced a trial")
	}
	click("apply")
	click("toolinspect")
	inspectorRun(t, h, `local i=t.inspector()
assert(i.lastTool=="rectangle")
t.tool_action{revision=i.revision,action="relaunch"}`)
	if !w.loaded || w.op.Tool != "rectangle" || w.op.Segments != 5 || len(w.session.Layer(0).Operations) != 1 {
		t.Fatal("relaunch failed to restore updated settings")
	}
	click("undo")
	if w.relaunchTool() == nil || w.lastToolID() != "" {
		t.Fatal("relaunch reused an obsolete operation index")
	}
}

func TestTerrainSelectionSurvivesDiscardOnly(t *testing.T) {
	w := terrainCameraFixture(t)
	w.selectTool("inspect")
	v := &w.view
	if _, err := w.SetTerrainView(map[string]any{"selection": map[string]any{"mode": "face", "ids": []int{2}}}); err != nil {
		t.Fatal(err)
	}
	v.chooseEdit("delete", 0)
	if w.preview == nil || len(v.elements.IDs) != 0 {
		t.Fatal("preview reused original face IDs")
	}
	w.cancelTrial()
	if v.elements.Mode != "face" || !slices.Equal(v.elements.IDs, []int{2}) {
		t.Fatal("lost the saved face on cancellation")
	}
	v.chooseEdit("delete", 0)
	if err := w.acceptToolPreview(); err != nil || len(v.elements.IDs) != 0 || len(w.session.Mesh.Indices) != 3 {
		t.Fatal("accepted change retained stale face IDs", err)
	}
}
