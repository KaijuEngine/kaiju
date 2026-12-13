/******************************************************************************/
/* ui_batch_test.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
)

// batchTest is ordered UI instances spread over groups, like the UI paint's
// panels and glyphs of several fonts, captured for one view and drawn by an
// ordered UI pass.
type batchTest struct {
	t         *testing.T
	draws     []ShaderDraw
	instances []*testOrderedInstance
	groupOf   map[*testOrderedInstance]int
	view      RenderViewFrame
	pass      orderedUIPass
	order     uint64
}

func newBatchTest(t *testing.T, groups int) *batchTest {
	b := &batchTest{t: t, draws: []ShaderDraw{{}}, groupOf: map[*testOrderedInstance]int{}}
	for range groups {
		mesh := NewMesh("quad", testVerts(), []uint32{0, 1})
		mesh.MeshId = testReadyMeshID()
		group := NewDrawInstanceGroup(mesh, (&testOrderedInstance{}).Size(), nil)
		group.MaterialInstance = &Material{}
		group.Layer = RenderLayerUI
		b.draws[0].instanceGroups = append(b.draws[0].instanceGroups, group)
	}
	return b
}

func (b *batchTest) group(g int) *DrawInstanceGroup { return &b.draws[0].instanceGroups[g] }

// add adds an instance to group g that paints after every instance added
// before it, within bounds.
func (b *batchTest) add(g int, bounds matrix.Vec4) *testOrderedInstance {
	b.order++
	inst := &testOrderedInstance{ShaderDataBase: NewShaderDataBase()}
	inst.color = matrix.Color{float32(b.order), float32(g), 0, 1}
	inst.placement.Order = b.order
	inst.placement.Bounds = bounds
	b.group(g).AddInstance(inst)
	b.instances = append(b.instances, inst)
	b.groupOf[inst] = g
	return inst
}

// rect returns bounds x, y, w, h.
func rect(x, y, w, h float32) matrix.Vec4 { return matrix.Vec4{x, y, x + w, y + h} }

// capture runs one frame's capture round for every group.
func (b *batchTest) capture() {
	for g := range b.draws[0].instanceGroups {
		group := b.group(g)
		group.beginCaptureRound()
		group.CaptureDataForView(LightsForRender{}, b.view)
		group.endCaptureRound()
	}
}

// frame captures every group and brings the pass up to date, as
// renderOrderedUI does. It reports whether the runs were built again.
func (b *batchTest) frame() (rebuilt bool) {
	b.capture()
	return b.update()
}

func (b *batchTest) update() (rebuilt bool) {
	active := []bool{true}
	extent := vk.Extent2D{Width: 64, Height: 32}
	if !b.pass.current(b.draws, active, b.view.Key(), RenderLayerUI, extent) || !b.pass.refreshBounds() {
		b.pass.rebuild(b.draws, active, b.view.Key(), RenderLayerUI, extent)
		return true
	}
	return false
}

// drawn returns the instances in the order the pass draws them.
func (b *batchTest) drawn() []*testOrderedInstance {
	var drawn []*testOrderedInstance
	for _, run := range b.pass.runs {
		for k := run.first; k < run.first+run.count; k++ {
			drawn = append(drawn, run.state.visible[k].(*testOrderedInstance))
		}
	}
	return drawn
}

// expect checks that the pass draws every instance in view once, in runs
// of contiguous instances of one group that share their run key, and that
// any two instances it draws out of paint order are in one node and apart.
func (b *batchTest) expect(name string, runs int) {
	b.t.Helper()
	var want []*testOrderedInstance
	for _, inst := range b.instances {
		if !inst.IsDestroyed() && inst.IsInView() && uiPaintDrawsInView(inst.placement.View, b.view.Key(), b.isolated()) {
			want = append(want, inst)
		}
	}
	slices.SortStableFunc(want, func(x, y *testOrderedInstance) int { return comparePaintKey(&x.placement, &y.placement) })
	paintAt := map[*testOrderedInstance]int{}
	for i, inst := range want {
		paintAt[inst] = i
	}
	for i, run := range b.pass.runs {
		first := run.state.visible[run.first].(*testOrderedInstance)
		for k := run.first; k < run.first+run.count; k++ {
			inst := run.state.visible[k].(*testOrderedInstance)
			if b.groupOf[inst] != b.groupOf[first] || !sameUIRunKey(&inst.placement, &first.placement) {
				b.t.Fatalf("%s: run %d mixes groups or run keys", name, i)
			}
			if k > run.first && paintAt[inst] < paintAt[run.state.visible[k-1].(*testOrderedInstance)] {
				b.t.Fatalf("%s: run %d draws its group out of paint order", name, i)
			}
		}
	}
	drawn := b.drawn()
	if len(drawn) != len(want) {
		b.t.Fatalf("%s: the pass draws %d instances, want %d", name, len(drawn), len(want))
	}
	for i, x := range drawn {
		if _, ok := paintAt[x]; !ok {
			b.t.Fatalf("%s: the pass draws an instance that is not in view", name)
		}
		for _, y := range drawn[i+1:] {
			if paintAt[y] > paintAt[x] {
				continue
			}
			// y paints before x but is drawn after it.
			px, py := &x.placement, &y.placement
			if px.Node != py.Node || !batchableUIBounds(&px.Bounds) || !batchableUIBounds(&py.Bounds) ||
				uiSeparation(px.Bounds, py.Bounds) <= 0 {
				b.t.Fatalf("%s: instances painted %d and %d are drawn in the other order but may share pixels (%v, %v)",
					name, paintAt[y], paintAt[x], py.Bounds, px.Bounds)
			}
		}
	}
	if runs >= 0 && len(b.pass.runs) != runs {
		b.t.Fatalf("%s: the pass draws in %d runs, want %d", name, len(b.pass.runs), runs)
	}
}

func (b *batchTest) isolated() bool {
	return b.view.Key() != nil && b.view.Options.UIIsolation
}

// settingsRows adds rows like the editor's settings: a row panel, a label,
// a number box panel and its number, in a panel group and a text group,
// and a unit in a second text group. Rows are 40 high and do not overlap.
func (b *batchTest) settingsRows(rows int) {
	for r := range rows {
		y := float32(r) * 40
		b.add(0, rect(0, y, 400, 40))
		for i := range 8 {
			b.add(1, rect(10+float32(i)*7, y+13, 8, 14))
		}
		b.add(0, rect(200, y+6, 120, 28))
		for i := range 3 {
			b.add(1, rect(210+float32(i)*7, y+13, 8, 14))
		}
		for i := range 2 {
			b.add(2, rect(290+float32(i)*7, y+14, 7, 12))
		}
	}
}

func TestUIBatchMergesGroupsThatDoNotOverlap(t *testing.T) {
	b := newBatchTest(t, 3)
	b.settingsRows(50)
	b.frame()
	// Drawn as every panel, then every 13 px glyph, then every unit glyph.
	b.expect("settings rows", 3)
}

func TestUIBatchKeepsOverlapsInPaintOrder(t *testing.T) {
	b := newBatchTest(t, 3)
	// Text over a panel, then a panel over the text: the second panel
	// cannot be drawn before the text.
	b.add(0, rect(0, 0, 100, 20))
	b.add(1, rect(10, 5, 20, 10))
	b.add(0, rect(25, 0, 40, 20))
	b.frame()
	b.expect("panel over text", 3)

	// An outline or shadow grows a neighbour's bounds over the text.
	b = newBatchTest(t, 2)
	b.add(0, rect(0, 0, 50, 20))
	b.add(1, rect(10, 5, 30, 10))
	b.add(0, rect(38, -4, 30, 28)) // a box whose outline reaches the text
	b.frame()
	b.expect("outline over text", 3)

	// A rotated box is bounded by its corners, over the text beside it.
	b = newBatchTest(t, 2)
	b.add(0, rect(0, 0, 20, 20))
	b.add(1, rect(30, 5, 20, 10))
	b.add(0, rect(45, -10, 40, 40))
	b.frame()
	b.expect("rotated box over text", 3)

	// Touching counts as overlapping; any gap does not.
	b = newBatchTest(t, 2)
	b.add(0, rect(0, 0, 10, 10))
	b.add(1, rect(10, 0, 10, 10))
	b.add(0, rect(20, 0, 10, 10))
	b.frame()
	b.expect("touching", 3)
	b = newBatchTest(t, 2)
	b.add(0, rect(0, 0, 10, 10))
	b.add(1, rect(10, 0, 10, 10))
	b.add(0, rect(20.5, 0, 10, 10))
	b.frame()
	b.expect("apart", 2)
}

func TestUIBatchRespectsRunKeysAndBarriers(t *testing.T) {
	var table UINodeTable
	node := table.Allocate()
	clipped := [UIPaintAxes]matrix.Vec4{{1, 0, 0, 50}}
	cases := []struct {
		name  string
		setup func(a, between, c *testOrderedInstance)
		runs  int
	}{
		{"same key", func(a, between, c *testOrderedInstance) {}, 2},
		// What a scroll moves under the third instance is not known.
		{"another node between", func(a, between, c *testOrderedInstance) { between.placement.Node = node }, 3},
		{"another node", func(a, between, c *testOrderedInstance) { c.placement.Node = node }, 3},
		{"other axes", func(a, between, c *testOrderedInstance) { c.placement.Axes = clipped }, 3},
		{"other extra axes", func(a, between, c *testOrderedInstance) {
			c.placement.ExtraAxes = []matrix.Vec4{{0, 1, 0, 50}}
		}, 3},
		{"unknown bounds between", func(a, between, c *testOrderedInstance) { between.placement.Bounds = matrix.Vec4{} }, 3},
		{"unknown bounds", func(a, between, c *testOrderedInstance) { c.placement.Bounds = matrix.Vec4{} }, 3},
		{"empty bounds", func(a, between, c *testOrderedInstance) { c.placement.Bounds = matrix.Vec4{10, 0, 5, 10} }, 3},
		{"infinite bounds", func(a, between, c *testOrderedInstance) {
			c.placement.Bounds[2] = float32(matrix.Inf(1))
		}, 3},
	}
	for _, tc := range cases {
		b := newBatchTest(t, 2)
		a := b.add(0, rect(0, 0, 10, 10))
		between := b.add(1, rect(20, 0, 10, 10))
		c := b.add(0, rect(40, 0, 10, 10))
		tc.setup(a, between, c)
		b.frame()
		b.expect(tc.name, tc.runs)
	}
}

func TestUIBatchLooksBackAFewRuns(t *testing.T) {
	// Group 0 paints at the left, then groups 1 and 2 paint overlapping
	// text far to the right, one run each time, then group 0 again.
	build := func(between int) *batchTest {
		b := newBatchTest(t, 3)
		b.add(0, rect(0, 0, 10, 10))
		for i := range between {
			b.add(1+i%2, rect(100, 0, 10, 10))
		}
		b.add(0, rect(0, 20, 10, 10))
		b.frame()
		return b
	}
	b := build(uiBatchLookback)
	b.expect("within lookback", uiBatchLookback+1)
	b = build(uiBatchLookback + 1)
	b.expect("past lookback", uiBatchLookback+3)
}

func TestUIBatchKeepsViewsApart(t *testing.T) {
	view := newRenderView(RenderViewOptions{Name: "layer", LayerMask: RenderLayerAll, UIIsolation: true}, 0)
	setup := func(b *batchTest) {
		for i := range 6 {
			inst := b.add(i%2, rect(float32(i)*20, 0, 10, 10))
			if i >= 3 {
				inst.placement.View = view
			}
		}
	}
	// The default view draws the unowned instances, merged into a run per
	// group; the isolated view draws only the instances it owns.
	b := newBatchTest(t, 2)
	setup(b)
	b.frame()
	b.expect("default view", 2)
	b = newBatchTest(t, 2)
	setup(b)
	b.view = newRenderViewFrame(view)
	b.frame()
	b.expect("isolated view", 2)
	for _, run := range b.pass.runs {
		if run.view != view {
			t.Fatalf("the isolated view draws a run of view %p", run.view)
		}
	}
}

func TestUIBatchRandomScenesStayCorrect(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	var table UINodeTable
	nodes := []uint32{UIRootNode, table.Allocate()}
	for scene := range 40 {
		b := newBatchTest(t, 4)
		for range 120 {
			g := rng.Intn(4)
			x, y := float32(rng.Intn(400)), float32(rng.Intn(400))
			inst := b.add(g, rect(x, y, float32(rng.Intn(60)+1), float32(rng.Intn(30)+1)))
			switch rng.Intn(20) {
			case 0:
				inst.placement.Bounds = matrix.Vec4{}
			case 1:
				inst.placement.Node = nodes[1]
			case 2:
				inst.placement.Axes[0] = matrix.Vec4{1, 0, 0, 30}
			}
		}
		b.frame()
		b.expect(fmt.Sprintf("random scene %d", scene), -1)
		// Move some instances, a little or a lot, and draw again.
		for range 10 {
			inst := b.instances[rng.Intn(len(b.instances))]
			if inst.placement.Bounds == (matrix.Vec4{}) {
				continue
			}
			d := float32(rng.Intn(40)) - 20
			if rng.Intn(2) == 0 {
				d /= 16
			}
			inst.placement.Bounds = inst.placement.Bounds.Add(matrix.Vec4{d, d, d, d})
			inst.MarkDataChanged()
		}
		b.frame()
		b.expect(fmt.Sprintf("random scene %d after moves", scene), -1)
	}
}

func TestUIBatchMovesWithinReachKeepTheRuns(t *testing.T) {
	b := newBatchTest(t, 3)
	b.settingsRows(20)
	b.frame()
	b.expect("settings rows", 3)
	// A glyph nudged by a pixel stays clear of every run it was moved past.
	glyph := b.instances[5*14+3]
	glyph.placement.Bounds = glyph.placement.Bounds.Add(matrix.Vec4{1, 1, 1, 1})
	glyph.MarkDataChanged()
	if b.frame() {
		t.Fatalf("a move within reach rebuilt the runs")
	}
	b.expect("nudged glyph", 3)
	// A scroll moves a node, not content-space bounds: nothing to do.
	if b.frame() {
		t.Fatalf("an unchanged frame rebuilt the runs")
	}
}

func TestUIBatchMovesPastReachRebuild(t *testing.T) {
	b := newBatchTest(t, 3)
	b.settingsRows(20)
	b.frame()
	// A number box moved down over the next row's label glyphs, which are
	// drawn after it, must be drawn after them now.
	box := b.instances[5*14+9]
	box.placement.Bounds = rect(0, 5*40+50, 120, 28)
	box.MarkDataChanged()
	if !b.frame() {
		t.Fatalf("a move past reach kept the runs")
	}
	b.expect("box over the next label", -1)
	if len(b.pass.runs) == 3 {
		t.Fatalf("the moved box still merged into the panel run")
	}
	// It keeps moving: marked moving, it is a barrier, and its moves no
	// longer rebuild the runs.
	for i := range 6 {
		box.placement.Bounds = rect(float32(i)*15, 5*40+50-float32(i)*20, 120, 28)
		box.MarkDataChanged()
		rebuilt := b.frame()
		if i > 0 && rebuilt {
			t.Fatalf("move %d of an instance marked moving rebuilt the runs", i)
		}
		b.expect("moving box", -1)
	}
	if runs := len(b.pass.runs); runs > 9 {
		t.Fatalf("a moving barrier split the rows into %d runs", runs)
	}
	// A capture of the group drops its marks.
	b.add(2, rect(1000, 0, 5, 5))
	b.frame()
	if b.pass.movingOf(0) != nil {
		t.Fatalf("a group captured again kept its moving marks")
	}
	b.expect("recaptured", -1)
}

func TestUIBatchLayoutShiftRebuildsWithoutMarks(t *testing.T) {
	b := newBatchTest(t, 3)
	b.settingsRows(30)
	b.frame()
	// Every row from the third on moves down over the row below it, as a
	// layout change might: too many to mark moving.
	for _, inst := range b.instances[2*14:] {
		inst.placement.Bounds = inst.placement.Bounds.Add(matrix.Vec4{0, 25, 0, 25})
		inst.MarkDataChanged()
	}
	if !b.frame() {
		t.Fatalf("a layout shift past reach kept the runs")
	}
	b.expect("shifted", -1)
	for s := range b.pass.sources {
		if b.pass.movingOf(s) != nil {
			t.Fatalf("a layout shift marked instances moving")
		}
	}
}

func TestUIBatchAllocatesNothing(t *testing.T) {
	b := newBatchTest(t, 3)
	b.settingsRows(40)
	b.frame()
	b.frame()
	if allocs := testing.AllocsPerRun(50, func() { b.frame() }); allocs != 0 {
		t.Fatalf("an unchanged frame made %v allocations, want 0", allocs)
	}
	glyph := b.instances[3]
	nudge := func() {
		glyph.placement.Bounds = glyph.placement.Bounds.Add(matrix.Vec4{0.5, 0, 0.5, 0})
		glyph.MarkDataChanged()
		b.frame()
		glyph.placement.Bounds = glyph.placement.Bounds.Add(matrix.Vec4{-0.5, 0, -0.5, 0})
		glyph.MarkDataChanged()
		b.frame()
	}
	nudge()
	if allocs := testing.AllocsPerRun(50, nudge); allocs != 0 {
		t.Fatalf("a move within reach made %v allocations, want 0", allocs)
	}
	active := []bool{true}
	extent := vk.Extent2D{Width: 64, Height: 32}
	if allocs := testing.AllocsPerRun(20, func() { b.pass.rebuild(b.draws, active, nil, RenderLayerUI, extent) }); allocs != 0 {
		t.Fatalf("a rebuild made %v allocations, want 0", allocs)
	}
}

// BenchmarkUIBatchRebuild builds the runs of 5,000 settings rows, as the
// ui-frame-cost integration test's largest screen holds.
func BenchmarkUIBatchRebuild(b *testing.B) {
	bt := newBatchTest(nil, 3)
	bt.settingsRows(5000)
	bt.capture()
	active := []bool{true}
	extent := vk.Extent2D{Width: 64, Height: 32}
	bt.pass.rebuild(bt.draws, active, nil, RenderLayerUI, extent)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		bt.pass.rebuild(bt.draws, active, nil, RenderLayerUI, extent)
	}
	b.ReportMetric(float64(len(bt.pass.runs)), "runs")
}
