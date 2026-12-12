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

func TestCheckboxAccentColor(t *testing.T) {
	host := engine.NewHost("checkbox accent", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	host.UILateUpdater = engine.NewUpdater()
	man := &ui.Manager{Host: host}
	man.Group.Attach(host)
	doc := document.DocumentFromHTMLString(man, `<div><input id="check" type="checkbox"><input type="radio" id="radio"></div>`, nil, nil)
	sheet := style.StyleSheet{}
	sheet.Add(`div { accent-color: #b44733 } #radio { accent-color: auto } .custom { accent-color: #008844 }`, style.OriginAuthor, "")
	doc.SetupStyle(sheet, host, Stylizer{})
	check, _ := doc.GetElementById("check")
	radio, _ := doc.GetElementById("radio")
	assert := func(el *document.Element, want string) {
		t.Helper()
		if errs := el.Stylizer.ProcessPendingStyle(el.UI.Layout()); len(errs) > 0 {
			t.Fatal(errs)
		}
		color, ok := el.UIPanel.AccentColor()
		if ok != (want != "") || ok && color.Hex() != want {
			t.Fatalf("got %s (explicit %t), want %q", color.Hex(), ok, want)
		}
	}
	assert(check.Parent.Value(), "#b44733ff")
	assert(check, "#b44733ff")
	assert(radio, "")
	doc.SetElementClasses(check, "custom")
	assert(check, "#008844ff")
	doc.SetElementClasses(check)
	assert(check, "#b44733ff")
}
