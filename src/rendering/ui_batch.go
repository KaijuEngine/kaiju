/******************************************************************************/
/* ui_batch.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
)

// UI batching
//
// The ordered UI pass draws the captured ordered UI instances in paint
// order, and one draw covers consecutive captured instances of one group.
// Paint switches groups with every change of material: a settings row
// paints a panel, label glyphs, another panel, more glyphs. Drawing every
// switch made draws grow with the elements in view. Instances that share no
// pixel draw the same in either order, so, as WebRender's alpha batching
// does, an instance joins an earlier run of its own group when nothing drawn
// after that run overlaps it:
//
//   - Paint order is a merge of the groups' captured orders, which the
//     capture keeps in paint order (see draw_instance_paint_order.go), so
//     it costs a comparison per instance and no sort. Each step takes a
//     block: the instances of one group that paint before any other
//     group's next one.
//   - A block is cut into segments: instances that share a run key (scroll
//     node, clip axes) and have known bounds. A segment joins its group's
//     latest run when it continues the run in the instance buffer and is
//     clear of every run drawn after it (see uiRunCover); otherwise it
//     starts a new run. Joining only a group's latest run keeps each run's
//     instances contiguous, because the group is in paint order.
//   - Bounds are in their node's content space, so they only compare
//     within one node. A segment never moves past a run of another node,
//     whose content a scroll moves under it. An instance of unknown bounds
//     (a custom shader, a projective transform), or of empty ones, is a
//     barrier: nothing moves past it, and it moves past nothing.
//   - Touching counts as overlapping. Bounds hold a margin for the GPU's
//     rounding (see UIPaintPlacement.Bounds), so no pixel center can fall
//     inside two instances that the runs reorder.
//   - Covers are kept for the latest uiBatchLookback runs only, with a few
//     boxes each, so a segment costs a bounded number of tests.
//
// Bounds now decide the runs, and they change as instances move. A scroll
// moves no content-space bounds, so it changes nothing here. For other
// moves, each segment keeps how far it was from the covers it was tested
// against (uiSegment.slack), and each run how close a segment that moved
// past it came (uiDrawRun.gap). Half the smaller of the two is how far the
// segment's instances may move (its reach): while every instance stays
// within its reach, every two instances that the runs reorder stay apart.
// So a move costs a containment test per moved instance, and bounding the
// block of its run's index that holds it again (see ui_visible.go), and
// only a move past its reach builds the runs again. An instance that moves
// past its reach is marked moving: in the runs built next it is a barrier,
// which may move anywhere, so an animation costs one rebuild rather than
// one per frame. The marks last while the group's captured order does.
// More than uiMovingLimit instances past their reach at once are a layout
// change: the runs are built again with no marks.

// uiBatchLookback is how many of the latest runs a segment may move past.
const uiBatchLookback = 16

// uiCoverBoxes is how many of a run's latest segments its cover keeps
// apart.
const uiCoverBoxes = 8

// uiMovingLimit is the most instances a frame marks moving. More instances
// past their reach at once are a layout change rather than an animation:
// the runs are built again without barriers.
const uiMovingLimit = 64

// uiSegment is a stretch of one group's instances that joined a run
// together.
type uiSegment struct {
	// bounds is the union of the instances' bounds when the runs were built.
	bounds matrix.Vec4
	// slack is how far bounds was from the covers it moved past, or
	// matrix.FloatMax when it moved past none.
	slack matrix.Float
	run   uint32
	// barrier is set for an instance of unknown bounds, or one marked
	// moving, which the runs never reorder.
	barrier bool
}

// uiRunCover is what a run draws on, kept while runs are built: the union
// of everything it holds, the bounds of its latest uiCoverBoxes segments,
// and the union of its earlier ones. A segment moving past the run tests
// the whole union first, which in content painted from top to bottom is
// usually clear already, and the finer boxes only when it is not.
type uiRunCover struct {
	all, older matrix.Vec4
	recent     [uiCoverBoxes]matrix.Vec4
	n          int // segments added
}

func (c *uiRunCover) reset() {
	c.all, c.older, c.n = emptyUIBounds, emptyUIBounds, 0
}

// add grows the cover to hold b, the bounds of a segment, which are
// batchable or unboundedUI.
func (c *uiRunCover) add(b matrix.Vec4) {
	if uiEmpty(b) {
		return
	}
	growUIBounds(&c.all, &b)
	slot := c.n % uiCoverBoxes
	if c.n >= uiCoverBoxes {
		growUIBounds(&c.older, &c.recent[slot])
	}
	c.recent[slot] = b
	c.n++
}

// separation returns how far b is from everything the cover holds, zero or
// less when they overlap.
func (c *uiRunCover) separation(b matrix.Vec4) matrix.Float {
	if s := uiSeparation(c.all, b); s > 0 {
		return s
	}
	gap := uiSeparation(c.older, b)
	for i := range min(c.n, uiCoverBoxes) {
		if gap <= 0 {
			break
		}
		gap = min(gap, uiSeparation(c.recent[i], b))
	}
	return gap
}

// uiSeparation returns how far apart a and b are along the axis that
// separates them most: positive when they are apart, zero when they touch
// and negative when they overlap. Neither may hold NaN.
func uiSeparation(a, b matrix.Vec4) matrix.Float {
	s := b[0] - a[2]
	if d := a[0] - b[2]; d > s {
		s = d
	}
	if d := b[1] - a[3]; d > s {
		s = d
	}
	if d := a[1] - b[3]; d > s {
		s = d
	}
	return s
}

// batchableUIBounds reports whether the runs may reorder an instance with
// bounds b: they are known, hold something and are finite. NaN, or the
// difference of two infinities, compares as neither apart from nor
// overlapping anything.
func batchableUIBounds(b *matrix.Vec4) bool {
	return -matrix.FloatMax <= b[0] && b[0] <= b[2] && b[2] <= matrix.FloatMax &&
		-matrix.FloatMax <= b[1] && b[1] <= b[3] && b[3] <= matrix.FloatMax && *b != (matrix.Vec4{})
}

// growUIBounds grows dst to hold b. Unlike the min and max built-ins it
// does not carry NaN over, which makes it several times faster: it is only
// given bounds without NaN, such as those batchableUIBounds accepts or
// shownBounds returns.
func growUIBounds(dst, b *matrix.Vec4) {
	if b[0] < dst[0] {
		dst[0] = b[0]
	}
	if b[1] < dst[1] {
		dst[1] = b[1]
	}
	if b[2] > dst[2] {
		dst[2] = b[2]
	}
	if b[3] > dst[3] {
		dst[3] = b[3]
	}
}

// uiEmpty reports whether b holds nothing.
func uiEmpty(b matrix.Vec4) bool { return b[0] > b[2] || b[1] > b[3] }

// containsUIBounds reports whether outer holds inner. An empty inner draws
// nothing, so anything holds it.
func containsUIBounds(outer, inner matrix.Vec4) bool {
	return uiEmpty(inner) || (inner[0] >= outer[0] && inner[1] >= outer[1] &&
		inner[2] <= outer[2] && inner[3] <= outer[3])
}

// planUI applies the same ordering, scroll visibility and clip constraints
// to every backend. Individual recorders translate runs into native draws.
func (g *GPUDevice) planUI(draws []ShaderDraw, active []bool, view *RenderView, mask RenderLayerMask, width, height uint32) []uiDrawRun {
	extent := vk.Extent2D{Width: width, Height: height}
	pass := g.orderedUIPassFor(view)
	clipSpace := matrix.Vec2i{}
	if sc := &g.LogicalDevice.SwapChain; sc.renderPercent > 0 && sc.renderPercent < 100 && view != nil && view.Target() == nil {
		clipSpace = sc.Extent
	}
	if pass.clipSpace != clipSpace || !pass.current(draws, active, view, mask, extent) || !pass.refreshBounds() {
		pass.clipSpace = clipSpace
		pass.rebuild(draws, active, view, mask, extent)
	}
	pass.show(g.uiNodes)
	return pass.runs
}

// current reports whether the runs were built from the orders the groups
// hold now.
func (p *orderedUIPass) current(draws []ShaderDraw, active []bool, view *RenderView, mask RenderLayerMask, extent vk.Extent2D) bool {
	if p.extent != extent {
		return false
	}
	n := 0
	for i := range draws {
		if !active[i] {
			continue
		}
		for j := range draws[i].instanceGroups {
			group := &draws[i].instanceGroups[j]
			if !group.IsReady() || !group.MatchesLayer(mask) {
				continue
			}
			state := group.viewStateForView(view)
			if n == len(p.sources) || p.sources[n] != (orderedUISource{state, i, j, state.frameData.uiOrderGen}) {
				return false
			}
			n++
		}
	}
	return n == len(p.sources)
}

// rebuild merges the groups' captured orders into paint order, batches
// them into runs (see UI batching above) and indexes the runs' bounds (see
// ui_visible.go).
func (p *orderedUIPass) rebuild(draws []ShaderDraw, active []bool, view *RenderView, mask RenderLayerMask, extent vk.Extent2D) {
	p.extent = extent
	p.gather(draws, active, view, mask)
	clear(p.runs)
	p.runs = p.runs[:0]
	p.segments = p.segments[:0]
	for len(p.live) > 0 {
		s, next := p.nextSource()
		p.batch(s, next)
		if p.head(s) == nil {
			p.live = slices.DeleteFunc(p.live, func(l int32) bool { return l == int32(s) })
		}
	}
	for i := range p.runs {
		if run := &p.runs[i]; len(run.extraAxes) > 0 {
			axes := run.extraAxes
			if p.clipSpace[0] > 0 && extent.Width > 0 && extent.Height > 0 {
				// Clip slabs use centered window coordinates. Test their
				// equations at the centers of the lower-resolution pixels.
				axes = slices.Clone(axes)
				for j := range axes {
					axes[j][0] *= matrix.Float(p.clipSpace[0]) / matrix.Float(extent.Width)
					axes[j][1] *= matrix.Float(p.clipSpace[1]) / matrix.Float(extent.Height)
				}
			}
			run.scissors = appendUIClipScissors(nil, extent, axes)
		}
	}
	p.indexRuns()
}

// gather lists the groups to draw as sources and readies the space kept
// for each. A source's moving marks survive only while it holds the same
// captured order.
func (p *orderedUIPass) gather(draws []ShaderDraw, active []bool, view *RenderView, mask RenderLayerMask) {
	n := 0
	for i := range draws {
		if !active[i] {
			continue
		}
		for j := range draws[i].instanceGroups {
			group := &draws[i].instanceGroups[j]
			if !group.IsReady() || !group.MatchesLayer(mask) {
				continue
			}
			state := group.viewStateForView(view)
			source := orderedUISource{state, i, j, state.frameData.uiOrderGen}
			if n == len(p.sources) || p.sources[n] != source {
				if n == len(p.sources) {
					p.sources = append(p.sources, source)
				}
				p.sources[n] = source
				if n < len(p.moving) {
					p.moving[n] = p.moving[n][:0]
				}
			}
			n++
		}
	}
	clear(p.sources[n:])
	p.sources = p.sources[:n]
	p.heads = slices.Grow(p.heads[:0], n)[:n]
	clear(p.heads)
	p.lastRun = slices.Grow(p.lastRun[:0], n)[:n]
	for s := range p.lastRun {
		p.lastRun[s] = -1
	}
	p.segOf = growSlices(p.segOf, n)
	p.perm = growSlices(p.perm, n)
	p.live = p.live[:0]
	for s := range p.sources {
		f := &p.sources[s].state.frameData
		// The runs read every bounds now.
		f.uiMoved, f.uiMovedAll = f.uiMoved[:0], false
		count := len(f.uiOrder)
		p.segOf[s] = slices.Grow(p.segOf[s][:0], count)[:count]
		p.perm[s] = p.perm[s][:0]
		if !p.sources[s].state.paint.sorted && count > 1 {
			p.sortSource(s)
		}
		if s < len(p.moving) && len(p.moving[s]) != count {
			p.moving[s] = p.moving[s][:0]
		}
		if count > 0 {
			p.live = append(p.live, int32(s))
		}
	}
}

// growSlices returns s with at least n slices, keeping the storage of those
// it had.
func growSlices[T any](s [][]T, n int) [][]T {
	if len(s) < n {
		s = append(s, make([][]T, n-len(s))...)
	}
	return s
}

// sortSource lists the captured indexes of a group that is not kept in
// paint order (see paintOrder.sorted) in paint order. Equal keys keep their
// captured order, as the merge does across groups.
func (p *orderedUIPass) sortSource(s int) {
	order := p.sources[s].state.frameData.uiOrder
	perm := p.perm[s][:0]
	for i := range order {
		perm = append(perm, uint32(i))
	}
	slices.SortStableFunc(perm, func(a, b uint32) int { return comparePaintKey(&order[a], &order[b]) })
	p.perm[s] = perm
}

// index returns the captured index of source s that paints at pos among
// its instances.
func (p *orderedUIPass) index(s int, pos uint32) uint32 {
	if perm := p.perm[s]; len(perm) > 0 {
		return perm[pos]
	}
	return pos
}

// head returns the placement of the next instance of source s to batch,
// nil when it has none left.
func (p *orderedUIPass) head(s int) *UIPaintPlacement {
	order := p.sources[s].state.frameData.uiOrder
	if int(p.heads[s]) >= len(order) {
		return nil
	}
	return &order[p.index(s, p.heads[s])]
}

// nextSource returns the live source whose next instance paints first,
// and the one whose next instance paints after it, -1 for none. Equal keys
// paint in source order.
func (p *orderedUIPass) nextSource() (first, second int) {
	first, second = -1, -1
	var a, b *UIPaintPlacement
	for _, l := range p.live {
		s := int(l)
		at := p.head(s)
		switch {
		case first < 0 || comparePaintKey(at, a) < 0:
			first, second, a, b = s, first, at, a
		case second < 0 || comparePaintKey(at, b) < 0:
			second, b = s, at
		}
	}
	return first, second
}

// batch places the next block of source s into runs, segment by segment:
// its instances that paint before the next instance of source next, or all
// that are left when next is -1.
func (p *orderedUIPass) batch(s, next int) {
	order := p.sources[s].state.frameData.uiOrder
	limit := paintLimit{first: s < next}
	if next >= 0 {
		limit.at = p.head(next)
	}
	moving := p.movingOf(s)
	sorted := len(p.perm[s]) == 0
	pos := p.heads[s]
	for {
		first := p.index(s, pos)
		at := &order[first]
		seg := uiSegment{bounds: at.drawBounds(), slack: matrix.FloatMax}
		seg.barrier = !batchableUIBounds(&at.Bounds) || (moving != nil && moving[first])
		count := uint32(1)
		// A group out of paint order makes segments of one instance.
		for sorted && !seg.barrier && int(first+count) < len(order) {
			k := first + count
			next := &order[k]
			if !batchableUIBounds(&next.Bounds) || (moving != nil && moving[k]) || !sameUIRunKey(at, next) || !limit.after(next) {
				break
			}
			growUIBounds(&seg.bounds, &next.Bounds)
			count++
		}
		p.place(s, first, count, at, &seg)
		pos += count
		if int(pos) == len(order) || !limit.after(&order[p.index(s, pos)]) {
			break
		}
	}
	p.heads[s] = pos
}

// paintLimit is the next instance of another source, which ends a block:
// at, nil when no other source has instances left, and first, whether the
// block's source comes before at's, which wins ties.
type paintLimit struct {
	at    *UIPaintPlacement
	first bool
}

// after reports whether the limit paints after a. Instances of one manager
// and root share their RootZ and Manager, so most comparisons are of Order
// alone.
func (l paintLimit) after(a *UIPaintPlacement) bool {
	b := l.at
	if b == nil {
		return true
	}
	if a.RootZ == b.RootZ && a.Manager == b.Manager {
		return a.Order < b.Order || (a.Order == b.Order && l.first)
	}
	c := comparePaintKey(a, b)
	return c < 0 || (c == 0 && l.first)
}

// sameUIRunKey reports whether two placements of one group can share a
// run: one view, scroll node and set of clip planes.
func sameUIRunKey(a, b *UIPaintPlacement) bool {
	return a.View == b.View && a.Node == b.Node && sameUIAxes(&a.Axes, &b.Axes) && slices.Equal(a.ExtraAxes, b.ExtraAxes)
}

// uiAxesWords is how many 64-bit words a set of clip axes takes, which
// depends on the size of matrix.Float (see the F64 build tag).
const uiAxesWords = unsafe.Sizeof([UIPaintAxes]matrix.Vec4{}) / 8

// sameUIAxes reports whether two sets of clip axes push the same constants.
// Comparing their bits is several times faster than comparing them float by
// float, and pushes the same constants either way.
func sameUIAxes(a, b *[UIPaintAxes]matrix.Vec4) bool {
	return *(*[uiAxesWords]uint64)(unsafe.Pointer(a)) == *(*[uiAxesWords]uint64)(unsafe.Pointer(b))
}

// place adds the segment of count instances of source s from captured
// index first to its group's latest run, if it continues the run and is
// clear of every run after it, and to a new run otherwise.
func (p *orderedUIPass) place(s int, first, count uint32, at *UIPaintPlacement, seg *uiSegment) {
	tested := seg.bounds
	if seg.barrier {
		tested = unboundedUI
	}
	r := int(p.lastRun[s])
	joined := false
	if r >= 0 {
		run := &p.runs[r]
		if run.first+run.count == first && run.view == at.View && run.node == at.Node &&
			sameUIAxes(&run.axes, &at.Axes) && slices.Equal(run.extraAxes, at.ExtraAxes) {
			seg.slack, joined = p.clearAfter(r, at.Node, tested)
		}
	}
	if joined {
		p.runs[r].count += count
		for q := r + 1; q < len(p.runs); q++ {
			p.runs[q].gap = min(p.runs[q].gap, seg.slack)
		}
	} else {
		source := &p.sources[s]
		r = len(p.runs)
		p.runs = append(p.runs, uiDrawRun{
			state:     source.state,
			draw:      source.draw,
			group:     source.group,
			source:    uint32(s),
			first:     first,
			count:     count,
			view:      at.View,
			node:      at.Node,
			axes:      at.Axes,
			extraAxes: at.ExtraAxes,
			gap:       matrix.FloatMax,
		})
		p.lastRun[s] = int32(r)
		p.cover(r).reset()
	}
	p.cover(r).add(tested)
	index := uint32(len(p.segments))
	p.segments = append(p.segments, uiSegment{seg.bounds, seg.slack, uint32(r), seg.barrier})
	segOf := p.segOf[s]
	for k := first; k < first+count; k++ {
		segOf[k] = index
	}
}

// clearAfter reports whether a segment of node with bounds b can move past
// every run after run r, and how far it stays from them.
func (p *orderedUIPass) clearAfter(r int, node uint32, b matrix.Vec4) (matrix.Float, bool) {
	newest := len(p.runs) - 1
	if newest-r > uiBatchLookback {
		return 0, false
	}
	slack := matrix.FloatMax
	for q := r + 1; q <= newest; q++ {
		if p.runs[q].node != node {
			return 0, false
		}
		s := p.cover(q).separation(b)
		if s <= 0 {
			return 0, false
		}
		slack = min(slack, s)
	}
	return slack, true
}

// cover returns the cover of run r, which must be one of the latest
// uiBatchLookback+1 runs.
func (p *orderedUIPass) cover(r int) *uiRunCover {
	return &p.covers[r%len(p.covers)]
}

// reach returns where the instances of seg may move without the runs
// needing to be built again (see UI batching above).
func (p *orderedUIPass) reach(seg *uiSegment) matrix.Vec4 {
	a := min(seg.slack, p.runs[seg.run].gap)
	if seg.barrier || a >= matrix.FloatMax {
		return unboundedUI
	}
	a /= 2
	b := seg.bounds
	return matrix.Vec4{b[0] - a, b[1] - a, b[2] + a, b[3] + a}
}

// movingOf returns source s's moving marks by captured index, nil when it
// has none.
func (p *orderedUIPass) movingOf(s int) []bool {
	if s < len(p.moving) && len(p.moving[s]) > 0 {
		return p.moving[s]
	}
	return nil
}

// refreshBounds brings the runs up to date with the instances that moved
// since the last frame. It reports false when an instance moved past its
// reach: the runs must be built again. Each block of a run's index that
// holds instances that moved reads them again once (see ui_visible.go), so
// a frame costs what moved, and nothing when nothing did.
func (p *orderedUIPass) refreshBounds() bool {
	p.escaped, p.escapedTooMany = p.escaped[:0], false
	for s := range p.sources {
		f := &p.sources[s].state.frameData
		if f.uiMovedAll {
			for i := range f.uiOrder {
				p.move(s, uint32(i))
			}
		} else {
			for _, i := range f.uiMoved {
				p.move(s, i)
			}
		}
		f.uiMoved, f.uiMovedAll = f.uiMoved[:0], false
	}
	if len(p.escaped) > 0 {
		if !p.escapedTooMany {
			p.markMoving()
		}
		return false
	}
	p.refreshBlocks()
	return true
}

// move takes in that captured index i of source s moved: the block that
// bounds it in its run is stale, and it escaped if it left its reach.
func (p *orderedUIPass) move(s int, i uint32) {
	segOf := p.segOf[s]
	if int(i) >= len(segOf) {
		return
	}
	seg := &p.segments[segOf[i]]
	switch {
	case containsUIBounds(p.reach(seg), p.sources[s].state.frameData.uiOrder[i].drawBounds()):
		p.markBlockStale(seg.run, i)
	case len(p.escaped) < uiMovingLimit:
		p.escaped = append(p.escaped, uiMovedInstance{uint32(s), i})
	default:
		p.escapedTooMany = true
	}
}

// markMoving marks the instances that escaped this frame moving.
func (p *orderedUIPass) markMoving() {
	p.moving = growSlices(p.moving, len(p.sources))
	for _, m := range p.escaped {
		count := len(p.sources[m.source].state.frameData.uiOrder)
		moving := p.moving[m.source]
		if len(moving) != count {
			moving = slices.Grow(moving[:0], count)[:count]
			clear(moving)
			p.moving[m.source] = moving
		}
		moving[m.index] = true
	}
}

// uiMovedInstance is a captured index of a source.
type uiMovedInstance struct{ source, index uint32 }
