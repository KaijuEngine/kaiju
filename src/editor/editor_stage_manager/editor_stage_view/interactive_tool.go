package editor_stage_view

import (
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/platform/hid"
)

// ViewportToolControls is optional. Stage reads these controls once per
// activation, leaving legacy tools and other workspace owners unchanged.
type ViewportToolControls interface {
	ViewportToolControls() ToolControls
}

type ToolAction struct {
	Label    string
	Shortcut hid.KeyPress // optional, matched exactly against press edges
	Run      func()
}

type ToolControls struct {
	Toolbar, Details, Shelf []ToolAction
	// Overlay updates editor-only drawings even when the cursor leaves
	// the viewport. The tool releases its drawings in StopViewportTool.
	Overlay func(*StageView)
	// SelectionBound tools close when the target selection changes.
	SelectionBound bool
}

type interactiveSession struct {
	previous ToolState
	controls *ToolControls
	stroke   memento.Memento
}

// InteractiveControls returns immutable controls for the active session.
func (v *StageView) InteractiveControls() *ToolControls { return v.interactive.controls }

// InteractiveToolResume snapshots tool-specific settings for a related asset
// visit. Restore the Stage selection first. The factory must revalidate its
// target and return nil if it cannot be resumed. Never retain an open stroke.
func (v *StageView) InteractiveToolResume() func() bool {
	tool, ok := v.toolOwner.(interface {
		ViewportToolResume() func() InteractiveViewportTool
	})
	if !ok || v.ToolStrokeActive() {
		return nil
	}
	resume := tool.ViewportToolResume()
	if resume == nil {
		return nil
	}
	return func() bool {
		if !v.open || v.toolOwner != nil {
			return false
		}
		return v.BeginInteractiveTool(resume())
	}
}

func (v *StageView) toolSelectionChanged() {
	if c := v.interactive.controls; c != nil && c.SelectionBound {
		v.StopInteractiveTool()
	} else {
		v.CancelToolStroke()
	}
}

// BeginToolStroke takes ownership of a single mutable before/after memento
// for the left-button gesture. Preview changes only after this succeeds.
// Keep edits out of global history until release so cancelling cannot undo
// unrelated changes. A tool can discard a no-op via CancelToolStroke.
func (v *StageView) BeginToolStroke(edit memento.Memento) bool {
	_, active := v.toolOwner.(InteractiveViewportTool)
	h := v.transformMan.history
	if !active || edit == nil || v.ToolStrokeActive() || h == nil || h.IsInTransaction() || h.AreAdditionsLocked() {
		return false
	}
	v.interactive.stroke = edit
	return true
}

func (v *StageView) ToolStrokeActive() bool { return v.interactive.stroke != nil }

func (s *interactiveSession) cancelStroke() {
	if edit := s.stroke; edit != nil {
		s.stroke = nil
		edit.Undo()
		edit.Delete()
	}
}

func (v *StageView) CancelToolStroke() { v.interactive.cancelStroke() }

func (v *StageView) updateToolStroke() {
	win := v.host.Window
	m := &win.Mouse
	h := v.transformMan.history
	release := m.Released(hid.MouseButtonLeft)
	if (!release && !m.Held(hid.MouseButtonLeft)) ||
		!v.viewportContainsScreenPosition(m.ScreenPosition()) || h.IsInTransaction() || h.AreAdditionsLocked() {
		v.CancelToolStroke()
		return
	}
	v.toolOwner.UpdateViewportTool(v)
	if release && v.ToolStrokeActive() {
		h.Add(v.interactive.stroke)
		v.interactive.stroke = nil
	}
}
