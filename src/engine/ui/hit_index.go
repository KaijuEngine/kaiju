/******************************************************************************/
/* hit_index.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"slices"

	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
)

// hitCellSize is the width and height, in pixels, of a hit index cell.
const hitCellSize = 64

// hitIndex finds the elements that may contain a point without visiting
// every element, so a frame in which only the cursor moved updates the
// elements under it instead of all of them.
//
// Its grid is a uniform grid of hitCellSize cells over the window, in
// compressed rows: the items whose rect overlaps cell c are
// cellItems[cellStart[c]:cellStart[c+1]], as indexes into items. Elements
// entirely outside the window cannot contain the cursor and are left out.
//
// The index is kept up to date at the cost of what changed. Every element
// laid out or changed is noted as pending (see Manager.queueUpdates). The next
// lookup takes the current rects of the pending elements, marks their grid
// entries out of date, and keeps the rects of those inside the window in
// extra. Once the moved elements outnumber a quarter of the grid's items, the
// grid is packed again from its items and extra. Only the first lookup, a new
// window size, or more pending elements than an eighth of all the elements
// walk every element, on all threads.
//
// An element moved without the UI knowing, by writing its entity's transform
// directly, is found at its new place only once every element is walked
// again. Every slice is reused, so steady frames do not allocate.
type hitIndex struct {
	items     []hitItem
	cellStart []int32
	cellItems []int32
	pending   []*UI
	moved     []*UI
	extra     []hitItem
	// found holds, per build chunk, the items that chunk found.
	found [][]hitItem
	job   concurrent.RangeJob
	// total is how many elements the last build walked.
	total  int
	window hitRect
	cols   int
	rows   int
	built  bool
}

// hitItem is an element in the hit index and the rect it had when indexed.
type hitItem struct {
	elm  *UI
	rect hitRect
}

// hitRect is an axis-aligned rectangle in UI space (see UI.cursorPos),
// edges included.
type hitRect struct{ minX, minY, maxX, maxY float32 }

func (r hitRect) contains(p matrix.Vec2) bool {
	return p.X() >= r.minX && p.X() <= r.maxX && p.Y() >= r.minY && p.Y() <= r.maxY
}

func (r hitRect) overlaps(o hitRect) bool {
	return r.minX <= o.maxX && r.maxX >= o.minX && r.minY <= o.maxY && r.maxY >= o.minY
}

// windowRect is the window's area in UI space.
func windowRect(width, height float32) hitRect {
	return hitRect{-width * 0.5, -height * 0.5, width * 0.5, height * 0.5}
}

// hitRect returns a rectangle that contains every point containedCheck can
// find inside ui, padded a pixel against rounding, and whether there is any.
// Painted elements are tested against their transformed paint box, so their
// rectangle bounds that box. Other elements are tested against their
// transform and then their scissor, so their rectangle is the overlap of
// both.
func (ui *UI) hitRect() (hitRect, bool) {
	const pad = 1
	if ui.cssPaintOwner() != nil {
		m := ui.paintBoxModel()
		hx := (matrix.Abs(m[0])+matrix.Abs(m[4]))*0.5 + pad
		hy := (matrix.Abs(m[1])+matrix.Abs(m[5]))*0.5 + pad
		return hitRect{m[12] - hx, m[13] - hy, m[12] + hx, m[13] + hy}, true
	}
	pos := ui.entity.Transform.WorldPosition()
	size := ui.layout.PixelSize()
	hx, hy := matrix.Abs(size.X())*0.5+pad, matrix.Abs(size.Y())*0.5+pad
	r := hitRect{pos.X() - hx, pos.Y() - hy, pos.X() + hx, pos.Y() + hy}
	if ui.hasScissor() {
		s := ui.shaderData.Scissor
		r = hitRect{max(r.minX, s.X()-pad), max(r.minY, s.Y()-pad),
			min(r.maxX, s.Z()+pad), min(r.maxY, s.W()+pad)}
	}
	return r, r.minX <= r.maxX && r.minY <= r.maxY
}

// hitTestable reports whether ui can be hovered: an update can only change
// the hover state of a live, active element.
func (ui *UI) hitTestable() bool {
	return ui.IsValid() && !ui.entity.IsDestroyed() && ui.IsActive()
}

// hitItem returns ui's item for a hit index over window, and whether ui
// belongs in it: it can be hovered and its rect overlaps the window.
func (ui *UI) hitItem(window hitRect) (hitItem, bool) {
	if !ui.hitTestable() {
		return hitItem{}, false
	}
	r, ok := ui.hitRect()
	return hitItem{ui, r}, ok && r.overlaps(window)
}

// current reports whether the index is built for a window of the given
// size.
func (h *hitIndex) current(width, height float32) bool {
	return h.built && h.window == windowRect(width, height)
}

// build indexes man's elements for a window of the given size, spread over
// threads. It must run while man's update holds updateMu.
func (h *hitIndex) build(man *Manager, threads *concurrent.Threads, width, height float32) {
	h.reset()
	h.window = windowRect(width, height)
	h.cols = max(1, int(matrix.Ceil(width/hitCellSize)))
	h.rows = max(1, int(matrix.Ceil(height/hitCellSize)))
	if count := max(1, threads.ThreadCount()); len(h.found) != count {
		h.found = make([][]hitItem, count)
	}
	h.job.Run(threads, len(man.itrAll), elementsPerChunk, man.indexHitsFn)
	h.items = klib.WipeSlice(h.items)
	for i, found := range h.found {
		h.items = append(h.items, found...)
		h.found[i] = klib.WipeSlice(found)
	}
	h.total = len(man.itrAll)
	h.pack()
	h.built = true
}

// collect adds the items of elems to the items found by build chunk chunk.
func (h *hitIndex) collect(elems []*UI, chunk int) {
	found := h.found[chunk]
	for _, elm := range elems {
		if item, ok := elm.hitItem(h.window); ok {
			found = append(found, item)
		}
	}
	h.found[chunk] = found
}

// pack lays items out in the grid. It counts the items of each cell, turns
// the counts into the end of each cell, then fills each cell from its end,
// which leaves cellStart[c] at the cell's start.
func (h *hitIndex) pack() {
	cells := h.cols * h.rows
	h.cellStart = resizeCleared(h.cellStart, cells+1)
	for _, item := range h.items {
		x0, y0, x1, y1 := h.cellRange(item.rect)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				h.cellStart[y*h.cols+x]++
			}
		}
	}
	for c := 1; c <= cells; c++ {
		h.cellStart[c] += h.cellStart[c-1]
	}
	h.cellItems = resizeCleared(h.cellItems, int(h.cellStart[cells]))
	for i := len(h.items) - 1; i >= 0; i-- {
		x0, y0, x1, y1 := h.cellRange(h.items[i].rect)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				c := y*h.cols + x
				h.cellStart[c]--
				h.cellItems[h.cellStart[c]] = int32(i)
			}
		}
	}
}

// resizeCleared returns s with length n and every element zero, reusing its
// storage when it is large enough.
func resizeCleared(s []int32, n int) []int32 {
	s = slices.Grow(s[:0], n)[:n]
	clear(s)
	return s
}

// cellRange returns the first and last column and row of the cells that r
// overlaps.
func (h *hitIndex) cellRange(r hitRect) (x0, y0, x1, y1 int) {
	x0, y0 = h.cellAt(r.minX, r.minY)
	x1, y1 = h.cellAt(r.maxX, r.maxY)
	return x0, y0, x1, y1
}

// cellAt returns the column and row of the cell holding (x, y), clamped to
// the grid.
func (h *hitIndex) cellAt(x, y float32) (int, int) {
	col := int((x - h.window.minX) / hitCellSize)
	row := int((y - h.window.minY) / hitCellSize)
	return min(max(col, 0), h.cols-1), min(max(row, 0), h.rows-1)
}

// appendAt brings the index up to date, then appends to targets the
// elements that may contain p, a point in the window (see
// Manager.updateTargets). It must run while man's update holds updateMu.
func (h *hitIndex) appendAt(p matrix.Vec2, targets []*UI) []*UI {
	h.refresh()
	col, row := h.cellAt(p.X(), p.Y())
	cell := row*h.cols + col
	for _, i := range h.cellItems[h.cellStart[cell]:h.cellStart[cell+1]] {
		// The current rect of a moved element is in extra.
		if item := h.items[i]; item.elm.flags&uiBitsHitMoved == 0 && item.rect.contains(p) {
			targets = addCursorTarget(targets, item.elm)
		}
	}
	for _, item := range h.extra {
		if item.rect.contains(p) {
			targets = addCursorTarget(targets, item.elm)
		}
	}
	return targets
}

// addCursorTarget adds elm, which may contain the cursor, to targets and
// marks it with uiBitsUnderCursor. updateTargets clears the mark.
func addCursorTarget(targets []*UI, elm *UI) []*UI {
	targets = addTarget(targets, elm)
	if elm.flags&uiBitsTargeted != 0 {
		elm.flags |= uiBitsUnderCursor
	}
	return targets
}

// refresh takes the current rects of the pending elements: they replace the
// elements' grid entries and earlier extra items. It packs the grid again
// once the moved elements outnumber a quarter of its items.
func (h *hitIndex) refresh() {
	if len(h.pending) == 0 {
		return
	}
	extra := h.extra[:0]
	for _, item := range h.extra {
		if item.elm.flags&uiBitsHitPending == 0 {
			extra = append(extra, item)
		}
	}
	clear(h.extra[len(extra):])
	for _, elm := range h.pending {
		// A pooled UI reused since it was noted lost its flag, and is noted
		// again as the new element.
		if elm.flags&uiBitsHitPending == 0 {
			continue
		}
		elm.flags &^= uiBitsHitPending
		if elm.flags&uiBitsHitMoved == 0 {
			elm.flags |= uiBitsHitMoved
			h.moved = append(h.moved, elm)
		}
		if item, ok := elm.hitItem(h.window); ok {
			extra = append(extra, item)
		}
	}
	h.extra = extra
	h.pending = klib.WipeSlice(h.pending)
	if len(h.moved) > max(256, len(h.items)/4) {
		h.repack()
	}
}

// repack packs the grid again from the items that did not move and the
// extra items, dropping the elements that can no longer be hovered.
func (h *hitIndex) repack() {
	items := h.items[:0]
	for _, item := range h.items {
		if item.elm.flags&uiBitsHitMoved == 0 && item.elm.hitTestable() {
			items = append(items, item)
		}
	}
	clear(h.items[len(items):])
	h.items = append(items, h.extra...)
	h.extra = klib.WipeSlice(h.extra)
	for _, elm := range h.moved {
		elm.flags &^= uiBitsHitMoved
	}
	h.moved = klib.WipeSlice(h.moved)
	h.pack()
}

// noteMoved records that elm may have moved since the last lookup. Once so
// many elements are pending that walking every element is cheaper, the
// index is dropped and built again on its next use. It must run while elm's
// manager holds updateMu.
func (h *hitIndex) noteMoved(elm *UI) {
	if !h.built || elm.flags&uiBitsHitPending != 0 {
		return
	}
	if len(h.pending) >= max(256, h.total/8) {
		h.reset()
		return
	}
	elm.flags |= uiBitsHitPending
	h.pending = append(h.pending, elm)
}

// reset drops the index and the flags it set on elements.
func (h *hitIndex) reset() {
	for _, elm := range h.pending {
		elm.flags &^= uiBitsHitPending
	}
	for _, elm := range h.moved {
		elm.flags &^= uiBitsHitMoved
	}
	h.pending = klib.WipeSlice(h.pending)
	h.moved = klib.WipeSlice(h.moved)
	h.extra = klib.WipeSlice(h.extra)
	h.built = false
}
