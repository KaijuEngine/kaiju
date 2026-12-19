package markup

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func TestInputOverflow(t *testing.T) {
	for _, doctype := range []string{"", "<!DOCTYPE html>"} {
		scene, _ := newSettledStyleScene(t, doctype+`
			<input id="box" value="C:/projects/example/build/lua-check/demo.lua">
			<input id="password" type="password">
			<input id="visible" type="text" style="overflow: visible">
			<input id="checkbox" type="checkbox">
			<input id="range" type="range">`, "input { width: 100px; height: 24px; }")
		for id, want := range map[string]ui.Overflow{
			"box":      ui.OverflowHidden,
			"password": ui.OverflowHidden,
			"visible":  ui.OverflowVisible,
			"checkbox": ui.OverflowVisible,
			"range":    ui.OverflowVisible,
		} {
			el, ok := scene.doc.GetElementById(id)
			if !ok {
				t.Fatalf("missing #%s", id)
			}
			if got := el.UIPanel.Overflow(); got != want {
				t.Errorf("doctype %q: #%s overflow = %v, want %v", doctype, id, got, want)
			}
		}
	}
}

func TestTextAreaViewportRespectsPadding(t *testing.T) {
	for _, doctype := range []string{"", "<!DOCTYPE html>"} {
		for _, padding := range []string{"9px 16px 12px 7px", "0"} {
			_, field := newSettledStyleScene(t, doctype+`<textarea id="box" placeholder="Notes"></textarea>`,
				"textarea { width: 200px; height: 80px; border: 2px solid black; padding: "+padding+"; }")
			list := field.UIPanel.Child(0)
			layout := field.UI.Layout()
			if got, want := list.Layout().PixelSize(), layout.ContentSize(); got != want {
				t.Errorf("doctype %q, padding %s: viewport size = %v, want %v", doctype, padding, got, want)
			}
			offset := list.Layout().Offset()
			if offset.X() != layout.Padding().Left() || offset.Y() != layout.Padding().Top() {
				t.Errorf("doctype %q, padding %s: viewport offset = %v, want top-left padding %v", doctype, padding, offset, layout.Padding())
			}
		}
	}
}

func TestButtonClickDestroysDocument(t *testing.T) {
	host := engine.NewHost("cancel overlay", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	manager := &ui.Manager{Host: host}
	var overlay *document.Document
	overlay = DocumentFromHTMLString(manager, `<!DOCTYPE html>
		<button id="create">Create</button>
		<button id="cancel" onclick="cancel">Cancel</button>`, "", nil,
		map[string]func(*document.Element){
			"cancel": func(*document.Element) { overlay.Destroy() },
		}, nil)
	cancel, _ := overlay.GetElementById("cancel")
	create, _ := overlay.GetElementById("create")
	cancel.UI.ExecuteEvent(ui.EventTypeDown)
	if overlay.FocusedUI() != cancel.UI {
		t.Fatal("Cancel did not receive focus on mouse down")
	}
	cancel.UI.ExecuteEvent(ui.EventTypeClick)
	create.UI.ExecuteEvent(ui.EventTypeMiss)
	if !cancel.UI.Entity().IsDestroyed() || overlay.FocusedUI() != nil {
		t.Fatal("Cancel should close the overlay and leave it without focus")
	}
	cancel.UI.Entity().ForceCleanup()
	if manager.Group.Focused() != nil {
		t.Fatal("the UI manager kept focus on a recycled button")
	}
}
