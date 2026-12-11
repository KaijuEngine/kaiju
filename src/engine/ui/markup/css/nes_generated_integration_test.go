package css

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func TestNESButtonAfterTracksOwnerState(t *testing.T) {
	man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	man.Host.WorkGroup().Init()
	doc := document.DocumentFromHTMLString(man, `<i id="art"></i>`, nil, nil)
	owner, ok := doc.GetElementById("art")
	if !ok {
		t.Fatal("missing fixture")
	}
	sheet := style.StyleSheet{}
	sheet.Add(`i::after{content:"";width:1px;height:1px;box-shadow:4px 0 red}i:hover::after{box-shadow:6px 0 blue}`, style.OriginAuthor, "")
	doc.SetupStyle(sheet, man.Host, Stylizer{})
	generated := owner.Generated[1]
	if generated == nil {
		t.Fatal("CSS pseudo did not generate")
	}
	if errs := generated.Stylizer.ProcessStyle(generated.UI.Layout()); len(errs) != 0 {
		t.Fatal(errs)
	}
	if s := generated.UIPanel.BoxShadows(); len(s) != 1 || s[0].X != 4 {
		t.Fatalf("default shadow %v", s)
	}
	owner.UI.ExecuteEvent(ui.EventTypeEnter)
	if errs := generated.Stylizer.ProcessPendingStyle(generated.UI.Layout()); len(errs) != 0 {
		t.Fatal(errs)
	}
	if s := generated.UIPanel.BoxShadows(); len(s) != 1 || s[0].X != 6 {
		t.Fatalf("owner hover did not reach generated shadow: %v", s)
	}
	owner.UI.ExecuteEvent(ui.EventTypeExit)
	generated.Stylizer.ProcessPendingStyle(generated.UI.Layout())
	if s := generated.UIPanel.BoxShadows(); len(s) != 1 || s[0].X != 4 {
		t.Fatalf("state exit failed to restore shadow: %v", s)
	}
}
