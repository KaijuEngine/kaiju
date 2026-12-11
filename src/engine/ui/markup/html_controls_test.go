package markup

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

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
