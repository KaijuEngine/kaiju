package css

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
)

func TestAbsoluteInsetsAcrossStaticAncestor(t *testing.T) {
	host := engine.NewHost("absolute insets", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	manager := &ui.Manager{Host: host}
	doc := document.DocumentFromHTMLStringWithMode(manager, `<section><div><aside></aside></div></section>`, "", nil, nil, true)
	var sheet style.StyleSheet
	sheet.Add(`section {position: relative; width: 200px; height: 100px; box-sizing: border-box}
		div {width: 100px; height: 60px}
		aside {position: absolute; left: 10%; right: 10px; top: 5px; bottom: 15px; margin: 2px 4px}`, style.OriginAuthor, "")
	doc.SetupStyle(sheet, manager.Host, Stylizer{})
	block, parent, box := doc.GetElementsByTagName("section")[0], doc.GetElementsByTagName("div")[0], doc.GetElementsByTagName("aside")[0]
	apply := func(e *document.Element) {
		t.Helper()
		if errs := e.Stylizer.ProcessStyle(e.UI.Layout()); len(errs) > 0 {
			t.Fatal(errs)
		}
	}
	block.UI.Layout().SetBorder(2, 2, 2, 2)
	apply(block)
	apply(parent)
	apply(box)
	if got := box.UIPanel.CSSAbsoluteContainingBlock(); got != block.UIPanel {
		t.Fatalf("wrong absolute containing block")
	}
	check := func(got, want matrix.Vec2) {
		t.Helper()
		if !matrix.Vec2ApproxTo(got, want, 0.01) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	check(box.UI.Layout().PixelSize(), matrix.Vec2{158.4, 72})
	// With coincident centers the parent's top-left is 50px to the right
	// and 20px below the container's. Offsets use its parent's local space.
	block.UI.Entity().Transform.SetWorldPosition(matrix.Vec3{})
	parent.UI.Entity().Transform.SetWorldPosition(matrix.Vec3{})
	apply(box)
	offset := box.UI.Layout().InnerOffset()
	check(matrix.Vec2{offset.Left(), offset.Top()}, matrix.Vec2{-24.4, 11})
	parent.UIPanel.SetCSSTransform(matrix.Vec2{1, 1}, matrix.Vec2{}, true)
	if box.UIPanel.CSSAbsoluteContainingBlock() != parent.UIPanel {
		t.Fatal("an identity transform must establish an absolute containing block")
	}
	parent.UIPanel.SetCSSTransform(matrix.Vec2{1, 1}, matrix.Vec2{}, false)
	if box.UIPanel.CSSAbsoluteContainingBlock() != block.UIPanel {
		t.Fatal("removing the transform must restore the outer containing block")
	}
}
