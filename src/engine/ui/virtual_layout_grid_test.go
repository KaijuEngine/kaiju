/******************************************************************************/
/* virtual_layout_grid_test.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"testing"

	"kaijuengine.com/matrix"
)

// The fixed grid wraps cellW+gapX columns into the viewport width, strides
// rows by cellH+gapY, and reports the exact wrapped content extent. These
// tests pin the lattice math the content browser's tile grid depends on.

func TestFixedGridLayoutGeometry(t *testing.T) {
	l := NewFixedGridLayout(88, 106, 8, 8)
	l.SetCount(100)
	if l.Axis() != VirtualAxisVertical {
		t.Fatalf("axis = %d, want vertical", l.Axis())
	}
	if l.Count() != 100 {
		t.Fatalf("count = %d, want 100", l.Count())
	}

	// A 300px viewport wraps floor((300+8)/96) = 3 columns and ceil(100/3) =
	// 34 rows: 3*88 + 2*8 = 280 wide, 34*106 + 33*8 = 3868 tall.
	vp := matrix.Vec2{300, 400}
	cs := l.ContentSize(vp)
	assertEqualF(t, float32(cs.X()), 280, "contentW")
	assertEqualF(t, float32(cs.Y()), 3868, "contentH")

	// Cells sit on the col*(cellW+gapX) / row*(cellH+gapY) lattice; the last
	// row holds only the remainder items.
	for _, c := range []struct {
		index int
		x, y  float32
	}{
		{0, 0, 0},
		{1, 96, 0},
		{2, 192, 0},
		{3, 0, 114},
		{5, 192, 114},
		{99, 0, 33 * 114},
	} {
		r := l.RectOf(c.index, vp)
		assertEqualF(t, r.X, c.x, "rectX")
		assertEqualF(t, r.Y, c.y, "rectY")
		assertEqualF(t, r.W, 88, "rectW")
		assertEqualF(t, r.H, 106, "rectH")
	}
}

func TestFixedGridLayoutVisibleWindow(t *testing.T) {
	l := NewFixedGridLayout(88, 106, 8, 8)
	l.SetCount(100)
	vp := matrix.Vec2{300, 400} // 3 columns, 114px row stride

	// Scroll 0: rows 0..3 inclusive (floor(400/114) = 3) -> items 0..11.
	got := collectVisible(l, matrix.Vec2{0, 0}, vp, 0)
	assertIntSlice(t, got, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, "visible at top")

	// Mid-scroll: rows 5..8 -> items 15..26.
	got = collectVisible(l, matrix.Vec2{0, 5 * 114}, vp, 0)
	assertIntSlice(t, got, []int{15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26}, "visible mid")

	// Overscan is in ITEMS: 4 items rounds up to 2 extra rows per side.
	got = collectVisible(l, matrix.Vec2{0, 0}, vp, 4)
	want := []int{}
	for i := 0; i <= 17; i++ {
		want = append(want, i)
	}
	assertIntSlice(t, got, want, "visible with overscan")

	// The window clamps to the count: the last row holds only item 99.
	got = collectVisible(l, matrix.Vec2{0, 33 * 114}, vp, 0)
	assertIntSlice(t, got, []int{99}, "visible at bottom")
}

func TestFixedGridLayoutEdgeCases(t *testing.T) {
	l := NewFixedGridLayout(88, 106, 8, 8)

	// A viewport too narrow for two columns still lays out a single column
	// (never an empty grid), and the content width is the cell's own width.
	// The 400px window shows rows 0..3 (floor(400/114) = 3); a taller one
	// reaches the last item.
	l.SetCount(5)
	narrow := matrix.Vec2{50, 400}
	assertEqualF(t, float32(l.ContentSize(narrow).X()), 88, "single column width")
	got := collectVisible(l, matrix.Vec2{0, 0}, narrow, 0)
	assertIntSlice(t, got, []int{0, 1, 2, 3}, "single column visible")
	got = collectVisible(l, matrix.Vec2{0, 114}, matrix.Vec2{50, 400}, 0)
	assertIntSlice(t, got, []int{1, 2, 3, 4}, "single column scrolled")

	// A wider viewport re-wraps the same data: 800px fits 8 columns, so
	// RectOf remaps index 4 onto column 4 of row 0.
	wide := matrix.Vec2{800, 400}
	if r := l.RectOf(4, wide); r.X != 4*96 {
		t.Fatalf("rectX = %f, want %f", r.X, float32(4*96))
	}

	// Zero count: empty content, no visits.
	l.SetCount(0)
	cs := l.ContentSize(matrix.Vec2{300, 400})
	assertEqualF(t, float32(cs.X()), 0, "empty contentW")
	assertEqualF(t, float32(cs.Y()), 0, "empty contentH")
	if got := collectVisible(l, matrix.Vec2{0, 0}, matrix.Vec2{300, 400}, 4); len(got) != 0 {
		t.Fatalf("empty visible = %v, want none", got)
	}
}

func TestFixedGridLayoutSetCellExtent(t *testing.T) {
	l := NewFixedGridLayout(88, 106, 8, 8)
	if l.SetCellExtent(88, 106) {
		t.Fatal("same extent reported a change")
	}
	if !l.SetCellExtent(88, 104) {
		t.Fatal("changed extent not reported")
	}
	if l.cellH != 104 {
		t.Fatalf("cellH = %f, want 104", l.cellH)
	}
}
