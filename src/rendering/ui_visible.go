/******************************************************************************/
/* ui_visible.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import "kaijuengine.com/matrix"

// UI visible spans
//
// A scroll node paints all of its content, in view or not (see
// ui_nodes.go), and batching joins the rows of a list into a few runs that
// each reach across the whole list (see ui_batch.go). Drawing whole runs
// would draw every row on every frame, so each run draws only the spans of
// its instances that can show inside its node's clip:
//
//   - Each run keeps a coarse index of its instances' bounds, in its node's
//     content space: the union of every uiBlockSize instances (a block), and
//     of every uiPageSize blocks (a page). Finding what shows costs a test
//     per page, and a test per block only in the pages the clip cuts, so a
//     run of a million instances costs about a thousand tests.
//   - A run's spans are found again only when its node's offset or clip
//     differs from the one they were found for, or its index changed. An
//     idle frame costs a comparison per run, and a scroll the runs of the
//     nodes it moved.
//   - Blocks that show and are fewer than uiSpanGap instances apart join one
//     span, and a run makes at most uiRunSpans draws: past them, its last
//     span reaches to its last block that shows. A list paints its rows in
//     order, so what shows of one of its runs is one span. Content painted
//     one column after another, such as a sidebar and a page that scroll
//     together, shows as a span per column, each drawn without the rest of
//     its column. A table scrolled sideways shows a part of every row, which
//     the cap keeps to a few draws: a draw costs more than a few hundred
//     instances that clip to nothing.
//   - A block that would start a span is read instance by instance, and the
//     span starts at its first instance that shows. Where paint jumps across
//     the clip, such as from the bottom of one column to the top of the
//     next, a block's bounds show though none of its instances does.
//   - Instances inside a span that do not show are drawn, and the vertex
//     shader clips them to nothing. Leaving out the others changes no pixel:
//     their bounds hold every pixel they can touch (see
//     UIPaintPlacement.Bounds), and the shader clips every instance to its
//     node's clip.
//   - The index is built with the runs. A move within reach (see UI
//     batching) bounds the block of each moved instance again, and grows its
//     page and run to hold the block. Pages and runs shrink back only when
//     the runs are built again; blocks stay exact, so a grown page costs
//     tests, never draws.
//   - An instance of unknown or non-finite bounds shows in any clip that
//     holds something. One of empty bounds draws nothing, so it shows
//     nowhere.

const (
	// uiBlockSize is how many of a run's instances a block bounds.
	uiBlockSize = 16
	// uiPageSize is how many of a run's blocks a page bounds.
	uiPageSize = 64
	// uiSpanGap is how many instances that do not show a run draws rather
	// than make another draw.
	uiSpanGap = 256
	// uiRunSpans is the most draws a run makes.
	uiRunSpans = 4
)

// uiSpan is a range of a run's instances, by captured index, that one draw
// covers.
type uiSpan struct{ first, count uint32 }

// uiBlock bounds uiBlockSize of a run's instances.
type uiBlock struct {
	bounds matrix.Vec4
	stale  bool // listed in orderedUIPass.staleBlocks
}

// uiBlockRef is a block, by its index in orderedUIPass.blocks, of a run.
type uiBlockRef struct{ run, block uint32 }

// shownBounds returns the bounds the pass finds out with whether the
// instance shows: its Bounds when they hold something and are finite,
// nothing when they are empty and finite, and everything otherwise.
func (p *UIPaintPlacement) shownBounds() matrix.Vec4 {
	b := &p.Bounds
	switch {
	case batchableUIBounds(b):
		return *b
	case uiEmpty(*b) && finiteUIBounds(b):
		return emptyUIBounds
	}
	return unboundedUI
}

// finiteUIBounds reports whether b holds neither NaN nor an infinity.
func finiteUIBounds(b *matrix.Vec4) bool {
	for _, v := range b {
		if !(matrix.Abs(v) <= matrix.FloatMax) {
			return false
		}
	}
	return true
}

// shows reports whether b, in the node's content space, and the node's
// clip share a point. Touching counts, as it does for batching. A clip that
// holds nothing shows nothing: the vertex shader clips every vertex to both
// of its edges on each axis.
func (n *UINode) shows(b *matrix.Vec4) bool {
	o, c := &n.Offset, &n.Clip
	x0, y0, x1, y1 := b[0]+o[0], b[1]+o[1], b[2]+o[0], b[3]+o[1]
	return x0 <= x1 && y0 <= y1 && c[0] <= c[2] && c[1] <= c[3] &&
		x0 <= c[2] && x1 >= c[0] && y0 <= c[3] && y1 >= c[1]
}

// holds reports whether everything inside b, in the node's content space,
// is inside its clip.
func (n *UINode) holds(b *matrix.Vec4) bool {
	o, c := &n.Offset, &n.Clip
	return b[0]+o[0] >= c[0] && b[2]+o[0] <= c[2] && b[1]+o[1] >= c[1] && b[3]+o[1] <= c[3]
}

// blockCount returns how many blocks bound the run's instances.
func (r *uiDrawRun) blockCount() uint32 { return (r.count + uiBlockSize - 1) / uiBlockSize }

// pageCount returns how many pages bound the run's blocks.
func (r *uiDrawRun) pageCount() uint32 { return (r.blockCount() + uiPageSize - 1) / uiPageSize }

// blockRange returns the captured indexes [first, end) that the run's
// block b bounds, b counted from the run's first block.
func (r *uiDrawRun) blockRange(b uint32) (first, end uint32) {
	first = r.first + b*uiBlockSize
	return first, min(first+uiBlockSize, r.first+r.count)
}

// blockBounds returns the union of the shown bounds of the instances that
// the run's block b bounds.
func (r *uiDrawRun) blockBounds(b uint32) matrix.Vec4 {
	order := r.state.frameData.uiOrder
	first, end := r.blockRange(b)
	if int(end) > len(order) {
		return unboundedUI
	}
	bounds := emptyUIBounds
	for i := first; i < end; i++ {
		at := &order[i]
		if batchableUIBounds(&at.Bounds) { // most are, and need no copy
			growUIBounds(&bounds, &at.Bounds)
			continue
		}
		shown := at.shownBounds()
		growUIBounds(&bounds, &shown)
	}
	return bounds
}

// indexRuns builds every run's blocks and pages, and bounds each run by them.
func (p *orderedUIPass) indexRuns() {
	p.blocks, p.pages = p.blocks[:0], p.pages[:0]
	p.staleBlocks = p.staleBlocks[:0]
	for r := range p.runs {
		run := &p.runs[r]
		run.blocks, run.pages = uint32(len(p.blocks)), uint32(len(p.pages))
		run.bounds = emptyUIBounds
		for b := range run.blockCount() {
			bounds := run.blockBounds(b)
			if b%uiPageSize == 0 {
				p.pages = append(p.pages, emptyUIBounds)
			}
			growUIBounds(&p.pages[len(p.pages)-1], &bounds)
			growUIBounds(&run.bounds, &bounds)
			p.blocks = append(p.blocks, uiBlock{bounds: bounds})
		}
		run.spansStale = true
	}
}

// markBlockStale notes that captured index i of run r moved, so the block
// that bounds it is out of date.
func (p *orderedUIPass) markBlockStale(r, i uint32) {
	run := &p.runs[r]
	ref := uiBlockRef{r, run.blocks + (i-run.first)/uiBlockSize}
	if block := &p.blocks[ref.block]; !block.stale {
		block.stale = true
		p.staleBlocks = append(p.staleBlocks, ref)
	}
}

// refreshBlocks bounds every stale block again, and grows its page and run
// to hold it.
func (p *orderedUIPass) refreshBlocks() {
	for _, ref := range p.staleBlocks {
		run := &p.runs[ref.run]
		block := &p.blocks[ref.block]
		b := ref.block - run.blocks
		block.bounds, block.stale = run.blockBounds(b), false
		growUIBounds(&p.pages[run.pages+b/uiPageSize], &block.bounds)
		growUIBounds(&run.bounds, &block.bounds)
		run.spansStale = true
	}
	p.staleBlocks = p.staleBlocks[:0]
}

// show brings the spans of every run up to date with nodes, the nodes
// captured with the frame being drawn. A run whose node did not move and
// whose index did not change keeps its spans.
func (p *orderedUIPass) show(nodes []UINode) {
	for r := range p.runs {
		run := &p.runs[r]
		if node := capturedUINode(nodes, run.node); run.spansStale || node != run.shownIn {
			p.findSpans(run, node)
		}
	}
}

// findSpans sets the spans of run to those of its instances that can show
// with its node placed at node.
func (p *orderedUIPass) findSpans(run *uiDrawRun, node UINode) {
	run.shownIn, run.spansStale, run.spanCount = node, false, 0
	switch {
	case !node.shows(&run.bounds):
		return
	case node.holds(&run.bounds):
		run.addSpan(run.first, run.first+run.count)
		return
	}
	blocks := p.blocks[run.blocks : run.blocks+run.blockCount()]
	pages := p.pages[run.pages : run.pages+run.pageCount()]
	for pg := range pages {
		if !node.shows(&pages[pg]) {
			continue
		}
		lo := uint32(pg) * uiPageSize
		hi := min(lo+uiPageSize, uint32(len(blocks)))
		if node.holds(&pages[pg]) {
			first, _ := run.blockRange(lo)
			_, end := run.blockRange(hi - 1)
			run.addSpan(first, end)
			continue
		}
		for b := lo; b < hi; b++ {
			if node.shows(&blocks[b].bounds) {
				run.addBlock(b, &node)
			}
		}
	}
}

// addBlock adds the run's block b, whose bounds show in node, to its spans.
// A block that would start a span is read instance by instance first, and
// the span starts at its first instance that shows: a block's bounds can
// show where none of its instances does, where paint jumps across the
// clip, such as from the bottom of one column to the top of the next.
func (r *uiDrawRun) addBlock(b uint32, node *UINode) {
	first, end := r.blockRange(b)
	if !r.joinsSpan(first) {
		if first = r.firstShown(first, end, node); first == end {
			return
		}
	}
	r.addSpan(first, end)
}

// firstShown returns the first of the run's captured indexes [first, end)
// whose instance shows in node, end when none does.
func (r *uiDrawRun) firstShown(first, end uint32, node *UINode) uint32 {
	order := r.state.frameData.uiOrder
	if int(end) > len(order) {
		return first
	}
	for ; first < end; first++ {
		if shown := order[first].shownBounds(); node.shows(&shown) {
			break
		}
	}
	return first
}

// joinsSpan reports whether instances from captured index first on, which
// follow every span the run holds, join its last span: when they are fewer
// than uiSpanGap instances past it, or the run holds uiRunSpans spans
// already.
func (r *uiDrawRun) joinsSpan(first uint32) bool {
	n := r.spanCount
	if n == 0 {
		return false
	}
	last := &r.spans[n-1]
	return n == uiRunSpans || first-(last.first+last.count) < uiSpanGap
}

// addSpan adds the captured indexes [first, end), which follow every span
// the run holds, to its spans.
func (r *uiDrawRun) addSpan(first, end uint32) {
	if r.joinsSpan(first) {
		last := &r.spans[r.spanCount-1]
		last.count = end - last.first
		return
	}
	r.spans[r.spanCount] = uiSpan{first, end - first}
	r.spanCount++
}

// drawnSpans returns the spans the run draws this frame.
func (r *uiDrawRun) drawnSpans() []uiSpan { return r.spans[:r.spanCount] }
