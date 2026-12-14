/******************************************************************************/
/* draw_instance_paint_order.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"cmp"
	"slices"
)

// Paint order
//
// The ordered UI pass (orderedUIPass) draws every captured ordered UI
// instance in paint order, and one draw covers only consecutive captured
// instances of one group. A group's Instances are in the order they were
// added, which drifts from paint order as the UI changes, so an ordered UI
// group keeps its captured instances in paint order instead. Instances of a
// group that paint one after another are then adjacent, and the number of
// draws grows with how often paint switches between groups rather than with
// the size of the UI:
//
//   - A whole capture (captureAll) sorts the instances it captured
//     (sortPaintOrder) and writes that order back into the group's
//     Instances, so the next whole capture finds them nearly sorted, and
//     its byte comparisons find them where the last capture put them.
//     Sorting sets aside the few instances out of order and merges them
//     back, so a nearly sorted group costs one pass.
//   - A retained capture (captureRetainedChanges) moves instances only when
//     an instance's paint order changed and no longer fits between its
//     neighbours (restorePaintOrder). It merges the instances whose paint
//     order changed back into the others. A change to an instance's data or
//     clip planes moves nothing.
//
// Either capture uploads the range of captured indexes that moving changed.
//
// Paint order is a placement's RootZ, Manager and Order (comparePaintKey).
// Instances with equal keys keep their captured order, as the pass's stable
// sort does; the UI paint gives each instance it paints in a view its own
// key.
//
// A group is kept in paint order only while every instance it captures is
// an ordered UI instance and it captures no bound data or models, which are
// not laid out one entry per captured instance. The pass draws any other
// group correctly, only in more draws.

// paintOrder is a view state's record of keeping its captured instances in
// paint order, and the space it reuses to do so. Only the capture uses it.
type paintOrder struct {
	sorted bool    // the captured instances are in paint order
	moved  []int32 // captured indexes whose paint key changed this round
	perm   []int32 // perm[i] is the captured index of the instance to move to i
	aside  []int32 // instances set aside while sorting
	held   []byte  // the captured bytes of the instance being moved
}

// comparePaintKey orders two placements as the ordered UI pass paints them.
func comparePaintKey(a, b *UIPaintPlacement) int {
	if c := cmp.Compare(a.RootZ, b.RootZ); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Manager, b.Manager); c != 0 {
		return c
	}
	return cmp.Compare(a.Order, b.Order)
}

// capturedOrder is the placements of a group's captured instances, by
// captured index.
type capturedOrder []UIPaintPlacement

// compare orders two captured indexes by their instances' paint order.
// Equal keys keep the order of the indexes.
func (o capturedOrder) compare(a, b int32) int {
	if c := comparePaintKey(&o[a], &o[b]); c != 0 {
		return c
	}
	return cmp.Compare(a, b)
}

// sortPaintOrder sorts the instances captureAll just captured into paint
// order, when the group can be kept in it. It returns the range [lo, hi) of
// captured indexes that sorting changed.
func (d *DrawInstanceGroup) sortPaintOrder(state *DrawInstanceViewState) (lo, hi int) {
	p := &state.paint
	order := state.frameData.uiOrder
	p.sorted = len(order) == len(state.visible) && len(state.boundInstanceData) == 0 &&
		d.Mesh.virtual == nil
	if !p.sorted {
		return 0, 0
	}
	perm := p.perm[:0]
	for i := range order {
		perm = append(perm, int32(i))
	}
	p.aside = sortMostlySorted(perm, p.aside, capturedOrder(order).compare)
	p.perm = perm
	lo, hi = state.permuteCaptured(d.instanceSize)
	// The visible instances take the places in Instances that the instances
	// now captured at their indexes were collected from.
	for i := lo; i < hi; i++ {
		d.Instances[state.visibleAt[i]] = state.visible[i]
	}
	return lo, hi
}

// restorePaintOrder moves the instances whose paint key changed this round
// (paint.moved) to their places in paint order, if any no longer fits
// between its neighbours. The other instances kept their keys, so they are
// still in order: the moved ones are sorted and merged back into them. It
// returns the range [lo, hi) of captured indexes between the first and last
// that changed.
func (d *DrawInstanceGroup) restorePaintOrder(state *DrawInstanceViewState) (lo, hi int) {
	p := &state.paint
	order := state.frameData.uiOrder
	if !p.sorted || fitPaintOrder(order, p.moved) {
		return 0, 0
	}
	// perm lists the instances that kept their keys, followed by room for
	// the moved ones.
	slices.Sort(p.moved)
	perm := p.perm[:0]
	moved := p.moved
	for i := range order {
		if len(moved) > 0 && moved[0] == int32(i) {
			moved = moved[1:]
			continue
		}
		perm = append(perm, int32(i))
	}
	kept := len(perm)
	perm = append(perm, p.moved...)
	p.perm = perm
	compare := capturedOrder(order).compare
	slices.SortFunc(p.moved, compare)
	mergeAside(perm, kept, p.moved, compare)
	lo, hi = state.permuteCaptured(d.instanceSize)
	for i := lo; i < hi; i++ {
		state.retained.slots[state.visible[i].Base()] = int32(i)
	}
	return lo, hi
}

// fitPaintOrder reports whether each captured instance at indexes is in
// paint order with its neighbours. The captured instances are in paint order
// when every instance whose key changed is.
func fitPaintOrder(order []UIPaintPlacement, indexes []int32) bool {
	for _, i := range indexes {
		if i > 0 && comparePaintKey(&order[i-1], &order[i]) > 0 {
			return false
		}
		if int(i) < len(order)-1 && comparePaintKey(&order[i], &order[i+1]) > 0 {
			return false
		}
	}
	return true
}

// permuteCaptured moves the captured instances, packed stride bytes each,
// so that captured index i holds the instance that was at paint.perm[i]: its
// bytes, placement and visible entry. It returns the range [lo, hi) of
// indexes that changed. It follows each cycle of the permutation, holding
// one instance aside at a time, and leaves paint.perm as the identity.
func (s *DrawInstanceViewState) permuteCaptured(stride int) (lo, hi int) {
	perm := s.paint.perm
	lo, hi = 0, len(perm)
	for lo < hi && perm[lo] == int32(lo) {
		lo++
	}
	for hi > lo && perm[hi-1] == int32(hi-1) {
		hi--
	}
	if lo == hi {
		return lo, hi
	}
	raw, order, visible := s.frameData.raw, s.frameData.uiOrder, s.visible
	held := slices.Grow(s.paint.held[:0], stride)[:stride]
	s.paint.held = held
	for start := lo; start < hi; start++ {
		if perm[start] == int32(start) {
			continue
		}
		copy(held, raw[start*stride:])
		heldOrder, heldVisible := order[start], visible[start]
		to := start
		for {
			from := int(perm[to])
			perm[to] = int32(to)
			if from == start {
				copy(raw[to*stride:(to+1)*stride], held)
				order[to], visible[to] = heldOrder, heldVisible
				break
			}
			copy(raw[to*stride:(to+1)*stride], raw[from*stride:(from+1)*stride])
			order[to], visible[to] = order[from], visible[from]
			to = from
		}
	}
	return lo, hi
}

// sortMostlySorted sorts perm by compare, which must order every two
// entries, cheaply when few entries are out of place. It keeps a sorted run
// in a single pass, setting aside each entry that breaks it, or the run's
// last entry when that is the one out of place, then sorts the entries set
// aside and merges them back. aside is reused space; it returns it for
// reuse.
func sortMostlySorted(perm, aside []int32, compare func(a, b int32) int) []int32 {
	aside = aside[:0]
	kept := 0
	for _, v := range perm {
		switch {
		case kept == 0 || compare(perm[kept-1], v) < 0:
			perm[kept] = v
			kept++
		case kept == 1 || compare(perm[kept-2], v) < 0:
			aside = append(aside, perm[kept-1])
			perm[kept-1] = v
		default:
			aside = append(aside, v)
		}
	}
	slices.SortFunc(aside, compare)
	mergeAside(perm, kept, aside, compare)
	return aside
}

// mergeAside merges the sorted entries aside into the sorted entries
// perm[:kept], filling perm, which holds exactly both.
func mergeAside(perm []int32, kept int, aside []int32, compare func(a, b int32) int) {
	i, j := kept-1, len(aside)-1
	for to := len(perm) - 1; j >= 0; to-- {
		if i >= 0 && compare(perm[i], aside[j]) > 0 {
			perm[to] = perm[i]
			i--
		} else {
			perm[to] = aside[j]
			j--
		}
	}
}
