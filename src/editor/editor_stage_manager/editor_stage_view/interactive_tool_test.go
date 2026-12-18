package editor_stage_view

import (
	"testing"

	"kaijuengine.com/platform/hid"
)

type testViewportOwner struct{}

func (testViewportOwner) UpdateViewportTool(*StageView) bool { return true }

type testInteractiveTool struct {
	testViewportOwner
	stopped int
}

type brushTool struct {
	testInteractiveTool
	layer, brush string
}

func (b *brushTool) ViewportToolControls() ToolControls {
	return ToolControls{SelectionBound: true}
}

func (b *brushTool) ViewportToolResume() func() InteractiveViewportTool {
	layer, brush := b.layer, b.brush
	return func() InteractiveViewportTool {
		return &brushTool{layer: layer, brush: brush}
	}
}

type strokeEdit struct{ value, deleted int }

func (e *strokeEdit) Redo()   { e.value = 2 }
func (e *strokeEdit) Undo()   { e.value = 0 }
func (e *strokeEdit) Delete() { e.deleted++ }
func (e *strokeEdit) Exit()   {}

func TestToolStrokeAndRestore(t *testing.T) {
	v, _ := gizmoTestView(ToolStateRotate)
	h := v.transformMan.history
	b := &brushTool{layer: "top", brush: "ink"}
	edit := &strokeEdit{}
	if v.BeginToolStroke(edit) || !v.BeginInteractiveTool(b) || v.TransformToolState() != ToolStateNone {
		t.Fatal("failed to acquire exclusive ownership")
	}
	h.BeginTransaction()
	if v.BeginToolStroke(edit) {
		t.Fatal("captured nested history")
	}
	h.CancelTransaction()
	if !v.BeginToolStroke(edit) || v.BeginToolStroke(edit) || v.InteractiveToolResume() != nil {
		t.Fatal("stroke should prevent nesting and suspension")
	}
	m := &v.host.Window.Mouse
	m.SetPosition(400, 300, 800, 600)
	m.ForceHeld(hid.MouseButtonLeft)
	edit.value = 1
	v.updateToolStroke()
	if h.HasPendingChanges() || !v.ToolStrokeActive() {
		t.Fatal("premature commit")
	}
	edit.value = 2
	m.SetUp(hid.MouseButtonLeft)
	v.updateToolStroke()
	if !h.HasPendingChanges() || v.ToolStrokeActive() {
		t.Fatal("missing commit")
	}
	h.Undo()
	if edit.value != 0 || h.HasPendingChanges() {
		t.Fatal("stroke must be one undo")
	}
	h.Redo()
	if edit.value != 2 {
		t.Fatal("redo did not restore final value")
	}

	resume := v.InteractiveToolResume()
	b.brush = "changed"
	v.StopInteractiveTool()
	if v.TransformToolState() != ToolStateRotate || resume == nil || !resume() || resume() {
		t.Fatal("failed to restore prior transform or resume")
	}
	restored := v.toolOwner.(*brushTool)
	if restored.layer != "top" || restored.brush != "ink" || restored == b {
		t.Fatal("resume retained live tool instead of settings")
	}
	v.EnableTransformTool(ToolStateRotate)
	if v.TransformToolState() != ToolStateRotate {
		t.Fatal("explicit tool choice toggled off")
	}
}

func TestToolStrokeCancellation(t *testing.T) {
	for _, reason := range []string{"selection", "stop", "blur", "outside"} {
		t.Run(reason, func(t *testing.T) {
			v, _ := gizmoTestView(ToolStateScale)
			b := &brushTool{}
			edit := &strokeEdit{}
			if !v.BeginInteractiveTool(b) || !v.BeginToolStroke(edit) {
				t.Fatal("cannot start stroke")
			}
			edit.value = 1
			switch reason {
			case "selection":
				v.toolSelectionChanged()
			case "stop":
				v.StopInteractiveTool()
			case "blur":
				v.CancelToolStroke()
			case "outside":
				m := &v.host.Window.Mouse
				m.SetPosition(-1, 300, 800, 600)
				m.ForceHeld(hid.MouseButtonLeft)
				v.updateToolStroke()
			}
			if (reason == "selection" || reason == "stop") != (b.stopped == 1) {
				t.Fatal("unexpected mode lifetime")
			}
			v.StopInteractiveTool()
			if edit.value != 0 || edit.deleted != 1 || v.transformMan.history.HasPendingChanges() ||
				v.ToolStrokeActive() || b.stopped != 1 || v.TransformToolState() != ToolStateScale {
				t.Fatal("cancellation leaked a preview, history entry or tool")
			}
		})
	}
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
