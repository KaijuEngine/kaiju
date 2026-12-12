/******************************************************************************/
/* layout_test.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func TestViewportHiddenScrollbarPreservesScrollRange(t *testing.T) {
	panel := testLayoutUI(200, 100).ToPanel()
	panel.SetCSSDisplay(CSSDisplayBlock)
	panel.DontFitContent()
	panel.PanelData().cssViewport = true
	content := testLayoutUI(100, 150)
	panel.AddChild(content)
	content.ToPanel().SetCSSDisplay(CSSDisplayBlock)
	content.Layout().Scale(100, 150)
	for _, state := range []struct {
		visible bool
		gutter  float32
	}{{true, 15}, {false, 0}, {true, 15}} {
		panel.SetScrollbarsVisible(state.visible)
		panel.panelPostLayoutUpdate()
		if got := panel.PanelData().cssGutter; got != state.gutter {
			t.Fatalf("visible=%t: gutter=%g, want %g", state.visible, got, state.gutter)
		}
		if got := panel.MaxScroll().Y(); got != 50 {
			t.Fatalf("visible=%t: scroll range=%g, want 50", state.visible, got)
		}
	}
}

func testLayoutUI(width, height float32) *UI {
	entity := engine.NewEntity(nil)
	target := &UI{
		entity:  *entity,
		elmType: ElementTypePanel,
		elmData: &panelData{
			minSize: matrix.NewVec2(-1, -1),
			maxSize: matrix.NewVec2(-1, -1),
		},
	}
	target.entity.AddNamedData(EntityDataName, target)
	target.layout.initialize(target)
	target.layout.Scale(width, height)
	return target
}

func TestLayoutIgnoresIneffectiveLocalScale(t *testing.T) {
	parent := testLayoutUI(4000, 4000)
	child := testLayoutUI(100, 100)
	parent.ToPanel().AddChild(child)
	l := child.Layout()
	l.Scale(100, 100)
	child.cleanDirty()
	// The difference exceeds the pixel tolerance but SetScale would drop it.
	if l.ScaleHeight(100.25) || l.ScaleWidth(100.25) || l.Scale(100.25, 100.25) || child.dirty() != DirtyTypeNone {
		t.Fatal("ineffective resize invalidated layout")
	}
	if !l.ScaleHeight(101) || child.dirty() != DirtyTypeResize {
		t.Fatal("a representable resize must still invalidate layout")
	}
}

func TestHTMLScrollReusesLayout(t *testing.T) {
	root := testLayoutUI(100, 100)
	panel := root.ToPanel()
	panel.SetCSSDisplay(CSSDisplayBlock)
	panel.DontFitContent()
	row := testLayoutUI(200, 250)
	fixed := testLayoutUI(20, 20)
	fixed.layout.SetPositioning(PositioningAbsolute)
	panel.AddChild(row)
	panel.AddChild(fixed)
	row.ToPanel().SetCSSDisplay(CSSDisplayBlock)
	row.layout.Scale(200, 250)
	stylizer := &pendingStyleTestStylizer{}
	row.layout.Stylizer = stylizer
	for _, u := range []*UI{root, row, fixed} {
		u.shaderData = &ShaderData{}
		u.render = func() {}
	}
	panel.panelPostLayoutUpdate()
	layoutFloating(&row.layout)
	layoutFloating(&fixed.layout)
	root.GenerateScissor()
	for _, u := range []*UI{root, row, fixed} {
		u.cleanDirty()
	}
	start := row.entity.Transform.WorldPosition()
	anchor := fixed.entity.Transform.WorldPosition()
	panel.SetScrollY(60)
	panel.SetScrollX(10)
	if !root.anyChildDirty() {
		t.Fatal("scroll did not schedule a clean")
	}
	root.Clean()
	if got := row.entity.Transform.WorldPosition().Subtract(start); !got.Equals(matrix.Vec3{-10, 60, 0}) {
		t.Fatalf("scroll translation = %v", got)
	}
	if !row.selfScissor().Equals(root.selfScissor()) || !fixed.entity.Transform.WorldPosition().Equals(anchor) {
		t.Fatal("scroll lost clipping or moved an absolute child")
	}
	before := row.entity.Transform.WorldPosition()
	panel.panelPostLayoutUpdate()
	layoutFloating(&row.layout)
	if row.dirty() != DirtyTypeNone || !row.entity.Transform.WorldPosition().Equals(before) {
		t.Fatal("full layout disagrees with scroll-only positioning")
	}
	panel.SetScrollY(300)
	root.Clean()
	if panel.ScrollY() != 150 {
		t.Fatalf("scroll was not clamped to the content, got %g", panel.ScrollY())
	}
	panel.ResetScroll()
	root.Clean()
	if !row.entity.Transform.WorldPosition().Equals(start) || root.anyChildDirty() || stylizer.layoutCalls != 0 {
		t.Fatal("scroll reset should restore the row without relayout")
	}
	root.SetDirty(DirtyTypeColorChange)
	row.Hide()
	panel.SetScrollY(20)
	if !dirtyRequiresLayout(root.dirty()) {
		t.Fatal("removing a row during a scroll must still update the scroll range")
	}
}

func TestLayoutClearStylesRemovesBoxModelSize(t *testing.T) {
	t.Parallel()

	target := testLayoutUI(10, 20)
	layout := target.Layout()

	layout.SetPadding(3, 2, 1, 4)
	layout.SetBorder(5, 7, 11, 13)

	if got := layout.PixelSize(); got.X() != 30 || got.Y() != 46 {
		t.Fatalf("padded and bordered size = %v, want [30 46]", got)
	}

	layout.ClearStyles()

	if got := layout.PixelSize(); got.X() != 10 || got.Y() != 20 {
		t.Fatalf("cleared size = %v, want [10 20]", got)
	}
	if got := layout.Padding(); got.X() != 0 || got.Y() != 0 || got.Z() != 0 || got.W() != 0 {
		t.Fatalf("padding after ClearStyles = %v, want zero", got)
	}
	if got := layout.Border(); got.X() != 0 || got.Y() != 0 || got.Z() != 0 || got.W() != 0 {
		t.Fatalf("border after ClearStyles = %v, want zero", got)
	}
}

func TestLayoutPaddingReapplyDoesNotAccumulateAfterClearStyles(t *testing.T) {
	t.Parallel()

	target := testLayoutUI(10, 20)
	layout := target.Layout()

	for range 3 {
		layout.ClearStyles()
		layout.SetPadding(3, 0, 0, 0)
	}

	if got := layout.PixelSize(); got.X() != 13 || got.Y() != 20 {
		t.Fatalf("reapplied padded size = %v, want [13 20]", got)
	}
}

func TestCSSFacingPanelSettersOnlyDirtyOnChange(t *testing.T) {
	t.Parallel()

	target := testLayoutUI(10, 20)
	panel := target.ToPanel()
	tests := []struct {
		name string
		set  func()
	}{
		{"min width", func() { panel.SetMinWidth(5) }},
		{"max width", func() { panel.SetMaxWidth(50) }},
		{"min height", func() { panel.SetMinHeight(6) }},
		{"max height", func() { panel.SetMaxHeight(60) }},
		{"aspect ratio", func() { panel.SetAspectRatio(2) }},
		{"border box", func() { panel.SetUsesBorderBox(true) }},
		{"grid template", func() { panel.SetGridTemplateColumns([]float32{10, -1}) }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			target.cleanDirty()
			test.set()
			if target.dirty() == DirtyTypeNone {
				t.Fatal("changed value did not dirty layout")
			}
			target.cleanDirty()
			test.set()
			if got := target.dirty(); got != DirtyTypeNone {
				t.Fatalf("unchanged value dirtied UI with type %d", got)
			}
		})
	}
}
