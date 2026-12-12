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
