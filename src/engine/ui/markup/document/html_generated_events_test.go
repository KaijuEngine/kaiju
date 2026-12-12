package document

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/platform/windowing"
)

func TestNESGeneratedBindingsPreserveOwnerEvents(t *testing.T) {
	owner := NewHTML(`<div></div>`).FindElementsByTag("div")[0]
	man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	man.Host.WorkGroup().Init()
	owner.UI = man.Add()
	owner.UIPanel = owner.UI.ToPanel()
	owner.UIPanel.Init(nil, ui.ElementTypePanel)
	fired := 0
	id := owner.UI.AddEvent(ui.EventTypeDown, func() { fired++ })
	owner.UIEventIds[ui.EventTypeDown] = append(owner.UIEventIds[ui.EventTypeDown], id)
	d := Document{uiMan: man}
	d.SetGeneratedRules(owner, "before", style.Inline(`content:""`))
	owner.UI.ExecuteEvent(ui.EventTypeDown)
	if fired != 1 {
		t.Fatal("generated style binding removed authored owner event")
	}
}
