package ui

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

type nesPercentageWidthStylizer struct{ width float32 }

func TestCSSFractionalGridTracks(t *testing.T) {
	grid := testLayoutUI(1072, 20).ToPanel()
	grid.SetCSSDisplay(CSSDisplayBlock)
	for _, tc := range []struct {
		width  float32
		tracks []float32
		want   []float32
	}{
		{1072, []float32{-2, -1}, []float32{714.65625, 357.34375}},
		{100, []float32{-1, -1, -1, -1, -1, -1}, []float32{16.65625, 16.671875, 16.65625, 16.671875, 16.671875, 16.65625}},
		{91, []float32{-.2, -.3}, []float32{18.1875, 27.3125}},
	} {
		grid.SetGridTemplateColumns(tc.tracks)
		if got := grid.computeGridColumnWidths(tc.width, 0); !slices.Equal(got, tc.want) {
			t.Errorf("tracks %v in %gpx = %v, want %v", tc.tracks, tc.width, got, tc.want)
		}
	}
}

func TestCSSGridAnonymousWhitespaceAndImplicitColumn(t *testing.T) {
	grid := testLayoutUI(120, 80).ToPanel()
	grid.PanelData().cssPaint = true
	grid.SetCSSDisplay(CSSDisplayBlock)
	grid.SetGrid(0)
	if grid.GridColumns() != 1 || grid.GridGap() != (matrix.Vec2{}) {
		t.Fatalf("implicit grid has %d columns and gap %v", grid.GridColumns(), grid.GridGap())
	}
	grid.SetGridTemplateColumns([]float32{-1, -1})
	first := testLayoutUI(60, 20)
	space := testLayoutUI(1, 1)
	space.elmType, space.elmData = ElementTypeLabel, &labelData{text: " \n "}
	second := testLayoutUI(60, 20)
	for _, u := range []*UI{first, space, second} {
		grid.AddChild(u)
	}
	grid.panelPostLayoutUpdate()
	if got := second.Layout().CalcOffset(); got != (matrix.Vec2{60, 0}) {
		t.Fatalf("second grid item offset = %v, want [60 0]", got)
	}
	grid.SetFlex()
	if items := grid.collectFlexItems(&flexScratch{}, grid.PanelData(), true, 120); len(items) != 2 {
		t.Fatalf("flex container has %d items, want 2", len(items))
	}
}

func TestCSSGridAutoFill(t *testing.T) {
	grid := testLayoutUI(340, 120).ToPanel()
	grid.SetCSSDisplay(CSSDisplayBlock)
	grid.SetGridAutoFill(100)
	grid.SetGridGap(10, 10)
	grid.Base().Layout().SetPadding(10, 0, 10, 0)
	grid.AddChild(testLayoutUI(10, 10))
	for _, tc := range []struct {
		width float32
		want  int
	}{{340, 3}, {339, 2}, {95, 1}, {450, 4}} {
		grid.Base().Layout().ScaleWidth(tc.width)
		grid.panelPostLayoutUpdate()
		if got := grid.GridColumns(); got != tc.want {
			t.Errorf("width %v: got %d columns, want %d", tc.width, got, tc.want)
		}
	}
	grid.SetGridTemplateColumns([]float32{-1})
	grid.panelPostLayoutUpdate()
	if grid.GridColumns() != 1 {
		t.Fatal("explicit tracks did not replace auto-fill")
	}
}

func TestImageObjectFit(t *testing.T) {
	full := matrix.Vec4{0, 0, 1, 1}
	for _, tc := range []struct {
		fit           string
		natural, size matrix.Vec2
		uv            matrix.Vec4
	}{
		{"fill", matrix.Vec2{200, 100}, matrix.Vec2{100, 100}, full},
		{"contain", matrix.Vec2{200, 100}, matrix.Vec2{100, 50}, full},
		{"cover", matrix.Vec2{200, 100}, matrix.Vec2{100, 100}, matrix.Vec4{.25, 0, .5, 1}},
		{"none", matrix.Vec2{50, 200}, matrix.Vec2{50, 100}, matrix.Vec4{0, .25, 1, .5}},
		{"scale-down", matrix.Vec2{50, 20}, matrix.Vec2{50, 20}, full},
		{"scale-down", matrix.Vec2{100, 200}, matrix.Vec2{50, 100}, full},
	} {
		size, uv := fitImage(tc.fit, matrix.Vec2{100, 100}, tc.natural, full)
		if size != tc.size || uv != tc.uv {
			t.Errorf("%s %v: size %v, UV %v", tc.fit, tc.natural, size, uv)
		}
	}
}

func TestCSSGridSizesItemsFromTheirOwnArea(t *testing.T) {
	grid := testLayoutUI(310, 120).ToPanel()
	grid.SetCSSDisplay(CSSDisplayBlock)
	grid.SetGridTemplateColumns([]float32{-1, -2})
	grid.SetGridGap(10, 0)
	grid.SetFlexAlignItems(FlexAlignStretch)
	first, second, span := testLayoutUI(1, 24), testLayoutUI(1, 36), testLayoutUI(1, 12)
	for _, item := range []*UI{first, second, span} {
		grid.AddChild(item)
		item.ToPanel().PanelData().cssPaint = true
		item.ToPanel().SetCSSDisplay(CSSDisplayBlock)
		item.ToPanel().FitContent()
	}
	first.Layout().SetMargin(2, 3, 4, 5)
	second.ToPanel().DontFitContentHeight()
	second.ToPanel().SetCSSHeight(36)
	span.Layout().SetGridColumn(1, 3)
	span.Layout().SetGridRow(2, 3)
	grid.panelPostLayoutUpdate()
	if size := first.Layout().PixelSize(); !matrix.Vec2Approx(size, matrix.Vec2{94, 28}) {
		t.Fatalf("first item size = %v, want [94 28] inside its margins", size)
	}
	if width := second.ToPanel().CSSContainingSize().X(); width != 200 {
		t.Fatalf("second percentage basis = %v, want 200", width)
	}
	if width := span.ToPanel().CSSContainingSize().X(); width != 310 {
		t.Fatalf("two-column percentage basis = %v, want 310 including the gap", width)
	}
	first.ToPanel().PanelData().cssPreferredSize.SetY(12)
	second.ToPanel().SetCSSHeight(16)
	grid.Base().Layout().ScaleWidth(160)
	grid.panelPostLayoutUpdate()
	if size := first.Layout().PixelSize(); !matrix.Vec2Approx(size, matrix.Vec2{44, 12}) {
		t.Fatalf("resized first item = %v, want [44 12]", size)
	}
}

func (s nesPercentageWidthStylizer) ProcessStyle(l *Layout) []error {
	l.Ui().ToPanel().SetCSSWidth(s.width)
	return nil
}

func TestNESInlineFieldFlex(t *testing.T) {
	parent := testLayoutUI(690, 200).ToPanel()
	parent.SetFlex()
	parent.SetFlexAlignItems(FlexAlignCenter)
	parent.PanelData().fitContent = ContentFitHeight
	label := testLayoutUI(200, 72).ToPanel()
	input := testLayoutUI(682, 48).ToPanel()
	for _, p := range []*Panel{label, input} {
		parent.AddChild(p.Base())
		p.SetCSSDisplay(CSSDisplayBlock)
		p.Base().Layout().SetFlexBasis(0, false)
	}
	label.Base().Layout().SetMargin(0, 0, 24, 0)
	label.Base().Layout().SetFlexGrow(1)
	label.Base().Layout().Scale(200, 72)
	input.Base().Layout().SetPadding(16, 8, 16, 8)
	input.Base().Layout().SetBorder(4, 4, 4, 4)
	input.Base().Layout().SetMargin(4, 4, 4, 4)
	input.Base().Layout().SetFlexGrow(5)
	input.Base().Layout().Scale(682, 48)
	input.Base().Layout().Stylizer = nesPercentageWidthStylizer{682}
	parent.panelPostLayoutUpdate()
	if got := input.Base().Layout().PixelSize().X(); got != 555 {
		t.Fatalf("basis-zero flex input width=%g, want 555 after border/padding/margins", got)
	}
	if got := input.Base().Layout().CalcOffset(); got != (matrix.Vec2{131, 12}) {
		t.Fatalf("input offset=%v, want [131 12]", got)
	}
}

func TestNESTitleMargins(t *testing.T) {
	parent := testLayoutUI(400, 200).ToPanel()
	parent.SetCSSDisplay(CSSDisplayBlock)
	title := testLayoutUI(80, 24).ToPanel()
	title.SetCSSDisplay(CSSDisplayTable)
	parent.AddChild(title.Base())
	title.Base().Layout().Scale(80, 24)
	title.Base().Layout().SetMargin(0, -28.8, 0, 16)
	title.SetCSSMarginAuto(0, true)
	title.SetCSSMarginAuto(2, true)
	parent.panelPostLayoutUpdate()
	if got := title.Base().Layout().CalcOffset(); !matrix.Vec2Approx(got, matrix.NewVec2(160, float32(-28.8))) {
		t.Fatalf("centered negative-margin title=%v want [160 -28.8]", got)
	}
	title.SetCSSMarginAuto(2, false)
	parent.panelPostLayoutUpdate()
	if got := title.Base().Layout().CalcOffset().X(); got != 320 {
		t.Fatalf("right title x=%g want 320", got)
	}
}

func TestNESBlockMarginCollapse(t *testing.T) {
	for _, tt := range []struct{ a, b, want float32 }{{32, 48, 68}, {-12, 20, 28}, {-12, -20, 0}} {
		parent := testLayoutUI(400, 300).ToPanel()
		parent.SetCSSDisplay(CSSDisplayBlock)
		a := testLayoutUI(100, 20).ToPanel()
		b := testLayoutUI(100, 20).ToPanel()
		for _, p := range []*Panel{a, b} {
			parent.AddChild(p.Base())
			p.SetCSSDisplay(CSSDisplayBlock)
			p.Base().Layout().Scale(100, 20)
		}
		a.Base().Layout().SetMargin(0, 0, 0, tt.a)
		b.Base().Layout().SetMargin(0, tt.b, 0, 0)
		parent.panelPostLayoutUpdate()
		if got := b.Base().Layout().CalcOffset().Y(); !matrix.ApproxTo(got, matrix.Float(tt.want), 0.00001) {
			t.Fatalf("adjacent margins (%g,%g) put second y=%g, want %g", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestNESBorderBoxMetrics(t *testing.T) {
	for _, borderBox := range []bool{true, false} {
		p := testLayoutUI(1, 1).ToPanel()
		p.SetUsesBorderBox(borderBox)
		p.Base().Layout().SetPadding(16, 0, 16, 0)
		p.Base().Layout().SetBorder(4, 0, 4, 0)
		p.SetCSSWidth(200)
		wantOuter, wantContent := float32(240), float32(200)
		if borderBox {
			wantOuter = 200
			wantContent = 160
		}
		if got := p.Base().Layout().PixelSize().X(); got != matrix.Float(wantOuter) {
			t.Fatalf("border-box=%v outer=%g want %g", borderBox, got, wantOuter)
		}
		if got := p.Base().Layout().ContentSize().X(); got != matrix.Float(wantContent) {
			t.Fatalf("border-box=%v content=%g want %g", borderBox, got, wantContent)
		}
	}
}

func TestCSSPositionedFitContentCanExceedAnchor(t *testing.T) {
	for _, pos := range []Positioning{PositioningAbsolute, PositioningFixed} {
		anchor := testLayoutUI(32, 32).ToPanel()
		anchor.SetCSSDisplay(CSSDisplayBlock)
		anchor.DontFitContent()
		box := testLayoutUI(1, 1).ToPanel()
		anchor.AddChild(box.Base())
		box.SetCSSDisplay(CSSDisplayBlock)
		box.layout.SetPositioning(pos)
		box.layout.SetPadding(8, 4, 8, 4)
		box.FitContent()
		item := testLayoutUI(90, 18)
		item.ToPanel().SetCSSDisplay(CSSDisplayInlineBlock)
		box.AddChild(item)
		item.Layout().Scale(90, 18)
		box.panelPostLayoutUpdate()
		if got := box.layout.PixelSize().X(); !matrix.Approx(got, 106) {
			t.Fatalf("position %v: width = %g, want content plus padding (106)", pos, got)
		}
	}
}

func TestNESInlineBlockShrinkToFit(t *testing.T) {
	parent := testLayoutUI(836, 500).ToPanel()
	parent.SetCSSDisplay(CSSDisplayBlock)
	row1 := testLayoutUI(1, 52).ToPanel()
	row2 := testLayoutUI(1, 52).ToPanel()
	for _, p := range []*Panel{row1, row2} {
		parent.AddChild(p.Base())
		p.SetCSSDisplay(CSSDisplayBlock)
		p.Base().Layout().Scale(1, 52)
		p.Base().Layout().SetMargin(0, 0, 0, 24)
		p.PanelData().fitContent = ContentFitWidth
	}
	buttons := []*UI{}
	for i := range 6 {
		b := testLayoutUI(136, 44)
		b.ToPanel().SetCSSDisplay(CSSDisplayInlineBlock)
		b.Layout().SetMargin(4, 4, 4, 4)
		row := row1
		if i >= 3 {
			row = row2
		}
		row.AddChild(b)
		b.Layout().Scale(136, 44)
		buttons = append(buttons, b)
	}
	for range 3 {
		parent.panelPostLayoutUpdate()
		row1.panelPostLayoutUpdate()
		row2.panelPostLayoutUpdate()
	}
	if got := row1.Base().Layout().PixelSize().X(); !matrix.Approx(got, 836) {
		t.Fatalf("auto block width=%g, want full available 836", got)
	}
	if got := row2.Base().Layout().CalcOffset().Y(); got != 76 {
		t.Fatalf("second block y=%g, want 76, not beside first block", got)
	}
	for i, b := range buttons {
		want := float32(i%3)*144 + 4
		if got := b.Layout().CalcOffset().X(); got != matrix.Float(want) {
			t.Fatalf("button %d x=%g, want inline %g", i, got, want)
		}
	}
}
