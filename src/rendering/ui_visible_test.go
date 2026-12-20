/******************************************************************************/
/* ui_visible_test.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"math/rand"
	"testing"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
)

// frameIn captures nodes and every group, brings the pass up to date and
// finds the spans each run draws, as renderOrderedUI does. It reports
// whether the runs were built again.
func (b *batchTest) frameIn(nodes *UINodeTable) (rebuilt bool) {
	nodes.capture()
	rebuilt = b.frame()
	b.pass.show(nodes.captured)
	return rebuilt
}

// inNode moves the instances added from index from on into node.
func (b *batchTest) inNode(from int, node uint32) {
	for _, inst := range b.instances[from:] {
		inst.placement.Node = node
	}
}

// showsIn reports whether an instance placed at p can show inside node,
// worked out apart from the pass: whether its bounds, moved into the view,
// and the clip overlap. Unknown or non-finite bounds hold everything.
func showsIn(p *UIPaintPlacement, node UINode) bool {
	b := p.Bounds
	if b == (matrix.Vec4{}) {
		b = unboundedUI
	}
	for _, v := range b {
		if !(matrix.Abs(v) <= matrix.FloatMax) {
			b = unboundedUI
		}
	}
	o, c := node.Offset, node.Clip
	overlap := func(lo, hi, clipLo, clipHi matrix.Float) bool { return max(lo, clipLo) <= min(hi, clipHi) }
	return overlap(b[0]+o.X(), b[2]+o.X(), c[0], c[2]) && overlap(b[1]+o.Y(), b[3]+o.Y(), c[1], c[3])
}

// expectShown checks that each run draws at most uiRunSpans spans, in
// order and inside its instances, and that they hold every instance of the
// run that can show inside its node. It returns how many instances show and
// how many the pass draws.
func (b *batchTest) expectShown(name string, nodes []UINode) (shown, drawn int) {
	b.t.Helper()
	for i := range b.pass.runs {
		run := &b.pass.runs[i]
		node := capturedUINode(nodes, run.node)
		spans := run.drawnSpans()
		if len(spans) > uiRunSpans {
			b.t.Fatalf("%s: run %d draws %d spans", name, i, len(spans))
		}
		end := run.first
		for _, s := range spans {
			if s.count == 0 || s.first < end || s.first+s.count > run.first+run.count {
				b.t.Fatalf("%s: run %d of [%d, %d) draws spans %v", name, i, run.first, run.first+run.count, spans)
			}
			end = s.first + s.count
			drawn += int(s.count)
		}
		order := run.state.frameData.uiOrder
		for k := run.first; k < run.first+run.count; k++ {
			if !showsIn(&order[k], node) {
				continue
			}
			shown++
			held := false
			for _, s := range spans {
				held = held || (s.first <= k && k < s.first+s.count)
			}
			if !held {
				b.t.Fatalf("%s: run %d leaves out instance %d at %v, which shows in %+v (spans %v)",
					name, i, k, order[k].Bounds, node, spans)
			}
		}
	}
	return shown, drawn
}

// listNode returns a node of nodes whose clip is a 400 x 400 view at the
// top left, scrolled down by y.
func listNode(y float32) UINode {
	return UINode{Offset: matrix.NewVec2(0, -y), Clip: matrix.NewVec4(0, 0, 400, 400)}
}

// spanSlack is the most instances that do not show that a run drawing
// spans spans may draw: what its blocks hold past what shows at each end.
func spanSlack(runs, spans int) int { return runs * spans * 2 * (uiBlockSize - 1) }

func TestUIVisibleSpansFollowTheScroll(t *testing.T) {
	var nodes UINodeTable
	node := nodes.Allocate()
	b := newBatchTest(t, 3)
	b.settingsRows(500) // 40 high each, 7,500 instances in all
	b.inNode(0, node)
	b.frameIn(&nodes)
	b.expect("list", 3)
	for _, y := range []float32{0, 40 * 100, 40*250 + 17, 40 * 490, 40 * 500, -1000, 1e6} {
		nodes.Set(node, listNode(y))
		if b.frameIn(&nodes) {
			t.Fatalf("a scroll to %v built the runs again", y)
		}
		name := fmt.Sprintf("scrolled to %v", y)
		shown, drawn := b.expectShown(name, nodes.captured)
		if drawn > shown+spanSlack(3, 1) {
			t.Errorf("%s: the pass draws %d instances for %d that show", name, drawn, shown)
		}
		if (y < -400 || y > 40*500) && drawn != 0 {
			t.Errorf("%s: the pass draws %d instances of a list out of view", name, drawn)
		}
	}
	// A clip that holds the whole list draws every run whole.
	nodes.Set(node, UINode{Clip: unboundedUI})
	b.frameIn(&nodes)
	if _, drawn := b.expectShown("unclipped", nodes.captured); drawn != len(b.instances) {
		t.Errorf("an unclipped list draws %d of its %d instances", drawn, len(b.instances))
	}
}

func TestUIVisibleSpansOfANodeClippedAway(t *testing.T) {
	var nodes UINodeTable
	node := nodes.Allocate()
	b := newBatchTest(t, 3)
	b.settingsRows(100)
	b.inNode(0, node)
	b.add(0, rect(0, 0, 400, 40)) // a root panel, which no node clips
	b.frameIn(&nodes)
	cases := []UINode{
		// Scrolled past the content.
		{Offset: matrix.Vec2{0, -1e5}, Clip: matrix.Vec4{0, 0, 400, 400}},
		// A nested node that its parent clips away: its clip holds nothing.
		{Offset: matrix.Vec2{0, -400}, Clip: matrix.Vec4{0, 300, 400, 100}},
		{Offset: matrix.Vec2{0, -400}, Clip: matrix.Vec4{500, 0, 300, 400}},
	}
	for i, placed := range cases {
		nodes.Set(node, placed)
		b.frameIn(&nodes)
		_, drawn := b.expectShown(fmt.Sprintf("clipped away %d", i), nodes.captured)
		if drawn != 1 {
			t.Errorf("case %d: the pass draws %d instances, want only the root panel", i, drawn)
		}
	}
}

func TestUIVisibleSpansOfSideBySideColumns(t *testing.T) {
	var nodes UINodeTable
	node := nodes.Allocate()
	// columns columns of rows 40 high, painted one column after another.
	// A row is a panel holding four glyphs, all of one group, so the pass
	// draws them in one run.
	build := func(columns, rows int) *batchTest {
		b := newBatchTest(t, 1)
		width := 400 / float32(columns)
		for c := range columns {
			x := float32(c) * width
			for r := range rows {
				y := float32(r) * 40
				b.add(0, rect(x, y, width-4, 40))
				for i := range 4 {
					b.add(0, rect(x+4+float32(i)*7, y+13, 6, 14))
				}
			}
		}
		b.inNode(0, node)
		return b
	}
	// Two columns show rows 100 to 110 each: a span per column.
	nodes.Set(node, listNode(40*100))
	b := build(2, 300)
	b.frameIn(&nodes)
	b.expect("two columns", 1)
	shown, drawn := b.expectShown("two columns", nodes.captured)
	for i, run := range b.pass.runs {
		if run.spanCount != 2 {
			t.Errorf("run %d draws %d spans of two columns, want 2", i, run.spanCount)
		}
	}
	if drawn > shown+spanSlack(1, 2) {
		t.Errorf("two columns: the pass draws %d instances for %d that show", drawn, shown)
	}
	// Short columns are drawn whole rather than in another draw.
	b = build(2, 20)
	nodes.Set(node, listNode(40*15))
	b.frameIn(&nodes)
	b.expectShown("short columns", nodes.captured)
	for i, run := range b.pass.runs {
		if run.spanCount != 1 {
			t.Errorf("run %d draws %d spans of short columns, want 1", i, run.spanCount)
		}
	}
	// More columns than a run draws spans: the last reaches the last
	// column.
	b = build(uiRunSpans+2, 300)
	nodes.Set(node, listNode(40*100))
	b.frameIn(&nodes)
	b.expectShown("many columns", nodes.captured)
	for i, run := range b.pass.runs {
		if run.spanCount != uiRunSpans {
			t.Errorf("run %d draws %d spans of %d columns, want %d", i, run.spanCount, uiRunSpans+2, uiRunSpans)
		}
	}
}

func TestUIVisibleSpansOfNestedNodes(t *testing.T) {
	var nodes UINodeTable
	outer, inner := nodes.Allocate(), nodes.Allocate()
	b := newBatchTest(t, 3)
	b.settingsRows(50) // rows 0 to 2,000 of the outer node
	b.inNode(0, outer)
	// The inner node is a 400 x 200 box at 2,000 in the outer node's
	// content, scrolling 200 rows of its own.
	from := len(b.instances)
	b.settingsRows(200)
	b.inNode(from, inner)
	place := func(outerY, innerY float32) {
		o := listNode(outerY)
		top := 2000 - matrix.Float(outerY)
		clip := matrix.Vec4{0, max(top, o.Clip[1]), 400, min(top+200, o.Clip[3])}
		nodes.Set(outer, o)
		nodes.Set(inner, UINode{Offset: matrix.Vec2{0, top - matrix.Float(innerY)}, Clip: clip})
	}
	cases := []struct{ outerY, innerY float32 }{
		{0, 0},       // the inner node is below the view
		{1700, 0},    // its top shows
		{1900, 4000}, // all of it shows, scrolled down
		{2300, 4000}, // scrolled above the view
	}
	b.frameIn(&nodes)
	for _, c := range cases {
		place(c.outerY, c.innerY)
		if b.frameIn(&nodes) {
			t.Fatalf("a scroll of nested nodes built the runs again")
		}
		name := fmt.Sprintf("outer at %v, inner at %v", c.outerY, c.innerY)
		shown, drawn := b.expectShown(name, nodes.captured)
		if drawn > shown+spanSlack(len(b.pass.runs), 1) {
			t.Errorf("%s: the pass draws %d instances for %d that show", name, drawn, shown)
		}
		if c.outerY == 0 || c.outerY == 2300 {
			for i, run := range b.pass.runs {
				if run.node == inner && run.spanCount != 0 {
					t.Errorf("%s: run %d of the inner node out of view draws %v", name, i, run.drawnSpans())
				}
			}
		}
	}
	// A scroll of the inner node alone finds the spans of its runs only.
	place(1900, 4000)
	b.frameIn(&nodes)
	const kept = 1 << 30
	for i := range b.pass.runs {
		if run := &b.pass.runs[i]; run.node == outer {
			run.spans[0].first = kept
		}
	}
	place(1900, 4400)
	b.frameIn(&nodes)
	for i, run := range b.pass.runs {
		if (run.node == outer) != (run.spans[0].first == kept) {
			t.Fatalf("a scroll of the inner node found the spans of run %d of node %d again: %v", i, run.node, run.drawnSpans())
		}
	}
	for i := range b.pass.runs {
		b.pass.runs[i].spansStale = true
	}
	b.pass.show(nodes.captured)
	b.expectShown("inner scrolled", nodes.captured)
}

func TestUIVisibleSpansKeepViewsApart(t *testing.T) {
	var nodes UINodeTable
	node := nodes.Allocate()
	view := newRenderView(RenderViewOptions{Name: "layer", LayerMask: RenderLayerAll, UIIsolation: true}, 0)
	setup := func(b *batchTest) {
		for r := range 400 {
			inst := b.add(r%2, rect(0, float32(r)*20, 100, 18))
			if r >= 200 {
				inst.placement.View = view
			}
		}
		b.inNode(0, node)
	}
	// Rows 190 to 210 show: the default view's last ten and the isolated
	// view's first ten.
	nodes.Set(node, listNode(20*190))
	for _, isolated := range []bool{false, true} {
		b := newBatchTest(t, 2)
		setup(b)
		if isolated {
			b.view = newRenderViewFrame(view)
		}
		b.frameIn(&nodes)
		name := fmt.Sprintf("isolated %v", isolated)
		b.expect(name, 2)
		shown, drawn := b.expectShown(name, nodes.captured)
		if shown < 10 {
			t.Errorf("%s: %d instances show, want rows of the view", name, shown)
		}
		if drawn > shown+spanSlack(2, 1) {
			t.Errorf("%s: the pass draws %d instances for %d that show", name, drawn, shown)
		}
	}
}

func TestUIVisibleSpansFollowMovesAndRebuilds(t *testing.T) {
	var nodes UINodeTable
	node := nodes.Allocate()
	nodes.Set(node, listNode(40*500))
	// One group: nothing is moved past it, so any move is within reach.
	b := newBatchTest(t, 1)
	for r := range 1000 {
		b.add(0, rect(0, float32(r)*40, 400, 40))
	}
	b.inNode(0, node)
	b.frameIn(&nodes)
	first := b.instances[0]
	moveTo := func(name string, bounds matrix.Vec4, spans int) {
		t.Helper()
		first.placement.Bounds = bounds
		first.MarkDataChanged()
		if b.frameIn(&nodes) {
			t.Fatalf("%s: a move within reach built the runs again", name)
		}
		b.expectShown(name, nodes.captured)
		if got := b.pass.runs[0].spanCount; got != spans {
			t.Errorf("%s: the run draws %d spans, want %d", name, got, spans)
		}
	}
	moveTo("first row moved into view", rect(0, 40*505, 400, 40), 2)
	moveTo("first row moved out of view", rect(0, 40*20, 400, 40), 1)
	moveTo("first row of unknown bounds", matrix.Vec4{}, 2)
	moveTo("first row of empty bounds", matrix.Vec4{0, 40*505 + 10, 400, 40 * 505}, 1)

	// Settings rows: a glyph nudged across the bottom of the view, within
	// its reach.
	b = newBatchTest(t, 3)
	b.settingsRows(300)
	b.inNode(0, node)
	nodes.Set(node, listNode(40*100+13))
	b.frameIn(&nodes)
	glyph := b.instances[110*15+4] // a label glyph of row 110, touching the view's bottom
	for _, dy := range []float32{1, -1, 0.5} {
		glyph.placement.Bounds = glyph.placement.Bounds.Add(matrix.NewVec4(0, dy, 0, dy))
		glyph.MarkDataChanged()
		if b.frameIn(&nodes) {
			t.Fatalf("a nudge by %v built the runs again", dy)
		}
		b.expectShown(fmt.Sprintf("glyph nudged by %v", dy), nodes.captured)
	}
	// A box moved past its reach builds the runs again.
	box := b.instances[105*15+9] // a number box
	box.placement.Bounds = rect(0, 105*40+50, 120, 28)
	box.MarkDataChanged()
	if !b.frameIn(&nodes) {
		t.Fatalf("a move past reach kept the runs")
	}
	b.expect("box moved past reach", -1)
	b.expectShown("box moved past reach", nodes.captured)
	// So does an instance added in view.
	b.add(1, rect(5, 40*104, 8, 14)).placement.Node = node
	if !b.frameIn(&nodes) {
		t.Fatalf("an added instance kept the runs")
	}
	b.expect("added", -1)
	b.expectShown("added", nodes.captured)
}

func TestUIVisibleSpansOfRandomScenes(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	var nodes UINodeTable
	ids := []uint32{UIRootNode, nodes.Allocate(), nodes.Allocate()}
	for scene := range 30 {
		b := newBatchTest(t, 3)
		for range 600 {
			g := rng.Intn(3)
			x, y := float32(rng.Intn(400)), float32(rng.Intn(4000))
			inst := b.add(g, rect(x, y, float32(rng.Intn(60)+1), float32(rng.Intn(40)+1)))
			inst.placement.Node = ids[rng.Intn(len(ids))]
			switch rng.Intn(40) {
			case 0:
				inst.placement.Bounds = matrix.Vec4{}
			case 1:
				inst.placement.Bounds = matrix.NewVec4(x, y+10, x+5, y)
			}
		}
		for frame := range 6 {
			for _, id := range ids[1:] {
				y, h := float32(rng.Intn(4000)), float32(rng.Intn(500))
				nodes.Set(id, UINode{Offset: matrix.NewVec2(0, -y), Clip: matrix.NewVec4(50, 0, 350, h)})
			}
			for range 8 {
				inst := b.instances[rng.Intn(len(b.instances))]
				d := float32(rng.Intn(80)) - 40
				inst.placement.Bounds = inst.placement.Bounds.Add(matrix.NewVec4(0, d, 0, d))
				inst.MarkDataChanged()
			}
			b.frameIn(&nodes)
			name := fmt.Sprintf("random scene %d frame %d", scene, frame)
			b.expect(name, -1)
			b.expectShown(name, nodes.captured)
		}
	}
}

func TestUIVisibleSpansAllocateNothing(t *testing.T) {
	var nodes UINodeTable
	node := nodes.Allocate()
	b := newBatchTest(t, 3)
	b.settingsRows(400)
	b.inNode(0, node)
	nodes.Set(node, listNode(40*100))
	b.frameIn(&nodes)
	b.frameIn(&nodes)
	if allocs := testing.AllocsPerRun(50, func() { b.frameIn(&nodes) }); allocs != 0 {
		t.Fatalf("an unchanged frame made %v allocations, want 0", allocs)
	}
	down := false
	scroll := func() {
		down = !down
		y := float32(40 * 100)
		if down {
			y += 40
		}
		nodes.Set(node, listNode(y))
		b.frameIn(&nodes)
	}
	scroll()
	if allocs := testing.AllocsPerRun(50, scroll); allocs != 0 {
		t.Fatalf("a scroll made %v allocations, want 0", allocs)
	}
	glyph := b.instances[100*15+4]
	nudge := func() {
		for _, dx := range []float32{0.5, -0.5} {
			glyph.placement.Bounds = glyph.placement.Bounds.Add(matrix.NewVec4(dx, 0, dx, 0))
			glyph.MarkDataChanged()
			b.frameIn(&nodes)
		}
	}
	nudge()
	if allocs := testing.AllocsPerRun(50, nudge); allocs != 0 {
		t.Fatalf("a move within reach made %v allocations, want 0", allocs)
	}
	active := []bool{true}
	extent := vk.Extent2D{Width: 64, Height: 32}
	rebuild := func() {
		b.pass.rebuild(b.draws, active, nil, RenderLayerUI, extent)
		b.pass.show(nodes.captured)
	}
	if allocs := testing.AllocsPerRun(20, rebuild); allocs != 0 {
		t.Fatalf("a rebuild made %v allocations, want 0", allocs)
	}
}

// BenchmarkUIVisibleScroll finds what 5,000 settings rows in a scroll
// node, as the ui-frame-cost integration test's largest screen holds, show
// at the scroll positions a scroll frame moves between.
func BenchmarkUIVisibleScroll(b *testing.B) {
	var nodes UINodeTable
	node := nodes.Allocate()
	bt := newBatchTest(nil, 3)
	bt.settingsRows(5000)
	bt.inNode(0, node)
	bt.capture()
	bt.update()
	positions := [2][]UINode{}
	for i, y := range []float32{40 * 2500, 40*2500 + 40} {
		nodes.Set(node, listNode(y))
		nodes.capture()
		positions[i] = append([]UINode(nil), nodes.captured...)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		bt.pass.show(positions[i&1])
	}
	b.ReportMetric(float64(len(bt.pass.segments)), "segments")
	b.ReportMetric(float64(len(bt.pass.blocks)), "blocks")
	b.ReportMetric(float64(len(bt.pass.pages)), "pages")
}
