package css

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func TestCheckboxMenuActivation(t *testing.T) {
	host := engine.NewHost("checkbox menu", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	host.UILateUpdater = engine.NewUpdater()
	man := &ui.Manager{Host: host}
	man.Group.Attach(host)
	doc := document.DocumentFromHTMLString(man, `<input id="toggle" type="CHECKBOX">
		<label id="label" for="toggle">Menu</label><nav id="menu"><button>Home</button></nav>`, nil, nil)
	toggle, _ := doc.GetElementById("toggle")
	label, _ := doc.GetElementById("label")
	menu, _ := doc.GetElementById("menu")
	sheet := style.StyleSheet{}
	sheet.Add(`nav{display:none} #toggle:checked ~ nav{display:flex}`, style.OriginAuthor, "")
	doc.SetupStyle(sheet, host, Stylizer{})

	assertOpen := func(step string, want bool) {
		t.Helper()
		// A native checkbox queues its change event for the late UI update.
		host.UILateUpdater.Update(0)
		if errs := menu.Stylizer.ProcessPendingStyle(menu.UI.Layout()); len(errs) != 0 {
			t.Fatal(errs)
		}
		if checked, visible := toggle.UI.ToCheckbox().IsChecked(), menu.UI.IsActive(); checked != want || visible != want {
			t.Fatalf("%s: checkbox checked=%t, menu visible=%t, want %t for both", step, checked, visible, want)
		}
	}
	assertOpen("initial", false)
	label.UI.ExecuteEvent(ui.EventTypeClick)
	assertOpen("label click", true)
	if doc.FocusedUI() != toggle.UI {
		t.Fatal("clicking the label did not focus its checkbox")
	}
	if err := doc.HandleKey("Enter"); err != nil {
		t.Fatal(err)
	}
	assertOpen("Enter", true)
	if err := doc.HandleKey("Space"); err != nil {
		t.Fatal(err)
	}
	assertOpen("Space", false)
}
