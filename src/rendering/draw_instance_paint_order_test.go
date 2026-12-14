/******************************************************************************/
/* draw_instance_paint_order_test.go                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"bytes"
	"cmp"
	"math/rand"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
)

// paintOrderTest is ordered UI instances spread over two groups, like the
// UI paint's panels and glyphs, captured for the default view and drawn by
// an ordered UI pass. Each group's first frame slot is mapped to memory.
type paintOrderTest struct {
	t         *testing.T
	draws     []ShaderDraw
	instances []*testOrderedInstance
	groupOf   map[*testOrderedInstance]int
	pass      orderedUIPass
	slots     [2][1 << 14]byte
}

func newPaintOrderTest(t *testing.T) *paintOrderTest {
	p := &paintOrderTest{t: t, draws: []ShaderDraw{{}}, groupOf: map[*testOrderedInstance]int{}}
	for range 2 {
		mesh := NewMesh("quad", testVerts(), []uint32{0, 1})
		mesh.MeshId = testReadyMeshID()
		group := NewDrawInstanceGroup(mesh, (&testOrderedInstance{}).Size(), nil)
		group.MaterialInstance = &Material{}
		group.Layer = RenderLayerUI
		p.draws[0].instanceGroups = append(p.draws[0].instanceGroups, group)
	}
	return p
}

func (p *paintOrderTest) group(g int) *DrawInstanceGroup { return &p.draws[0].instanceGroups[g] }

// add adds an instance painted at order to group g.
func (p *paintOrderTest) add(g int, order uint64) *testOrderedInstance {
	inst := &testOrderedInstance{ShaderDataBase: NewShaderDataBase()}
	inst.color = matrix.Color{float32(order), float32(g), 0, 1}
	inst.placement.Order = order
	p.group(g).AddInstance(inst)
	p.instances = append(p.instances, inst)
	p.groupOf[inst] = g
	return inst
}

// frame captures every group, uploads their first frame slots and builds
// the pass, as a frame does. It reports whether every group kept its
// captured data rather than capturing it whole.
func (p *paintOrderTest) frame() (retained bool) {
	retained = true
	for g := range p.draws[0].instanceGroups {
		group := p.group(g)
		state := group.viewStateForView(nil)
		state.generatedSets = true
		state.instanceBuffer.size = testGPUStride
		state.instanceCapacity.Commit(len(p.slots[g]) / testGPUStride)
		state.rawData.byteMapping[0] = unsafe.Pointer(&p.slots[g][0])
		// The pass reads and clears the moved bounds each frame. A whole
		// capture marks them all moved again.
		state.frameData.uiMoved, state.frameData.uiMovedAll = state.frameData.uiMoved[:0], false
		group.beginCaptureRound()
		group.CaptureDataForView(LightsForRender{}, RenderViewFrame{})
		group.endCaptureRound()
		retained = retained && !state.frameData.uiMovedAll
		group.applyCapturedDataForView(&GPUDevice{}, 0, state)
	}
	extent := vk.Extent2D{Width: 64, Height: 32}
	if !p.pass.current(p.draws, []bool{true}, nil, RenderLayerUI, extent) {
		p.pass.rebuild(p.draws, []bool{true}, nil, RenderLayerUI, extent)
	}
	return retained
}

// expect checks that every group's captured data and frame slot hold its
// visible instances in paint order, that the pass draws every visible
// instance in paint order, and that it needs a new draw only where the
// group or clip planes change.
func (p *paintOrderTest) expect(name string) {
	p.t.Helper()
	var want []*testOrderedInstance
	for _, inst := range p.instances {
		if !inst.IsDestroyed() && inst.IsInView() {
			want = append(want, inst)
		}
	}
	slices.SortStableFunc(want, func(a, b *testOrderedInstance) int {
		return comparePaintKey(&a.placement, &b.placement)
	})
	runs := 0
	for i, inst := range want {
		if i == 0 || p.groupOf[inst] != p.groupOf[want[i-1]] || inst.placement.Axes != want[i-1].placement.Axes {
			runs++
		}
	}
	for g := range p.draws[0].instanceGroups {
		state := p.group(g).viewStateForView(nil)
		size := p.group(g).instanceSize
		for k, instance := range state.visible {
			inst := instance.(*testOrderedInstance)
			if k > 0 && comparePaintKey(&state.visible[k-1].(*testOrderedInstance).placement, &inst.placement) > 0 {
				p.t.Fatalf("%s: group %d index %d is out of paint order", name, g, k)
			}
			captured := state.frameData.raw[k*size : (k+1)*size]
			uploaded := p.slots[g][k*testGPUStride : k*testGPUStride+size]
			if !bytes.Equal(captured, instanceBytes(inst)) || !bytes.Equal(uploaded, captured) {
				p.t.Fatalf("%s: group %d index %d does not hold its instance's data", name, g, k)
			}
			if !state.frameData.uiOrder[k].equal(&inst.placement) {
				p.t.Fatalf("%s: group %d index %d does not hold its instance's placement", name, g, k)
			}
			if slot, ok := state.retained.slots[inst.Base()]; !ok || slot != int32(k) {
				p.t.Fatalf("%s: group %d index %d is recorded at %d", name, g, k, slot)
			}
		}
	}
	var drawn []*testOrderedInstance
	for _, run := range p.pass.runs {
		for k := run.first; k < run.first+run.count; k++ {
			drawn = append(drawn, run.state.visible[k].(*testOrderedInstance))
		}
	}
	if !slices.Equal(drawn, want) {
		p.t.Fatalf("%s: the pass draws %d instances out of paint order", name, len(drawn))
	}
	if len(p.pass.runs) != runs {
		p.t.Fatalf("%s: the pass draws in %d runs, want %d", name, len(p.pass.runs), runs)
	}
}

// expectInstancesInPaintOrder checks that every group's Instances are in
// paint order, as a whole capture leaves the visible ones.
func (p *paintOrderTest) expectInstancesInPaintOrder(name string) {
	p.t.Helper()
	for g := range p.draws[0].instanceGroups {
		instances := p.group(g).Instances
		if !slices.IsSortedFunc(instances, func(a, b DrawInstance) int {
			return comparePaintKey(&a.(*testOrderedInstance).placement, &b.(*testOrderedInstance).placement)
		}) {
			p.t.Fatalf("%s: group %d's instances are not in paint order", name, g)
		}
	}
}

func TestPaintOrderKeepsDrawsToGroupChanges(t *testing.T) {
	p := newPaintOrderTest(t)
	// Rows of a panel and two glyphs, added out of paint order, as instances
	// are after earlier ones were removed or replaced.
	rows := rand.New(rand.NewSource(1)).Perm(40)
	for _, row := range rows {
		order := uint64(row+1) * 100
		p.add(0, order)
		p.add(1, order+10)
		p.add(1, order+20)
	}
	p.frame()
	p.expect("added out of order")
	if len(p.pass.runs) != 80 {
		t.Fatalf("40 rows of a panel and glyphs drew in %d runs, want 80", len(p.pass.runs))
	}
	p.expectInstancesInPaintOrder("added out of order")

	// A row added in the middle.
	p.add(1, 2050)
	p.add(0, 2040)
	p.frame()
	p.expect("added in the middle")

	// Rows removed: the remaining instances keep their order.
	for _, inst := range p.instances[:9] {
		inst.Destroy()
	}
	p.frame()
	p.expect("removed")
	p.expectInstancesInPaintOrder("removed")

	// Hidden and shown again.
	p.instances[20].Deactivate()
	p.instances[31].Deactivate()
	p.frame()
	p.expect("hidden")
	p.instances[20].Activate()
	p.instances[31].Activate()
	p.frame()
	p.expect("shown")

	// Reordered without a membership change: moved in place.
	p.instances[30].set(p.instances[30].color, 5)    // a panel to the front
	p.instances[40].set(p.instances[40].color, 3955) // a glyph before the last row
	p.instances[41].set(p.instances[41].color, 1)    // a glyph to the front
	if !p.frame() {
		t.Fatalf("a reorder should keep the captured data")
	}
	p.expect("reordered")

	// A block moved back behind everything, as a raised z-index does.
	for i, inst := range p.instances[50:56] {
		inst.placement.RootZ = 1
		inst.set(inst.color, uint64(i))
	}
	if !p.frame() {
		t.Fatalf("a raised block should keep the captured data")
	}
	p.expect("raised")

	// Clip planes split the draw around an instance without moving it.
	clipped := p.instances[60]
	at := p.group(p.groupOf[clipped]).viewStateForView(nil).retained.slots[clipped.Base()]
	clipped.placement.Axes[0] = matrix.Vec4{1, 0, 0, 8}
	clipped.MarkDataChanged()
	if !p.frame() {
		t.Fatalf("a clip change should keep the captured data")
	}
	p.expect("clipped")
	if now := p.group(p.groupOf[clipped]).viewStateForView(nil).retained.slots[clipped.Base()]; now != at {
		t.Fatalf("a clip change moved the instance from %d to %d", at, now)
	}
}

func TestPaintOrderMovesNothingForDataOrClipChanges(t *testing.T) {
	r := newRetainedTestGroup(t, 6)
	r.capture()
	for frame := range r.slots {
		r.upload(frame)
	}
	slots := func() []int32 {
		s := make([]int32, len(r.instances))
		for i, inst := range r.instances {
			s[i] = r.state().retained.slots[inst.Base()]
		}
		return s
	}
	before := slots()
	expectUnmoved := func(name string, written ...int) {
		t.Helper()
		r.poison()
		r.capture()
		r.upload(0)
		if !slices.Equal(slots(), before) {
			t.Fatalf("%s: instances moved from %v to %v", name, before, slots())
		}
		r.expectSlot(t, 0, written...)
	}
	r.instances[1].set(matrix.Color{0, 1, 0, 1}, 2)
	expectUnmoved("data", 1)
	r.instances[3].placement.Axes[0] = matrix.Vec4{0, 1, 0, 4}
	r.instances[3].placement.ExtraAxes = []matrix.Vec4{{1, 0, 0, 4}}
	r.instances[3].MarkDataChanged()
	// Clip planes and keys are placement, not instance data: the frame slots
	// already hold every byte, so nothing is uploaded.
	expectUnmoved("clip planes")
	// New keys in the same order, as a full walk gives after an element
	// earlier in paint order was added.
	for _, i := range []int{3, 4, 5} {
		r.instances[i].set(r.instances[i].color, uint64(i+11))
	}
	expectUnmoved("keys in order")
}

// expectSlotRange checks that frame slot holds the captured instances at
// indexes [lo, hi) and the poison marker everywhere else.
func (r *retainedTestGroup) expectSlotRange(t *testing.T, slot, lo, hi int) {
	t.Helper()
	for i := range r.state().frameData.visibleCount {
		got, want := r.slotInstance(slot, i), r.wantSlotInstance(i, lo <= i && i < hi)
		if !bytes.Equal(got, want) {
			t.Fatalf("slot %d instance index %d = %v, want %v", slot, i, got, want)
		}
	}
}

func TestPaintOrderRepackUploadsMovedRange(t *testing.T) {
	r := newRetainedTestGroup(t, 6)
	for i, inst := range r.instances {
		inst.placement.Order = uint64(i+1) * 10
	}
	r.capture()
	for frame := range r.slots {
		r.upload(frame)
	}
	gen := r.state().frameData.uiOrderGen
	// Instance 1 moves behind instance 3: indexes 1 to 3 change.
	r.poison()
	r.instances[1].set(r.instances[1].color, 45)
	for frame := range r.slots {
		r.capture()
		r.upload(frame)
		r.expectSlotRange(t, frame, 1, 4)
	}
	if got := r.state().retained.slots[r.instances[1].Base()]; got != 3 {
		t.Fatalf("the moved instance is at index %d, want 3", got)
	}
	if r.state().frameData.uiOrderGen == gen {
		t.Fatalf("a re-pack should change the UI order generation")
	}
	// Instance 5 moves in front of instance 2, now at index 1: indexes 1 to
	// 5 change.
	r.poison()
	r.instances[5].set(r.instances[5].color, 15)
	r.capture()
	r.upload(0)
	r.expectSlotRange(t, 0, 1, 6)
	want := []int{0, 5, 2, 3, 1, 4}
	for i, inst := range want {
		if got := r.state().retained.slots[r.instances[inst].Base()]; got != int32(i) {
			t.Fatalf("instance %d is at index %d, want %d", inst, got, i)
		}
		if !bytes.Equal(r.captured(inst), instanceBytes(r.instances[inst])) {
			t.Fatalf("instance %d's data did not move with it", inst)
		}
	}
	// Later frames copy nothing.
	r.poison()
	r.capture()
	r.upload(0)
	r.expectSlotRange(t, 0, 0, 0)
}

func TestPaintOrderAllocatesNothing(t *testing.T) {
	r := newRetainedTestGroup(t, 8)
	view := newRenderView(RenderViewOptions{Name: DefaultRenderViewName, LayerMask: RenderLayerAll}, 0)
	drawings := Drawings{renderPassGroups: []RenderPassGroup{{
		renderPass: &RenderPass{},
		draws:      []ShaderDraw{{material: r.group.MaterialInstance, instanceGroups: []DrawInstanceGroup{*r.group}}},
	}}}
	r.group = &drawings.renderPassGroups[0].draws[0].instanceGroups[0]
	views := []RenderViewFrame{newRenderViewFrame(view)}
	drawings.renderPassGroups[0].rebuildLayers()
	drawings.compilePasses()
	state := r.group.viewStateForView(view)
	r.mapSlots(state)
	frame := func() {
		drawings.CaptureFrameData(LightsForRender{}, views)
		r.group.applyCapturedDataForView(&GPUDevice{}, 0, state)
	}
	moved := r.instances[2]
	reorder := func() {
		// Back and forth across the instances after it.
		if moved.placement.Order == 3 {
			moved.set(moved.color, 100)
		} else {
			moved.set(moved.color, 3)
		}
		frame()
	}
	frame()
	reorder()
	reorder()
	if !state.retained.valid {
		t.Fatalf("the group should be retained")
	}
	if allocs := testing.AllocsPerRun(100, frame); allocs != 0 {
		t.Fatalf("an unchanged frame made %v allocations, want 0", allocs)
	}
	if allocs := testing.AllocsPerRun(100, reorder); allocs != 0 {
		t.Fatalf("a frame that moves an instance made %v allocations, want 0", allocs)
	}
}

func TestSortMostlySorted(t *testing.T) {
	random := rand.New(rand.NewSource(2))
	cases := map[string]func([]int32){
		"sorted":        func([]int32) {},
		"swapped in":    func(v []int32) { v[10] = 1000 },
		"appended":      func(v []int32) { v[len(v)-1] = 25 },
		"block forward": func(v []int32) { copy(v[5:9], []int32{900, 901, 902, 903}) },
		"block back":    func(v []int32) { copy(v[60:64], []int32{-4, -3, -2, -1}) },
		"reversed":      func(v []int32) { slices.Reverse(v) },
		"shuffled":      func(v []int32) { random.Shuffle(len(v), func(i, j int) { v[i], v[j] = v[j], v[i] }) },
		"equal keys":    func(v []int32) { clear(v[20:40]) },
	}
	for name, mutate := range cases {
		keys := make([]int32, 100)
		for i := range keys {
			keys[i] = int32(i)
		}
		mutate(keys)
		perm := make([]int32, len(keys))
		for i := range perm {
			perm[i] = int32(i)
		}
		compare := func(a, b int32) int {
			if c := cmp.Compare(keys[a], keys[b]); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		}
		want := slices.Clone(perm)
		slices.SortFunc(want, compare)
		sortMostlySorted(perm, nil, compare)
		if !slices.Equal(perm, want) {
			t.Fatalf("%s: sorted to %v, want %v", name, perm, want)
		}
	}
}
