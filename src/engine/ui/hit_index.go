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

// hitCellSize is the width and height, in pixels, of a hit index cell. A
// space that would need too many cells uses larger ones (see
// hitSpace.layOut).
const hitCellSize = 64

// hitIndex finds the elements that may contain a point without visiting
// every element, so a frame in which only the cursor moved updates the
// elements under it instead of all of them.
//
// Elements are indexed in spaces. Most are in the window space; the content
// of a scroll node is in the node's content space (see scroll_nodes.go), so
// a scroll that the renderer applies moves no entry: a lookup moves the
// point into each space instead. Each space is a uniform grid in compressed
// rows: the items whose rect overlaps cell c are
// items[cellItems[cellStart[c]:cellStart[c+1]]]. Elements of the window
// space entirely outside the window cannot contain the cursor and are left
// out; scrolled content can come into view, so it is all kept.
//
// The index is kept up to date at the cost of what changed. Every element
// laid out or changed is noted as pending (see Manager.queueUpdates). The next
// lookup takes the current rects of the pending elements, marks their grid
// entries out of date, and keeps the rects of those it indexes in extra.
// Once the moved elements outnumber a quarter of the grids' items, the grids
// are packed again from their items and extra. Only the first lookup, a new
// window size, or more pending elements than an eighth of all the elements
// walk every element, on all threads.
//
// An element moved without the UI knowing, by writing its entity's transform
// directly, is found at its new place only once every element is walked
// again. Every slice is reused, so steady frames do not allocate.
type hitIndex struct {
	// spaces[0] is the window space; spaceOf finds the others by node.
	spaces  []hitSpace
	spaceOf map[*Panel]int
	pending []*UI
	moved   []*UI
	extra   []hitItem
	// found holds, per build chunk, the items that chunk found.
	found [][]hitItem
	job   concurrent.RangeJob
	// total is how many elements the last build walked, and indexed how
	// many items the grids hold.
	total   int
	indexed int
	window  hitRect
	built   bool
}

// hitSpace is the grid of the elements in one space: the window, or the
// content space of a scroll node.
type hitSpace struct {
	node      *Panel // nil for the window space
	items     []hitItem
	cellStart []int32
	cellItems []int32
	area      hitRect // the grid's area, in the space
	cell      float32
	cols      int
	rows      int
	// offset moves a point in the space into the window, as of the
	// lookup in progress.
	offset matrix.Vec2
}

// hitItem is an element in the hit index and the rect it had when indexed,
// in the content space of node, or the window when node is nil.
type hitItem struct {
	elm  *UI
	node *Panel
	rect hitRect
}

// hitRect is an axis-aligned rectangle in UI space (see UI.cursorPos),
// edges included.
type hitRect struct{ minX, minY, maxX, maxY float32 }

func (r hitRect) contains(p matrix.Vec2) bool {
	x, y := float32(p.X()), float32(p.Y())
	return x >= r.minX && x <= r.maxX && y >= r.minY && y <= r.maxY
}

func (r hitRect) overlaps(o hitRect) bool {
	return r.minX <= o.maxX && r.maxX >= o.minX && r.minY <= o.maxY && r.maxY >= o.minY
}

func (r hitRect) moved(by matrix.Vec2) hitRect {
	return hitRect{r.minX + float32(by.X()), r.minY + float32(by.Y()), r.maxX + float32(by.X()), r.maxY + float32(by.Y())}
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
		return hitRect{float32(m[12] - hx), float32(m[13] - hy), float32(m[12] + hx), float32(m[13] + hy)}, true
	}
	pos := ui.entity.Transform.WorldPosition()
	size := ui.layout.PixelSize()
	hx, hy := matrix.Abs(size.X())*0.5+pad, matrix.Abs(size.Y())*0.5+pad
	r := hitRect{float32(pos.X() - hx), float32(pos.Y() - hy), float32(pos.X() + hx), float32(pos.Y() + hy)}
	if ui.hasScissor() {
		s := ui.shaderData.Scissor
		r = hitRect{max(r.minX, float32(s.X()-pad)), max(r.minY, float32(s.Y()-pad)),
			min(r.maxX, float32(s.Z()+pad)), min(r.maxY, float32(s.W()+pad))}
	}
	return r, r.minX <= r.maxX && r.minY <= r.maxY
}

// hitTestable reports whether ui can be hovered: an update can only change
// the hover state of a live, active element.
func (ui *UI) hitTestable() bool {
	return ui.IsValid() && !ui.entity.IsDestroyed() && ui.IsActive()
}

// hitItem returns ui's item for a hit index over window, and whether ui
// belongs in it: it can be hovered, and its rect is in a scroll node's
// content or overlaps the window.
func (ui *UI) hitItem(window hitRect) (hitItem, bool) {
	if !ui.hitTestable() {
		return hitItem{}, false
	}
	r, ok := ui.hitRect()
	if !ok {
		return hitItem{}, false
	}
	if node := nodeAbove(ui.entity.Parent, &ui.entity); node != nil {
		offset := node.contentOffset()
		return hitItem{ui, node, r.moved(matrix.Vec2{-offset.X(), -offset.Y()})}, true
	}
	return hitItem{elm: ui, rect: r}, r.overlaps(window)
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
	h.clearSpaces()
	if count := max(1, threads.ThreadCount()); len(h.found) != count {
		h.found = make([][]hitItem, count)
	}
	h.job.Run(threads, len(man.itrAll), elementsPerChunk, man.indexHitsFn)
	for i, found := range h.found {
		for _, item := range found {
			s := h.space(item.node)
			s.items = append(s.items, item)
		}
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

// space returns the space of the items in node's content, or of the
// window's items when node is nil, adding it when there is none.
func (h *hitIndex) space(node *Panel) *hitSpace {
	if len(h.spaces) == 0 {
		h.addSpace(nil)
	}
	if node == nil {
		return &h.spaces[0]
	}
	if i, ok := h.spaceOf[node]; ok {
		return &h.spaces[i]
	}
	if h.spaceOf == nil {
		h.spaceOf = make(map[*Panel]int)
	}
	h.spaceOf[node] = len(h.spaces)
	return h.addSpace(node)
}

// addSpace adds an empty space for node, reusing the storage of a space
// dropped earlier when there is one.
func (h *hitIndex) addSpace(node *Panel) *hitSpace {
	n := len(h.spaces)
	if n < cap(h.spaces) {
		h.spaces = h.spaces[:n+1]
	} else {
		h.spaces = append(h.spaces, hitSpace{})
	}
	s := &h.spaces[n]
	s.node, s.items, s.cols, s.offset = node, s.items[:0], 0, matrix.Vec2{}
	return s
}

// forget drops what the index holds of elm, which its manager is removing:
// the content space elm has as a scroll node, and the extra items of elm
// and of that space. A lookup reads the offset of every space through its
// node, and a removed element's pooled UI may soon be another element, even
// a label. The space's grid items are elm's descendants, which are removed
// too; it is dropped from the grids at the next pack.
func (h *hitIndex) forget(elm *UI) {
	node := elm.ToPanel()
	if i, ok := h.spaceOf[node]; ok {
		delete(h.spaceOf, node)
		s := &h.spaces[i]
		s.node, s.items, s.cols = nil, klib.WipeSlice(s.items), 0
	}
	extra := h.extra[:0]
	for _, item := range h.extra {
		if item.elm != elm && item.node != node {
			extra = append(extra, item)
		}
	}
	clear(h.extra[len(extra):])
	h.extra = extra
}

// clearSpaces drops every item and every space but the window's, keeping
// their storage.
func (h *hitIndex) clearSpaces() {
	for i := range h.spaces {
		s := &h.spaces[i]
		s.items = klib.WipeSlice(s.items)
		s.node = nil
	}
	h.spaces = h.spaces[:0]
	h.space(nil)
	clear(h.spaceOf)
	h.indexed = 0
}

// pack lays out every space's grid. Spaces left without items, from scroll
// nodes that are gone, are dropped.
func (h *hitIndex) pack() {
	kept := 0
	clear(h.spaceOf)
	h.indexed = 0
	for i := range h.spaces {
		s := &h.spaces[i]
		if i > 0 && len(s.items) == 0 {
			continue
		}
		if kept != i {
			h.spaces[kept], h.spaces[i] = h.spaces[i], h.spaces[kept]
			s = &h.spaces[kept]
		}
		if i > 0 {
			h.spaceOf[s.node] = kept
		}
		s.layOut(h.window)
		s.pack()
		h.indexed += len(s.items)
		kept++
	}
	for i := kept; i < len(h.spaces); i++ {
		h.spaces[i].items = klib.WipeSlice(h.spaces[i].items)
		h.spaces[i].node = nil
	}
	h.spaces = h.spaces[:max(kept, 1)]
}

// layOut sizes s's grid: the window for the window space, and the bounds of
// its items for a content space, in cells of hitCellSize, or as many times
// larger as keeps a tall content space from needing many more cells than
// it has items.
func (s *hitSpace) layOut(window hitRect) {
	s.area = window
	if s.node != nil && len(s.items) > 0 {
		s.area = s.items[0].rect
		for _, item := range s.items[1:] {
			r := item.rect
			s.area = hitRect{min(s.area.minX, r.minX), min(s.area.minY, r.minY),
				max(s.area.maxX, r.maxX), max(s.area.maxY, r.maxY)}
		}
	}
	width, height := s.area.maxX-s.area.minX, s.area.maxY-s.area.minY
	limit := max(4096, 4*len(s.items))
	s.cell = hitCellSize
	for {
		s.cols = max(1, int(matrix.Ceil(width/s.cell)))
		s.rows = max(1, int(matrix.Ceil(height/s.cell)))
		if s.cols*s.rows <= limit {
			return
		}
		s.cell *= 2
	}
}

// pack lays the items out in the grid. It counts the items of each cell,
// turns the counts into the end of each cell, then fills each cell from its
// end, which leaves cellStart[c] at the cell's start.
func (s *hitSpace) pack() {
	cells := s.cols * s.rows
	s.cellStart = resizeCleared(s.cellStart, cells+1)
	for _, item := range s.items {
		x0, y0, x1, y1 := s.cellRange(item.rect)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				s.cellStart[y*s.cols+x]++
			}
		}
	}
	for c := 1; c <= cells; c++ {
		s.cellStart[c] += s.cellStart[c-1]
	}
	s.cellItems = resizeCleared(s.cellItems, int(s.cellStart[cells]))
	for i := len(s.items) - 1; i >= 0; i-- {
		x0, y0, x1, y1 := s.cellRange(s.items[i].rect)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				c := y*s.cols + x
				s.cellStart[c]--
				s.cellItems[s.cellStart[c]] = int32(i)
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
func (s *hitSpace) cellRange(r hitRect) (x0, y0, x1, y1 int) {
	x0, y0 = s.cellAt(r.minX, r.minY)
	x1, y1 = s.cellAt(r.maxX, r.maxY)
	return x0, y0, x1, y1
}

// cellAt returns the column and row of the cell holding (x, y), clamped to
// the grid.
func (s *hitSpace) cellAt(x, y float32) (int, int) {
	col := int((x - s.area.minX) / s.cell)
	row := int((y - s.area.minY) / s.cell)
	return min(max(col, 0), s.cols-1), min(max(row, 0), s.rows-1)
}

// appendAt brings the index up to date, then appends to targets the
// elements that may contain p, a point in the window (see
// Manager.updateTargets). It must run while man's update holds updateMu.
func (h *hitIndex) appendAt(p matrix.Vec2, targets []*UI) []*UI {
	h.refresh()
	for i := range h.spaces {
		s := &h.spaces[i]
		if s.node != nil {
			s.offset = s.node.contentOffset()
		}
		q := matrix.Vec2{p.X() - s.offset.X(), p.Y() - s.offset.Y()}
		// A space added since the last pack has only extra items.
		if s.cols == 0 || !s.area.contains(q) {
			continue
		}
		col, row := s.cellAt(float32(q.X()), float32(q.Y()))
		cell := row*s.cols + col
		for _, i := range s.cellItems[s.cellStart[cell]:s.cellStart[cell+1]] {
			// The current rect of a moved element is in extra.
			if item := s.items[i]; item.elm.flags&uiBitsHitMoved == 0 && item.rect.contains(q) {
				targets = addCursorTarget(targets, item.elm)
			}
		}
	}
	for _, item := range h.extra {
		offset := h.space(item.node).offset
		if item.rect.contains(matrix.Vec2{p.X() - offset.X(), p.Y() - offset.Y()}) {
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
// elements' grid entries and earlier extra items. It packs the grids again
// once the moved elements outnumber a quarter of their items.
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
			// A lookup reads the offset of every item's space.
			h.space(item.node)
			extra = append(extra, item)
		}
	}
	h.extra = extra
	h.pending = klib.WipeSlice(h.pending)
	if len(h.moved) > max(256, h.indexed/4) {
		h.repack()
	}
}

// repack packs the grids again from the items that did not move and the
// extra items, dropping the elements that can no longer be hovered.
func (h *hitIndex) repack() {
	for i := range h.spaces {
		s := &h.spaces[i]
		items := s.items[:0]
		for _, item := range s.items {
			if item.elm.flags&uiBitsHitMoved == 0 && item.elm.hitTestable() {
				items = append(items, item)
			}
		}
		clear(s.items[len(items):])
		s.items = items
	}
	for _, item := range h.extra {
		s := h.space(item.node)
		s.items = append(s.items, item)
	}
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
		// Other layout workers may still be changing flags on elements
		// in pending or moved. Let build reset them after layout joins.
		h.built = false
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
