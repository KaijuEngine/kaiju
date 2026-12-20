/******************************************************************************/
/* grid_alloc_test.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"testing"

	"kaijuengine.com/matrix"
)

// gridTestCase builds a grid container and returns it with its children.
type gridTestCase struct {
	name  string
	build func() (*Panel, []*UI)
}

func gridTestCases() []gridTestCase {
	return []gridTestCase{
		{"fixed columns", func() (*Panel, []*UI) {
			grid := testLayoutUI(300, 200).ToPanel()
			grid.SetGrid(3)
			kids := addGridTestItems(grid, 7, false)
			kids[1].Layout().SetMargin(2, 3, 4, 5)
			return grid, kids
		}},
		{"fixed columns css", func() (*Panel, []*UI) {
			grid := testLayoutUI(300, 200).ToPanel()
			grid.SetCSSDisplay(CSSDisplayBlock)
			grid.SetGrid(3)
			grid.SetGridGap(6, 4)
			grid.SetFlexAlignItems(FlexAlignStretch)
			kids := addGridTestItems(grid, 7, true)
			kids[2].Layout().SetMargin(2, 3, 4, 5)
			return grid, kids
		}},
		{"auto-fill", func() (*Panel, []*UI) {
			grid := testLayoutUI(340, 120).ToPanel()
			grid.SetCSSDisplay(CSSDisplayBlock)
			grid.SetGridAutoFill(100)
			grid.SetGridGap(10, 10)
			grid.Base().Layout().SetPadding(10, 0, 10, 0)
			return grid, addGridTestItems(grid, 7, true)
		}},
		{"explicit placement", func() (*Panel, []*UI) {
			return buildExplicitGrid(false)
		}},
		{"explicit placement css", func() (*Panel, []*UI) {
			return buildExplicitGrid(true)
		}},
	}
}

// addGridTestItems adds count children of varying sizes to grid.
func addGridTestItems(grid *Panel, count int, css bool) []*UI {
	kids := make([]*UI, count)
	for i := range kids {
		kids[i] = testLayoutUI(40+5*float32(i), 10+7*float32(i%4))
		grid.AddChild(kids[i])
		if css {
			kid := kids[i].ToPanel()
			kid.PanelData().cssPaint = true
			kid.SetCSSDisplay(CSSDisplayBlock)
			kid.FitContent()
		}
	}
	return kids
}

// buildExplicitGrid mixes auto placement with spans, explicit rows and
// columns, a collision with an earlier item, an implicit column, and an
// absolutely positioned child that the grid skips.
func buildExplicitGrid(css bool) (*Panel, []*UI) {
	grid := testLayoutUI(400, 300).ToPanel()
	if css {
		grid.SetCSSDisplay(CSSDisplayBlock)
	}
	grid.SetGridTemplateColumns([]float32{-1, -2, 60})
	grid.SetGridGap(6, 4)
	grid.SetGridAutoRows(30)
	grid.SetGridAutoColumns(40)
	grid.Base().Layout().SetPadding(5, 7, 3, 2)
	kids := addGridTestItems(grid, 11, css)
	kids[1].Layout().SetGridColumn(2, 4) // spans two columns and two rows
	kids[1].Layout().SetGridRow(1, 3)
	kids[2].Layout().SetGridColumn(1, 2) // collides with kids[0]
	kids[2].Layout().SetGridRow(1, 2)
	kids[3].Layout().SetGridRow(3, 0)    // row only
	kids[4].Layout().SetGridColumn(3, 0) // column only
	kids[5].Layout().SetGridColumn(4, 5) // implicit fourth column
	kids[6].Layout().SetMargin(2, 3, 4, 5)
	kids[8].Layout().SetGridColumn(2, 5) // column span with auto row
	kids[9].Layout().SetPositioning(PositioningAbsolute)
	kids[10].Layout().SetGridRow(2, 4) // row span with auto column
	if css {
		kids[7].ToPanel().PanelData().cssPreferredSize.SetY(48)
	}
	return grid, kids
}

func TestGridLayoutDoesNotAllocate(t *testing.T) {
	for _, tc := range gridTestCases() {
		grid, _ := tc.build()
		grid.panelPostLayoutUpdate()
		if n := testing.AllocsPerRun(50, func() { grid.panelPostLayoutUpdate() }); n != 0 {
			t.Errorf("%s: grid layout allocated %v times per pass, want 0", tc.name, n)
		}
	}
}

// gridTestPlacement is where a grid child ended up after layout.
type gridTestPlacement struct {
	offset matrix.Vec2
	size   matrix.Vec2
}

// TestGridLayoutPlacement pins the grid results produced before the grid
// layout stopped allocating, so the rewrite keeps every offset and size.
// Sizes are the exact values layout set. They used to carry float error
// from being read back out of world matrices (40.000004 for 40).
func TestGridLayoutPlacement(t *testing.T) {
	want := map[string]struct {
		content matrix.Vec2
		kids    []gridTestPlacement
	}{
		"fixed columns": {matrix.Vec2{300, 96}, []gridTestPlacement{
			{matrix.Vec2{0, 0}, matrix.Vec2{40, 10}},
			{matrix.Vec2{104.666664, 3}, matrix.Vec2{45, 17}},
			{matrix.Vec2{205.33333, 0}, matrix.Vec2{50, 24}},
			{matrix.Vec2{0, 33}, matrix.Vec2{55, 31}},
			{matrix.Vec2{102.666664, 33}, matrix.Vec2{60, 10}},
			{matrix.Vec2{205.33333, 33}, matrix.Vec2{65, 17}},
			{matrix.Vec2{0, 72}, matrix.Vec2{70, 24}},
		}},
		"fixed columns css": {matrix.Vec2{300, 95}, []gridTestPlacement{
			{matrix.Vec2{0, 0}, matrix.Vec2{96, 32}},
			{matrix.Vec2{102, 0}, matrix.Vec2{96, 32}},
			{matrix.Vec2{206, 3}, matrix.Vec2{90, 24}},
			{matrix.Vec2{0, 36}, matrix.Vec2{96, 31}},
			{matrix.Vec2{102, 36}, matrix.Vec2{96, 31}},
			{matrix.Vec2{204, 36}, matrix.Vec2{96, 31}},
			{matrix.Vec2{0, 71}, matrix.Vec2{96, 24}},
		}},
		"auto-fill": {matrix.Vec2{340, 99}, []gridTestPlacement{
			{matrix.Vec2{10, 0}, matrix.Vec2{106.666664, 10}},
			{matrix.Vec2{126.666664, 0}, matrix.Vec2{106.666664, 17}},
			{matrix.Vec2{243.33333, 0}, matrix.Vec2{106.66667, 24}},
			{matrix.Vec2{10, 34}, matrix.Vec2{106.666664, 31}},
			{matrix.Vec2{126.666664, 34}, matrix.Vec2{106.666664, 10}},
			{matrix.Vec2{243.33333, 34}, matrix.Vec2{106.66667, 17}},
			{matrix.Vec2{10, 75}, matrix.Vec2{106.666664, 24}},
		}},
		"explicit placement": {matrix.Vec2{476, 138}, []gridTestPlacement{
			{matrix.Vec2{5, 7}, matrix.Vec2{40, 10}},
			{matrix.Vec2{118.333336, 7}, matrix.Vec2{45, 17}},
			{matrix.Vec2{5, 41}, matrix.Vec2{50, 24}},
			{matrix.Vec2{5, 77}, matrix.Vec2{55, 31}},
			{matrix.Vec2{339, 77}, matrix.Vec2{60, 10}},
			{matrix.Vec2{405, 7}, matrix.Vec2{65, 17}},
			{matrix.Vec2{407, 44}, matrix.Vec2{70, 24}},
			{matrix.Vec2{118.333336, 77}, matrix.Vec2{75, 31}},
			{matrix.Vec2{118.333336, 112}, matrix.Vec2{80, 10}},
			{matrix.Vec2{0, 0}, matrix.Vec2{85, 17}},
			{matrix.Vec2{5, 112}, matrix.Vec2{90, 24}},
		}},
		"explicit placement css": {matrix.Vec2{440, 155}, []gridTestPlacement{
			{matrix.Vec2{5, 7}, matrix.Vec2{107.328125, 10}},
			{matrix.Vec2{118.328125, 7}, matrix.Vec2{280.67188, 17}},
			{matrix.Vec2{5, 41}, matrix.Vec2{107.328125, 24}},
			{matrix.Vec2{5, 77}, matrix.Vec2{107.328125, 31}},
			{matrix.Vec2{339, 77}, matrix.Vec2{60, 10}},
			{matrix.Vec2{405, 7}, matrix.Vec2{40, 17}},
			{matrix.Vec2{407, 44}, matrix.Vec2{34, 24}},
			{matrix.Vec2{118.328125, 77}, matrix.Vec2{214.67188, 31}},
			{matrix.Vec2{118.328125, 129}, matrix.Vec2{326.67188, 10}},
			{matrix.Vec2{0, 0}, matrix.Vec2{85, 17}},
			{matrix.Vec2{5, 129}, matrix.Vec2{107.328125, 24}},
		}},
	}
	for _, tc := range gridTestCases() {
		expect := want[tc.name]
		grid, kids := tc.build()
		grid.panelPostLayoutUpdate()
		grid.panelPostLayoutUpdate()
		content := grid.layoutGridChildren(grid.PanelData(), matrix.Vec2{}, grid.Base().Layout().PixelSize())
		if content != expect.content {
			t.Errorf("%s: content size = %v, want %v", tc.name, content, expect.content)
		}
		for i, kid := range kids {
			got := gridTestPlacement{kid.Layout().CalcOffset(), kid.Layout().PixelSize()}
			// The expected coordinates were recorded as float32 CSS pixels.
			child := expect.kids[i]
			for axis := range child.offset {
				child.offset[axis] = matrix.Float(float32(child.offset[axis]))
				child.size[axis] = matrix.Float(float32(child.size[axis]))
			}
			if got != child {
				t.Errorf("%s: child %d at %v size %v, want %v size %v", tc.name, i,
					got.offset, got.size, expect.kids[i].offset, expect.kids[i].size)
			}
		}
	}
}

// TestGridRowSpanKeepsItsSize checks that an item spanning two rows only
// asks its rows for the height they lack. A stretched spanning item used to
// count its whole stretched height against its first row, which grew the
// grid on every layout pass.
func TestGridRowSpanKeepsItsSize(t *testing.T) {
	grid := testLayoutUI(300, 200).ToPanel()
	grid.SetCSSDisplay(CSSDisplayBlock)
	grid.SetGrid(2)
	grid.SetGridGap(6, 4)
	grid.SetFlexAlignItems(FlexAlignStretch)
	kids := addGridTestItems(grid, 3, true) // heights 10, 17 and 24
	kids[0].Layout().SetGridRow(1, 3)
	kids[0].Layout().SetGridColumn(1, 2)
	// The rows are 17 and 24 tall, so the spanning item fills both and the
	// gap between them.
	const want = 17 + 4 + 24
	for pass := range 6 {
		for _, kid := range kids {
			kid.ToPanel().panelPostLayoutUpdate()
		}
		grid.panelPostLayoutUpdate()
		content := grid.layoutGridChildren(grid.PanelData(), matrix.Vec2{}, grid.Base().Layout().PixelSize())
		if content.Y() != want || kids[0].Layout().PixelSize().Y() != want {
			t.Fatalf("pass %d: content height %v, spanning item height %v, want %v for both",
				pass, content.Y(), kids[0].Layout().PixelSize().Y(), want)
		}
	}
}
