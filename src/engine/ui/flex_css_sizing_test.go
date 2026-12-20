package ui

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestCSSFlexAutoMargins(t *testing.T) {
	row := testLayoutUI(200, 100).ToPanel()
	row.SetCSSDisplay(CSSDisplayBlock)
	row.SetFlex()
	row.SetFlexJustify(FlexJustifyCenter)
	first := testLayoutUI(40, 20).ToPanel()
	last := testLayoutUI(40, 20).ToPanel()
	for _, child := range []*Panel{first, last} {
		child.SetCSSDisplay(CSSDisplayBlock)
		row.AddChild(child.Base())
		child.SetCSSWidth(40)
		child.SetCSSHeight(20)
	}
	check := func(x, y float32) {
		t.Helper()
		row.panelPostLayoutUpdate()
		if got := last.layout.CalcOffset(); !matrix.Vec2Approx(got, matrix.NewVec2(x, y)) {
			t.Fatalf("last item at %v, want (%g, %g)", got, x, y)
		}
	}
	last.SetCSSMarginAuto(0, true)
	last.SetCSSMarginAuto(1, true)
	last.SetCSSMarginAuto(3, true)
	check(160, 40)
	last.SetCSSMarginAuto(2, true)
	check(100, 40)
	row.SetFlexDirection(FlexDirectionColumnReverse)
	check(80, 30)
	row.SetFlexDirection(FlexDirectionRow)
	row.layout.ScaleWidth(80)
	check(40, 40)
}

func TestCSSFlexAutoCrossSize(t *testing.T) {
	root := buildPanel(ElementTypePanel, ContentFitNone, 400, 600)
	row := buildPanel(ElementTypePanel, ContentFitBoth, 1, 1)
	short := buildPanel(ElementTypePanel, ContentFitNone, 48, 20)
	tall := buildPanel(ElementTypePanel, ContentFitNone, 48, 50)
	root.ToPanel().AddChild(row)
	row.ToPanel().AddChild(short)
	row.ToPanel().AddChild(tall)
	for _, u := range []*UI{root, row, short, tall} {
		u.ToPanel().SetCSSDisplay(CSSDisplayBlock)
	}
	row.ToPanel().SetFlex()
	row.ToPanel().SetFlexAlignItems(FlexAlignStretch)
	row.Layout().SetPadding(12, 8, 12, 8)
	short.ToPanel().SetCSSHeight(20)
	tall.ToPanel().SetCSSHeight(50)
	runLayout(root, 8)
	if got := row.Layout().PixelSize(); !matrix.Vec2Approx(got, matrix.Vec2{400, 66}) {
		t.Fatalf("auto flex row size %v, want 400 x 66 including padding", got)
	}
	if got := short.Layout().PixelSize().Y(); !matrix.Approx(got, 20) {
		t.Fatalf("stretch changed explicit child height to %g", got)
	}
}

func TestCSSFlexRemeasuresPreferredWidth(t *testing.T) {
	row := testLayoutUI(200, 100).ToPanel()
	row.SetCSSDisplay(CSSDisplayBlock)
	row.SetFlex()
	first := testLayoutUI(1, 20).ToPanel()
	second := testLayoutUI(1, 20).ToPanel()
	for _, child := range []*Panel{first, second} {
		child.SetCSSDisplay(CSSDisplayBlock)
		row.AddChild(child.Base())
		child.SetCSSWidth(160)
	}
	row.panelPostLayoutUpdate()
	if got := first.layout.PixelSize().X(); !matrix.Approx(got, 100) {
		t.Fatalf("initial shrink = %g, want 100", got)
	}
	row.layout.ScaleWidth(400)
	first.SetCSSWidth(240)
	second.SetCSSWidth(160)
	row.panelPostLayoutUpdate()
	if got := first.layout.PixelSize().X(); !matrix.ApproxTo(got, 240, .001) {
		t.Fatalf("updated flex item width %g, want 240", got)
	}
	if got := second.layout.CalcOffset().X(); !matrix.ApproxTo(got, 240, .001) {
		t.Fatalf("next item starts at %g, want 240", got)
	}
}

func TestCSSFlexAlignsWithinUsedCrossSize(t *testing.T) {
	grid := buildPanel(ElementTypePanel, ContentFitHeight, 400, 1).ToPanel()
	sibling := buildPanel(ElementTypePanel, ContentFitNone, 200, 120).ToPanel()
	row := buildPanel(ElementTypePanel, ContentFitHeight, 200, 1).ToPanel()
	item := buildPanel(ElementTypePanel, ContentFitNone, 40, 20)
	for _, p := range []*Panel{grid, sibling, row, item.ToPanel()} {
		p.SetCSSDisplay(CSSDisplayBlock)
	}
	grid.SetGrid(2)
	grid.SetFlexAlignItems(FlexAlignStretch)
	grid.AddChild(sibling.Base())
	grid.AddChild(row.Base())
	row.AddChild(item)
	row.SetFlex()
	row.SetFlexAlignItems(FlexAlignCenter)
	row.SetFlexAlignContent(FlexAlignContentStart)
	row.SetMinHeight(42)
	row.layout.SetBorder(0, 2, 0, 0)
	sibling.SetCSSHeight(120)
	item.ToPanel().SetCSSHeight(20)
	check := func(height, offset float32) {
		t.Helper()
		runLayout(grid.Base(), 8)
		if got := row.layout.PixelSize().Y(); !matrix.ApproxTo(got, matrix.Float(height), .001) {
			t.Fatalf("flex row height %g, want %g", got, height)
		}
		if got := item.Layout().CalcOffset().Y(); !matrix.ApproxTo(got, matrix.Float(offset), .001) {
			t.Fatalf("child offset %g at row height %g, want %g", got, height, offset)
		}
	}
	check(120, 51)
	// The first row's stretched height must not persist as an intrinsic
	// contribution after the sibling shrinks. Only min-height remains.
	sibling.SetCSSHeight(16)
	check(42, 12)
}

func TestCSSFlexColumnAutoMainSize(t *testing.T) {
	root := buildPanel(ElementTypePanel, ContentFitNone, 340, 600)
	column := buildPanel(ElementTypePanel, ContentFitBoth, 1, 1)
	root.ToPanel().AddChild(column)
	root.ToPanel().SetCSSDisplay(CSSDisplayBlock)
	column.ToPanel().SetCSSDisplay(CSSDisplayBlock)
	column.ToPanel().SetFlex()
	column.ToPanel().SetFlexDirection(FlexDirectionColumn)
	column.ToPanel().SetGridGap(0, 12)
	for _, height := range []float32{80, 48} {
		child := buildPanel(ElementTypePanel, ContentFitNone, 40, height)
		child.ToPanel().SetCSSDisplay(CSSDisplayInline)
		column.ToPanel().AddChild(child)
		child.ToPanel().SetCSSHeight(height)
		if got := child.ToPanel().usedCSSDisplay(); got != CSSDisplayBlock {
			t.Fatalf("inline flex item display = %d, want block", got)
		}
	}
	runLayout(root, 8)
	if got := column.Layout().PixelSize().Y(); !matrix.Approx(got, 140) {
		t.Fatalf("auto column height = %g, want sum of item heights and gap", got)
	}
}

func TestNestedCSSFlexColumnKeepsPreferredHeight(t *testing.T) {
	drawer := buildPanel(ElementTypePanel, ContentFitNone, 300, 200).ToPanel()
	form := buildPanel(ElementTypePanel, ContentFitHeight, 300, 1).ToPanel()
	for _, panel := range []*Panel{drawer, form} {
		panel.SetCSSDisplay(CSSDisplayBlock)
		panel.SetFlex()
		panel.SetFlexDirection(FlexDirectionColumn)
	}
	drawer.AddChild(form.Base())
	form.SetGridGap(0, 4)
	for range 3 {
		field := buildPanel(ElementTypePanel, ContentFitNone, 200, 26).ToPanel()
		field.SetCSSDisplay(CSSDisplayBlock)
		field.SetCSSHeight(26)
		form.AddChild(field.Base())
	}
	list := buildPanel(ElementTypePanel, ContentFitNone, 300, 1)
	list.ToPanel().SetCSSDisplay(CSSDisplayBlock)
	list.Layout().SetFlexBasis(0, false)
	list.Layout().SetFlexGrow(1)
	drawer.AddChild(list)
	// The form can shrink when space is tight and must recover when it grows.
	for _, height := range []float32{200, 60, 300} {
		drawer.layout.ScaleHeight(height)
		runLayout(drawer.Base(), 10)
		if got, want := form.layout.PixelSize().Y(), min(height, 86); !matrix.ApproxTo(got, matrix.Float(want), .1) {
			t.Fatalf("form height %g in a %gpx drawer, want %g", got, height, want)
		}
	}
}

func TestCSSFlexDistributesFractionalRemainder(t *testing.T) {
	row := testLayoutUI(632, 20).ToPanel()
	row.SetCSSDisplay(CSSDisplayBlock)
	row.SetFlex()
	row.SetGridGap(2, 0)
	for range 24 {
		child := testLayoutUI(1, 20)
		row.AddChild(child)
		child.ToPanel().SetCSSDisplay(CSSDisplayBlock)
		child.Layout().SetFlexGrow(1)
		child.Layout().SetFlexBasis(0, false)
	}
	row.panelPostLayoutUpdate()
	// This line leaves 586 CSS pixels to distribute across 24 items.
	// The two widths are adjacent layout units measured in Chromium.
	for i, e := range row.entity.Children {
		child := FirstOnEntity(e)
		want := float32(24.421875)
		if i < 16 && i%2 == 0 {
			want = 24.40625
		}
		if got := child.Layout().PixelSize().X(); !matrix.ApproxTo(got, matrix.Float(want), .001) {
			t.Errorf("item %d width %g, want %g", i, got, want)
		}
	}
}

func TestCSSFlexReverseWrap(t *testing.T) {
	for _, tc := range []struct {
		name      string
		direction FlexDirection
		justify   FlexJustify
		want      [3]matrix.Vec2
	}{
		{"row start", FlexDirectionRowReverse, FlexJustifyStart, [3]matrix.Vec2{{60, 0}, {14, 0}, {60, 24}}},
		{"row end", FlexDirectionRowReverse, FlexJustifyEnd, [3]matrix.Vec2{{48, 0}, {2, 0}, {2, 24}}},
		{"column start", FlexDirectionColumnReverse, FlexJustifyStart, [3]matrix.Vec2{{0, 60}, {0, 14}, {24, 60}}},
		{"column end", FlexDirectionColumnReverse, FlexJustifyEnd, [3]matrix.Vec2{{0, 48}, {0, 2}, {24, 2}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			panel := testLayoutUI(100, 100).ToPanel()
			panel.SetCSSDisplay(CSSDisplayBlock)
			panel.SetFlex()
			panel.SetFlexDirection(tc.direction)
			panel.SetFlexJustify(tc.justify)
			panel.SetFlexWrap(FlexWrapWrap)
			panel.SetFlexAlignContent(FlexAlignContentStart)
			panel.SetGridGap(4, 4)
			for range tc.want {
				child := testLayoutUI(36, 20)
				child.ToPanel().SetCSSDisplay(CSSDisplayBlock)
				child.Layout().SetMargin(2, 0, 4, 0)
				if tc.direction == FlexDirectionColumnReverse {
					child.Layout().Scale(20, 36)
					child.Layout().SetMargin(0, 2, 0, 4)
				}
				panel.AddChild(child)
			}
			panel.panelPostLayoutUpdate()
			for i, e := range panel.entity.Children {
				if got := FirstOnEntity(e).Layout().CalcOffset(); !matrix.Vec2Approx(got, tc.want[i]) {
					t.Errorf("item %d offset = %v, want %v", i, got, tc.want[i])
				}
			}
		})
	}
}
