package ui

import (
	"runtime"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestSelectPopupBounds(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		x, y, width, menuHeight float32
		want                    [4]float32
	}{
		{"below", 15, 10, 90, 60, [4]float32{15, 42, 90, 60}},
		{"above", 15, 110, 90, 60, [4]float32{15, 46, 90, 60}},
		{"clip to larger side", 15, 50, 90, 200, [4]float32{15, 82, 90, 68}},
		{"right edge", 160, 10, 90, 60, [4]float32{110, 42, 90, 60}},
		{"wide field", -50, 10, 300, 60, [4]float32{0, 42, 200, 60}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x, y, w, h := selectPopupBounds(tc.x, tc.y, tc.width, 28, tc.menuHeight, 200, 150)
			if got := [4]float32{x, y, w, h}; got != tc.want {
				t.Fatalf("popup bounds %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSelectCaptionInsets(t *testing.T) {
	man := &Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	// The select and its children hold only weak references to the manager.
	defer runtime.KeepAlive(man)
	man.Host.WorkGroup().Init()
	sel := man.Add().ToSelect()
	sel.Init("", []SelectOption{{Name: "One"}, {Name: "Two", Disabled: true}})
	sel.layout.SetPadding(38, 0, 10, 0)
	sel.layout.Scale(200, 28)
	caption := sel.Caption()
	layout := caption.Base().Layout()
	check := func(width float32) {
		t.Helper()
		layout.Stylizer.ProcessStyle(layout)
		if layout.Offset().X() != 38 || caption.MaxWidth() != width {
			t.Fatalf("caption inset %g, width %g, want 38 and %g", layout.Offset().X(), caption.MaxWidth(), width)
		}
	}
	withArrow := max(float32(1), 150-22*man.Host.UIScale())
	check(withArrow)
	sel.SetNativeArrow(false)
	check(150)
	sel.SetNativeArrow(true)
	check(withArrow)
	sel.Base().ToPanel().SetCSSDisplay(CSSDisplayInlineBlock)
	caption.Base().cleanDirty()
	sel.Base().ToPanel().layoutHTMLChildren(matrix.Vec2{})
	if caption.Base().dirty() != DirtyTypeNone {
		t.Fatal("HTML flow resized a caption already sized by the select")
	}
	if !rendering.HasUIScaleOverride() {
		man.Host.Window.SetUIScaleOverride(2)
		check(106)
		if sel.rowHeight() != 52 {
			t.Fatal("dropdown rows did not follow the scale change")
		}
	}
}
