/******************************************************************************/
/* virtual_layout_grid.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import "kaijuengine.com/matrix"

// FixedGridLayout is a VirtualLayout strategy for a uniform grid of fixed-size
// cells that wraps to the viewport width and scrolls vertically — the
// thumbnail-tile layout of asset browsers and similar pickers. Like the linear
// strategy it is pure math: every cell shares one extent, so each query is
// O(1) and nothing is measured or cached per item.
//
// The column count is derived from the viewport width on every query, so a
// viewport resize re-wraps the grid on the next reflow (the VirtualList's
// change gate keys on the viewport). Columns that would not fit are dropped
// rather than overflowing, so the content never grows past the viewport width
// on this vertical-only scroll axis.
type FixedGridLayout struct {
	cellW, cellH float32
	gapX, gapY   float32
	count        int
}

// NewFixedGridLayout builds the strategy for cells of cellW x cellH pixels
// separated by gapX/gapY gutters. The cell extent is the cell's outer box
// (border box) plus the gutter, matching how the VirtualList positions pooled
// cells by their top-left offset.
func NewFixedGridLayout(cellW, cellH, gapX, gapY float32) *FixedGridLayout {
	return &FixedGridLayout{cellW: cellW, cellH: cellH, gapX: gapX, gapY: gapY}
}

// columns returns the wrap column count for the given viewport width. At
// least one column always fits, so a zero/negative viewport still renders a
// single column rather than an empty grid.
func (l *FixedGridLayout) columns(viewportW float32) int {
	if l.cellW <= 0 {
		return 1
	}
	cols := int((viewportW + l.gapX) / (l.cellW + l.gapX))
	if cols < 1 {
		cols = 1
	}
	return cols
}

// rows returns the wrapped row count for the given viewport width.
func (l *FixedGridLayout) rows(viewportW float32) int {
	if l.count <= 0 {
		return 0
	}
	return (l.count + l.columns(viewportW) - 1) / l.columns(viewportW)
}

// --- VirtualLayout -----------------------------------------------------------

func (l *FixedGridLayout) Axis() VirtualAxis { return VirtualAxisVertical }

func (l *FixedGridLayout) SetCount(n int) { l.count = n }

func (l *FixedGridLayout) Count() int { return l.count }

func (l *FixedGridLayout) ContentSize(viewport matrix.Vec2) matrix.Vec2 {
	if l.count <= 0 {
		return matrix.Vec2{}
	}
	cols := l.columns(float32(viewport.X()))
	rows := l.rows(float32(viewport.X()))
	return matrix.NewVec2(
		float32(cols)*l.cellW+float32(cols-1)*l.gapX,
		float32(rows)*l.cellH+float32(rows-1)*l.gapY,
	)
}

func (l *FixedGridLayout) VisibleAt(scroll, viewport matrix.Vec2, overscan int, visit VirtualVisitor) {
	if l.count <= 0 || l.cellH <= 0 {
		return
	}
	cols := l.columns(float32(viewport.X()))
	stride := l.cellH + l.gapY
	// The window is the rows containing the viewport's top and bottom edges,
	// inclusive (the same boundary convention as virtualWindow).
	firstRow := int(scroll.Y() / matrix.Float(stride))
	lastRow := int((scroll.Y() + viewport.Y()) / matrix.Float(stride))
	// Overscan is expressed in items by the VirtualList contract; expand the
	// window by that many whole cells, rounded up to rows.
	if overscan > 0 {
		extra := (overscan + cols - 1) / cols
		firstRow -= extra
		lastRow += extra
	}
	if firstRow < 0 {
		firstRow = 0
	}
	if rows := l.rows(float32(viewport.X())); lastRow >= rows {
		lastRow = rows - 1
	}
	for row := firstRow; row <= lastRow; row++ {
		start := row * cols
		end := start + cols
		if end > l.count {
			end = l.count
		}
		for i := start; i < end; i++ {
			visit(i)
		}
	}
}

func (l *FixedGridLayout) RectOf(index int, viewport matrix.Vec2) VirtualRect {
	cols := l.columns(float32(viewport.X()))
	return VirtualRect{
		X: float32(index%cols) * (l.cellW + l.gapX),
		Y: float32(index/cols) * (l.cellH + l.gapY),
		W: l.cellW,
		H: l.cellH,
	}
}

// Invalidate is a no-op: every cell shares one fixed extent, so a single item
// never changes size and nothing after it shifts.

func (l *FixedGridLayout) Invalidate(index int) {}

// Remeasure is a no-op for the same reason.

func (l *FixedGridLayout) Remeasure() {}

// SetCellExtent retunes the strategy's cell box (e.g. after the owner
// measures the real rendered cell) and reports whether anything changed. The
// caller must dirty the list so the reflow re-derives geometry, and refresh
// the visible rows: cells that stayed active keep their stale offsets.
func (l *FixedGridLayout) SetCellExtent(cellW, cellH float32) bool {
	if matrix.ApproxTo(l.cellW, cellW, 0.5) && matrix.ApproxTo(l.cellH, cellH, 0.5) {
		return false
	}
	l.cellW = cellW
	l.cellH = cellH
	return true
}
