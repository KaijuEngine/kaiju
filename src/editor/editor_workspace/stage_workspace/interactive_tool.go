package stage_workspace

import (
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

// Each strip belongs to its existing panel. Do not rebuild the shelf or
// inspector when switching modes: filter, scroll, pin and drafts stay put.
type toolStrip struct {
	doc *document.Document
	row *document.Element
}

type interactiveToolUI struct {
	controls                *editor_stage_view.ToolControls
	toolbar, details, shelf toolStrip
	focus                   *ui.UI
}

func (t *interactiveToolUI) init(w *StageWorkspace) {
	strip := func(doc *document.Document, id string) toolStrip {
		el, _ := doc.GetElementById(id)
		el.UI.Hide()
		el.Children[0].UI.Hide()
		return toolStrip{doc, el}
	}
	t.toolbar = strip(w.Doc, "toolToolbar")
	t.details = strip(w.detailsDoc, "toolDetails")
	t.shelf = strip(w.contentDoc, "toolShelf")
}

func (s toolStrip) bind(w *StageWorkspace, actions []editor_stage_view.ToolAction) {
	for i := len(s.row.Children) - 1; i > 0; i-- {
		if w.UiMan.Group.Focused() == s.row.Children[i].UI {
			w.UiMan.Group.Focus(nil)
		}
		s.doc.RemoveElementWithoutApplyStyles(s.row.Children[i])
	}
	session := w.stageView.InteractiveControls()
	for _, action := range actions {
		if action.Run == nil {
			continue
		}
		button := s.doc.DuplicateElementWithoutApplyStyles(s.row.Children[0])
		button.InnerLabel().SetText(action.Label)
		button.UI.AddEvent(ui.EventTypeClick, func() {
			if session == w.stageView.InteractiveControls() && !w.stageView.ToolStrokeActive() {
				action.Run()
			}
		})
		button.UI.Show()
	}
	s.doc.ApplySubtreeStyles(s.row)
	s.row.UI.SetVisibility(len(s.row.Children) > 1)
}

func (t *interactiveToolUI) sync(w *StageWorkspace) {
	controls := w.stageView.InteractiveControls()
	if controls != t.controls {
		group := &w.UiMan.Group
		if t.controls == nil {
			t.focus = group.Focused()
			group.Focus(nil)
		}
		t.controls = controls
		var c editor_stage_view.ToolControls
		if controls != nil {
			c = *controls
		}
		t.toolbar.bind(w, c.Toolbar)
		t.details.bind(w, c.Details)
		t.shelf.bind(w, c.Shelf)
		if controls == nil {
			if stop, ok := w.Doc.GetElementById("viewportToolStop"); ok && stop.UI == group.Focused() {
				group.Focus(nil)
			}
			if t.focus != nil && !t.focus.Entity().IsDestroyed() && w.isOpen && group.Focused() == nil {
				group.Focus(t.focus)
			}
			t.focus = nil
		}
	}
	if controls != nil {
		t.details.row.UI.SetVisibility(len(t.details.row.Children) > 1 && w.detailsUI.pinned == nil)
		t.shelf.row.UI.SetVisibility(len(t.shelf.row.Children) > 1 && !w.contentUI.collapsed)
	}
}

// ProcessToolShortcut runs before editor bindings. Escape always belongs to
// Stage and Space remains available for camera movement and the palette.
func (w *StageWorkspace) ProcessToolShortcut(kb *hid.Keyboard) bool {
	c := w.stageView.InteractiveControls()
	if c == nil || !w.isOpen || w.IsBlurred || w.IsFocusedOnInput() ||
		w.stageView.IsFlyCameraInputActive() || kb.HasMeta() || w.stageView.ToolStrokeActive() {
		return false
	}
	for _, p := range kb.KeyPresses() {
		if p.Key == hid.KeyboardKeyEscape || p.Key == hid.KeyboardKeySpace {
			return false
		}
		if paint := w.tileUI.active; paint != nil && paint.shortcut(p) {
			return true
		}
		for _, actions := range [][]editor_stage_view.ToolAction{c.Toolbar, c.Details, c.Shelf} {
			for _, a := range actions {
				if a.Shortcut != (hid.KeyPress{}) && p == a.Shortcut && a.Run != nil {
					a.Run()
					return true
				}
			}
		}
	}
	return false
}
