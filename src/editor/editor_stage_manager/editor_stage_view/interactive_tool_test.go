package editor_stage_view

import (
	"kaijuengine.com/platform/hid"
	"testing"
)

type testViewportOwner struct{}

func (testViewportOwner) UpdateViewportTool(*StageView) bool { return true }

type testInteractiveTool struct {
	testViewportOwner
	stopped int
}

func (*testInteractiveTool) ViewportToolLabel() string { return "Test" }
func (t *testInteractiveTool) StopViewportTool()       { t.stopped++ }

func TestInteractiveViewportOwnership(t *testing.T) {
	var v StageView
	v.transformMan.manager = &v.manager
	tool := &testInteractiveTool{}
	if v.BeginInteractiveTool(tool) {
		t.Fatal("activated outside an open viewport")
	}
	v.open = true
	busy, _ := gizmoTestView(ToolStateMove)
	gizmoInput(busy, 400, 300, hid.MousePress)
	if !busy.IsManipulatingGizmo() || busy.BeginInteractiveTool(tool) {
		t.Fatal("interrupted an active transform")
	}
	v.SetViewportToolOwner(testViewportOwner{})
	v.StopInteractiveTool()
	if v.BeginInteractiveTool(tool) {
		t.Fatal("replaced the workspace's existing viewport owner")
	}
	v.ClearViewportToolOwner(testViewportOwner{})
	if !v.BeginInteractiveTool(tool) || v.InteractiveToolLabel() != "Test" || v.BeginInteractiveTool(tool) {
		t.Fatal("expected exclusive ownership")
	}
	v.StopInteractiveTool()
	v.StopInteractiveTool()
	if tool.stopped != 1 || v.InteractiveToolLabel() != "" || v.toolOwner != nil {
		t.Fatal("failed to release ownership exactly once")
	}
	if !v.BeginInteractiveTool(tool) {
		t.Fatal("could not reactivate")
	}
	v.SetViewportToolOwner(testViewportOwner{})
	if tool.stopped != 2 || v.toolOwner != (testViewportOwner{}) {
		t.Fatal("workspace switch did not retire previous tool")
	}
}
