package document

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/platform/windowing"
)

func TestNESGeneratedBoxesNotDOMSiblings(t *testing.T) {
	root := NewHTML(`<div><span>A</span><span>B</span></div>`)
	owner := root.FindElementsByTag("div")[0]
	man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	man.Host.WorkGroup().Init()
	owner.UI = man.Add()
	owner.UIPanel = owner.UI.ToPanel()
	owner.UIPanel.Init(nil, ui.ElementTypePanel)
	d := Document{uiMan: man, Elements: []*Element{owner}}
	d.SetGeneratedRules(owner, "before", style.Inline(`content:""`))
	if owner.Generated[0] == nil {
		t.Fatal("content empty did not allocate generated box")
	}
	if len(owner.Children) != 2 || len(d.Elements) != 1 || len(root.FindElementsByTag("span")) != 2 {
		t.Fatal("generated box changed authored DOM")
	}
	d.SetGeneratedRules(owner, "before", nil)
	if owner.Generated[0] != nil {
		t.Fatal("content none retained generated box")
	}
}
