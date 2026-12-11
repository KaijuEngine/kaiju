package document_test

import (
	"os"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

// Observe the native paint setter's input without creating a GPU texture.
type lobbyFillProbe struct {
	properties.BackgroundColor
	values map[*document.Element][4]float32
}

func (p lobbyFillProbe) Process(panel *ui.Panel, e *document.Element, v style.Values, h *engine.Host) error {
	color, err := v[0].Color()
	if err == nil {
		p.values[e] = color.Resolve([4]float32{})
	}
	return err
}

func TestAdventureLobbyCSSHoverAndCompletion(t *testing.T) {
	data, err := os.ReadFile("testdata/motion-lobby.html")
	if err != nil {
		t.Fatal(err)
	}
	tree := document.NewHTML(string(data))
	source := tree.FindElementsByTag("style")[0].Children[0].Data
	script := tree.FindElementsByTag("script")[0].Children[0].Data
	old := document.LinkedPropertyMap["background-color"]
	probe := lobbyFillProbe{values: map[*document.Element][4]float32{}}
	document.LinkedPropertyMap["background-color"] = probe
	t.Cleanup(func() { document.LinkedPropertyMap["background-color"] = old })
	d := eventDocument(t, "<div id='menuPanel' class='lobbyPanel'><div id='btnOffline' class='lobbyButton'></div></div><script>"+script+"</script>", source)
	menu, _ := d.GetElementById("menuPanel")
	btn, _ := d.GetElementById("btnOffline")
	d.SetElementStyleProperty(menu, "display", "block")
	if menu.UIPanel.CSSOpacity() != 0 {
		t.Fatal("opening menu did not start its entrance")
	}
	btn.UI.ExecuteEvent(ui.EventTypeEnter)
	d.TickStyleTimeline(.035)
	mid := probe.values[btn][0]
	if mid <= 24./255 || mid >= 36./255 {
		t.Fatalf("hover midpoint %g", mid)
	}
	btn.UI.ExecuteEvent(ui.EventTypeExit)
	if probe.values[btn][0] != mid {
		t.Fatal("pointer reversal jumped")
	}
	d.TickStyleTimeline(.14)
	if v := probe.values[btn][0]; v != 24./255 {
		t.Fatalf("resting red %g", v)
	}
	btn.UI.ExecuteEvent(ui.EventTypeEnter)
	d.TickStyleTimeline(.14)
	d.DispatchQueuedMotionForTest()
	if v := probe.values[btn][0]; v != 36./255 {
		t.Fatalf("hover red %g", v)
	}
	if menu.Attribute("data-entrance") != "complete" {
		t.Fatal("lobby Lua completion did not run")
	}
}
