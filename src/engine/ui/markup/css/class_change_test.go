package css

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestFullLayoutClearsRemovedClassStyles(t *testing.T) {
	man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	man.Host.WorkGroup().Init()
	doc := document.DocumentFromHTMLString(man, `<!DOCTYPE html><div id="row" class="active">Folder</div>`, nil, nil)
	sheet := style.StyleSheet{}
	sheet.Add(`body { font-weight: 700; } .active { background-color: #393532; font-weight: 600; }`, style.OriginAuthor, "")
	doc.SetupStyle(sheet, man.Host, Stylizer{})
	row, _ := doc.GetElementById("row")
	check := func(want float32, face rendering.FontFace) {
		t.Helper()
		if errs := row.Stylizer.ProcessStyle(row.UI.Layout()); len(errs) != 0 {
			t.Fatal(errs)
		}
		if got := row.UIPanel.Color().A(); got != want {
			t.Fatalf("background alpha = %g, want %g", got, want)
		}
		if got := row.InnerLabel().FontFace(); got != face {
			t.Fatalf("font face = %q, want %q", got, face)
		}
	}
	check(1, rendering.FontSemiBold)
	doc.SetElementClasses(row, "inactive")
	check(0, rendering.FontBold)
}

func TestSubtreeStyleRefreshUpdatesRelativeSizes(t *testing.T) {
	doc := motionDocument(t, `<div id="row"><div id="child"></div></div><div id="other"></div>`, `
		#row { font-size: 12px }
		#row.selected { font-size: 20px }
		#child { font-size: 150%; padding-left: 1em }
		.selected #child { padding-right: 2em }
		.unrelated { font-size: 42px }`)
	row, _ := doc.GetElementById("row")
	child, _ := doc.GetElementById("child")
	other, _ := doc.GetElementById("other")
	doc.SetElementClassesWithoutApply(other, "unrelated")
	check := func(size, right float32, classes ...string) {
		t.Helper()
		doc.SetElementClassesWithoutApply(row, classes...)
		doc.ApplySubtreeStyles(row)
		for _, e := range []*document.Element{row, child} {
			if errs := e.Stylizer.ProcessPendingStyle(e.UI.Layout()); len(errs) != 0 {
				t.Fatal(errs)
			}
			if errs := e.Stylizer.ProcessStyle(e.UI.Layout()); len(errs) != 0 {
				t.Fatal(errs)
			}
		}
		closeMotion(t, child.CSSFontSize(), size)
		closeMotion(t, child.UI.Layout().Padding().Left(), size)
		closeMotion(t, child.UI.Layout().Padding().Right(), right)
		if other.CSSFontSize() == 42 {
			t.Fatal("subtree refresh rematched a sibling")
		}
	}
	check(18, 0)
	check(30, 60, "selected")
	check(18, 0)
}

func TestHoverAcrossSelectionChanges(t *testing.T) {
	doc := motionDocument(t, `<div id="row" class="item">Plugins</div>`, `
		.item { color: #d0cac6 }
		.item:hover { background-color: #393532; color: white }
		.item.selected { background-color: #38302c; color: #e7b4a5 }`)
	row, _ := doc.GetElementById("row")
	check := func(step, want string) {
		t.Helper()
		if errs := row.Stylizer.ProcessPendingStyle(row.UI.Layout()); len(errs) != 0 {
			t.Fatal(errs)
		}
		color := row.UIPanel.Color()
		got := color.Hex()
		if color.A() == 0 {
			got = "transparent"
		}
		if got != want {
			t.Fatalf("%s: background %s, want %s", step, got, want)
		}
	}
	row.UI.ExecuteEvent(ui.EventTypeEnter)
	check("hover", "#393532ff")
	doc.SetElementClasses(row, "item", "selected")
	check("select", "#38302cff")
	row.UI.ExecuteEvent(ui.EventTypeExit)
	check("leave selected row", "#38302cff")
	doc.SetElementClasses(row, "item")
	check("deselect after exit", "transparent")

	doc.SetElementClasses(row, "item", "selected")
	row.UI.ExecuteEvent(ui.EventTypeEnter)
	check("enter selected row", "#38302cff")
	doc.SetElementClasses(row, "item")
	check("deselect under pointer", "#393532ff")
	row.UI.ExecuteEvent(ui.EventTypeExit)
	check("leave unselected row", "transparent")
}
