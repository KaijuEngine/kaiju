package css

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func TestDialogButtonCommands(t *testing.T) {
	host := engine.NewHost("dialog commands", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	host.UILateUpdater = engine.NewUpdater()
	man := &ui.Manager{Host: host}
	man.Group.Attach(host)
	doc := document.DocumentFromHTMLStringWithMode(man, `
		<button id="open" commandfor="venue" command="SHOW-MODAL">Venue</button>
		<form><button id="auto" commandfor="venue" command="show-modal">Auto</button></form>
		<dialog id="venue"><form method="dialog">
			<button id="close">Done</button>
			<button id="invoke" type="button" commandfor="venue" command="request-close">Cancel</button>
		</form></dialog>`, "", nil, nil, true)
	var sheet style.StyleSheet
	sheet.Add("dialog{display:block}dialog:not([open]){display:none}", style.OriginUserAgent, "")
	sheet.Add("button:focus{opacity:.5}", style.OriginAuthor, "")
	sheet.Add("dialog[open]{position:fixed;inset:0;margin:auto;width:288px;height:168px}", style.OriginAuthor, "")
	doc.SetupStyle(sheet, host, Stylizer{})
	get := func(id string) *document.Element {
		t.Helper()
		e, ok := doc.GetElementById(id)
		if !ok {
			t.Fatal("missing", id)
		}
		return e
	}
	dialog, opener := get("venue"), get("open")
	settle := func() {
		t.Helper()
		for _, e := range doc.Elements {
			if e.Stylizer.HasPendingStyle() {
				if errs := e.Stylizer.ProcessPendingStyle(e.UI.Layout()); len(errs) != 0 {
					t.Fatal(errs)
				}
			}
		}
	}
	settle()
	get("auto").UI.ExecuteEvent(ui.EventTypeClick)
	if dialog.HasAttribute("open") {
		t.Fatal("a form-owned auto button invoked its command")
	}
	for _, command := range []string{"request-close", "close", "submit"} {
		if command == "submit" {
			doc.FocusElement(opener)
			if err := doc.HandleKey("Enter"); err != nil {
				t.Fatal(err)
			}
		} else {
			opener.UI.ExecuteEvent(ui.EventTypeDown)
			opener.UI.ExecuteEvent(ui.EventTypeClick)
		}
		if !dialog.HasAttribute("open") || doc.FocusedUI() != get("close").UI {
			t.Fatal("show-modal failed to open the dialog and focus its first button")
		}
		settle()
		if offset := dialog.UI.Layout().InnerOffset(); offset.Left() != 0 || offset.Top() != 0 {
			t.Fatalf("modal centering retained an extra CSS inset: %v", offset)
		}
		if opener.UIPanel.CSSOpacity() != 1 || get("close").UIPanel.CSSOpacity() != .5 {
			t.Fatal("the :focus styles do not reflect the modal focus transfer")
		}
		closer := get("close")
		if command != "submit" {
			closer = get("invoke")
			closer.SetAttribute("command", command)
		}
		closer.UI.ExecuteEvent(ui.EventTypeClick)
		if dialog.HasAttribute("open") || doc.FocusedUI() != opener.UI {
			t.Errorf("%s failed to close the dialog and restore focus", command)
		}
		settle()
	}
}
