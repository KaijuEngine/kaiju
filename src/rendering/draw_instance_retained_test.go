/******************************************************************************/
/* draw_instance_retained_test.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"bytes"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
)

// testOrderedInstance is an ordered UI instance like the UI paint's: its
// data is the model followed by a color.
type testOrderedInstance struct {
	ShaderDataBase
	color     matrix.Color
	placement UIPaintPlacement
}

func (p *testOrderedInstance) Size() int {
	return int(ShaderBaseDataSize + unsafe.Sizeof(p.color))
}

func (p *testOrderedInstance) UIPaintPlacement() UIPaintPlacement { return p.placement }

// set writes the instance's color and order, as the UI paint does, and
// reports the change.
func (p *testOrderedInstance) set(color matrix.Color, order uint64) {
	p.color = color
	p.placement.Order = order
	p.MarkDataChanged()
}

// testSlotBytes is the size of each test frame slot. testGPUStride is the
// stride of its instances, wider than a test instance as Vulkan's alignment
// can make it, while the captured instances are packed.
const (
	testSlotBytes = 2048
	testGPUStride = 128
)

// retainedTestGroup is a UI group of ordered instances captured for the
// default view, with frame slots mapped to plain memory.
type retainedTestGroup struct {
	group     *DrawInstanceGroup
	instances []*testOrderedInstance
	slots     [3][testSlotBytes]byte
}

func newRetainedTestGroup(t *testing.T, count int) *retainedTestGroup {
	t.Helper()
	mesh := NewMesh("quad", testVerts(), []uint32{0, 1})
	mesh.MeshId = testReadyMeshID()
	r := &retainedTestGroup{}
	for i := range count {
		inst := &testOrderedInstance{ShaderDataBase: NewShaderDataBase()}
		inst.color = matrix.Color{float32(i + 1), 0, 0, 1}
		inst.placement.Order = uint64(i + 1)
		r.instances = append(r.instances, inst)
	}
	group := NewDrawInstanceGroup(mesh, r.instances[0].Size(), nil)
	group.MaterialInstance = &Material{}
	group.Layer = RenderLayerUI
	for _, inst := range r.instances {
		group.AddInstance(inst)
	}
	r.group = &group
	r.mapSlots(r.state())
	return r
}

// mapSlots maps state's frame slots to the test slots, as a buffer of
// testGPUStride instances would be.
func (r *retainedTestGroup) mapSlots(state *DrawInstanceViewState) {
	state.generatedSets = true
	state.instanceBuffer.size = testGPUStride
	state.instanceCapacity.Commit(testSlotBytes / testGPUStride)
	for i := range r.slots {
		state.rawData.byteMapping[i] = unsafe.Pointer(&r.slots[i][0])
	}
}

func (r *retainedTestGroup) state() *DrawInstanceViewState {
	return r.group.viewStateForView(nil)
}

// capture runs one frame's capture round, as Drawings.CaptureFrameData does.
func (r *retainedTestGroup) capture() {
	r.group.beginCaptureRound()
	r.group.CaptureDataForView(LightsForRender{}, RenderViewFrame{})
	r.group.endCaptureRound()
}

// upload copies the capture into a frame slot, as the render thread does.
func (r *retainedTestGroup) upload(frame int) {
	r.group.applyCapturedDataForView(&GPUDevice{}, frame, r.state())
}

// poison fills every frame slot with a marker no capture writes.
func (r *retainedTestGroup) poison() {
	for i := range r.slots {
		for j := range r.slots[i] {
			r.slots[i][j] = 0xAA
		}
	}
}

// captured returns instance i's bytes in the captured data.
func (r *retainedTestGroup) captured(i int) []byte {
	size := r.group.instanceSize
	start := int(r.state().retained.slots[r.instances[i].Base()]) * size
	return r.state().frameData.raw[start : start+size]
}

// slotInstance returns what frame slot holds for captured index i: the
// instance's bytes followed by the stride's padding.
func (r *retainedTestGroup) slotInstance(slot, i int) []byte {
	return r.slots[slot][i*testGPUStride : (i+1)*testGPUStride]
}

// wantSlotInstance returns what slotInstance should hold for captured index
// i: its captured bytes and the poison marker in the padding, or only the
// marker if it was not written.
func (r *retainedTestGroup) wantSlotInstance(i int, written bool) []byte {
	want := bytes.Repeat([]byte{0xAA}, testGPUStride)
	if written {
		size := r.group.instanceSize
		copy(want, r.state().frameData.raw[i*size:(i+1)*size])
	}
	return want
}

// expectSlot checks that frame slot holds the capture of the instances in
// written and the poison marker everywhere else.
func (r *retainedTestGroup) expectSlot(t *testing.T, slot int, written ...int) {
	t.Helper()
	for i := range r.state().frameData.visibleCount {
		wasWritten := false
		for _, w := range written {
			wasWritten = wasWritten || int(r.state().retained.slots[r.instances[w].Base()]) == i
		}
		got, want := r.slotInstance(slot, i), r.wantSlotInstance(i, wasWritten)
		if !bytes.Equal(got, want) {
			t.Fatalf("slot %d instance index %d = %v, want %v", slot, i, got, want)
		}
	}
}

func instanceBytes(inst *testOrderedInstance) []byte {
	record := struct {
		model gpuMat4
		color matrix.Color
	}{packMat4(inst.Model()), inst.color}
	return unsafe.Slice((*byte)(unsafe.Pointer(&record)), inst.Size())
}

func TestRetainedCaptureCopiesNothingWhenUnchanged(t *testing.T) {
	r := newRetainedTestGroup(t, 3)
	r.capture()
	if !r.state().retained.valid {
		t.Fatalf("a group of ordered UI instances should be retained")
	}
	r.upload(0)
	r.poison()
	before := append([]byte(nil), r.state().frameData.raw...)
	gen := r.state().frameData.uiOrderGen
	// Unreported writes must not be read: the capture copies only changes.
	r.instances[1].color = matrix.Color{9, 9, 9, 9}
	r.capture()
	r.upload(0)
	if !bytes.Equal(r.state().frameData.raw, before) {
		t.Fatalf("an unchanged frame copied instance data")
	}
	r.expectSlot(t, 0)
	if r.state().frameData.uiOrderGen != gen {
		t.Fatalf("an unchanged frame changed the UI order generation")
	}
	r.instances[1].MarkDataChanged()
	r.capture()
	if !bytes.Equal(r.captured(1), instanceBytes(r.instances[1])) {
		t.Fatalf("a marked instance was not copied")
	}
}

func TestRetainedCaptureWritesChangeToEveryFrameSlot(t *testing.T) {
	r := newRetainedTestGroup(t, 4)
	r.capture()
	for frame := range r.slots {
		r.upload(frame)
	}
	r.poison()
	r.instances[2].set(matrix.Color{0, 1, 0, 1}, 3)
	for frame := range r.slots {
		r.capture()
		r.upload(frame)
		r.expectSlot(t, frame, 2)
	}
	if !bytes.Equal(r.captured(2), instanceBytes(r.instances[2])) {
		t.Fatalf("captured data does not hold the change")
	}
	// Each slot received the change once; later frames copy nothing.
	r.poison()
	for frame := range r.slots {
		r.capture()
		r.upload(frame)
		r.expectSlot(t, frame)
	}
}

func TestRetainedCaptureRecapturesOnMembershipChange(t *testing.T) {
	r := newRetainedTestGroup(t, 3)
	r.capture()
	r.upload(0)
	expectRecapture := func(name string, visible int) {
		t.Helper()
		r.poison()
		gen := r.state().frameData.uiOrderGen
		r.capture()
		r.upload(0)
		if r.state().visibleCount != visible {
			t.Fatalf("%s: visible count = %d, want %d", name, r.state().visibleCount, visible)
		}
		if r.state().frameData.uiOrderGen == gen {
			t.Fatalf("%s: the UI order generation did not change", name)
		}
		if !r.state().retained.valid {
			t.Fatalf("%s: the recaptured group should be retained", name)
		}
		for i := range visible {
			if !bytes.Equal(r.slotInstance(0, i), r.wantSlotInstance(i, true)) {
				t.Fatalf("%s: the frame slot was not rewritten whole", name)
			}
		}
	}
	added := &testOrderedInstance{ShaderDataBase: NewShaderDataBase()}
	added.placement.Order = 4
	r.group.AddInstance(added)
	r.instances = append(r.instances, added)
	expectRecapture("add", 4)
	r.instances[0].Deactivate()
	expectRecapture("deactivate", 3)
	r.instances[0].Activate()
	expectRecapture("activate", 4)
	r.instances[1].SetUIPaintReplaced(true)
	expectRecapture("replace", 3)
	r.instances[1].SetUIPaintReplaced(false)
	expectRecapture("restore", 4)
	r.instances[3].Destroy()
	expectRecapture("destroy", 3)
	if len(r.group.Instances) != 3 {
		t.Fatalf("destroyed instance was not removed, %d instances", len(r.group.Instances))
	}
	if r.instances[3].journal != nil {
		t.Fatalf("a removed instance should stop reporting to the group")
	}
	// A changed instance moving to another view leaves this one.
	r.instances[2].placement.View = newRenderView(RenderViewOptions{Name: "layer", UIIsolation: true}, 1)
	r.instances[2].MarkDataChanged()
	expectRecapture("move view", 2)
}

func TestRetainedCaptureRecapturesAfterMissedRound(t *testing.T) {
	r := newRetainedTestGroup(t, 2)
	r.capture()
	// A round without this view's capture, such as a disabled view.
	r.instances[0].set(matrix.Color{0, 0, 1, 1}, 1)
	r.group.beginCaptureRound()
	r.group.endCaptureRound()
	r.capture()
	if !bytes.Equal(r.captured(0), instanceBytes(r.instances[0])) {
		t.Fatalf("a change reported in a missed round was lost")
	}
}

func TestRetainedCaptureIgnoresMixedGroups(t *testing.T) {
	r := newRetainedTestGroup(t, 2)
	r.group.AddInstance(newTestDrawInstance())
	r.capture()
	if r.state().retained.valid {
		t.Fatalf("a group with an unordered instance should be captured whole")
	}
	gen := r.state().frameData.uiOrderGen
	r.capture()
	if r.state().frameData.uiOrderGen == gen {
		t.Fatalf("a whole capture should change the UI order generation")
	}
}

func TestRetainedCaptureKeepsGroupsWithReplacedInstances(t *testing.T) {
	r := newRetainedTestGroup(t, 2)
	// An element the UI paint took over keeps its transform-driven drawing.
	replaced := newTestDrawInstance()
	replaced.setTransform(&matrix.Transform{})
	replaced.SetUIPaintReplaced(true)
	r.group.AddInstance(replaced)
	r.capture()
	if !r.state().retained.valid || r.state().visibleCount != 2 {
		t.Fatalf("a replaced instance should draw nothing and not stop retention, valid %v visible %d",
			r.state().retained.valid, r.state().visibleCount)
	}
	gen := r.state().frameData.uiOrderGen
	r.capture()
	if r.state().frameData.uiOrderGen != gen {
		t.Fatalf("an unchanged frame should keep the capture")
	}
	replaced.SetUIPaintReplaced(false)
	r.capture()
	if r.state().retained.valid || r.state().visibleCount != 3 {
		t.Fatalf("a restored instance should be captured whole, valid %v visible %d",
			r.state().retained.valid, r.state().visibleCount)
	}
}

func TestInstanceAddedAfterMarkStillReportsChanges(t *testing.T) {
	r := newRetainedTestGroup(t, 1)
	// The UI paint marks a new instance before the drawing is added.
	late := &testOrderedInstance{ShaderDataBase: NewShaderDataBase()}
	late.set(matrix.Color{1, 1, 1, 1}, 2)
	r.group.AddInstance(late)
	r.instances = append(r.instances, late)
	r.capture()
	late.set(matrix.Color{0, 1, 1, 1}, 2)
	r.capture()
	if !bytes.Equal(r.captured(1), instanceBytes(late)) {
		t.Fatalf("a change to an instance marked before it was added was lost")
	}
}

func TestOrderedUIPassRebuildsOnlyWhenPlacementsChange(t *testing.T) {
	r := newRetainedTestGroup(t, 3)
	draws := []ShaderDraw{{instanceGroups: []DrawInstanceGroup{*r.group}}}
	r.group = &draws[0].instanceGroups[0]
	active := []bool{true}
	extent := vk.Extent2D{Width: 64, Height: 32}
	r.capture()
	pass := &orderedUIPass{}
	if pass.current(draws, active, nil, RenderLayerUI, extent) {
		t.Fatalf("a new pass should need building")
	}
	pass.rebuild(draws, active, nil, RenderLayerUI, extent)
	if len(pass.runs) != 1 || pass.runs[0].count != 3 {
		t.Fatalf("runs = %+v, want one run of 3", pass.runs)
	}
	r.capture()
	if !pass.current(draws, active, nil, RenderLayerUI, extent) {
		t.Fatalf("an unchanged frame should keep the pass")
	}
	r.instances[0].set(matrix.Color{0, 0, 0, 1}, 1)
	r.capture()
	if !pass.current(draws, active, nil, RenderLayerUI, extent) {
		t.Fatalf("a data change with the same placement should keep the pass")
	}
	// Paint the first instance last: the group moves it to the end, so one
	// draw still covers every instance.
	r.instances[0].set(matrix.Color{0, 0, 0, 1}, 4)
	r.capture()
	if pass.current(draws, active, nil, RenderLayerUI, extent) {
		t.Fatalf("a placement change should rebuild the pass")
	}
	pass.rebuild(draws, active, nil, RenderLayerUI, extent)
	if last := r.state().retained.slots[r.instances[0].Base()]; last != 2 {
		t.Fatalf("the reordered instance is at index %d, want 2", last)
	}
	if len(pass.runs) != 1 || pass.runs[0].count != 3 {
		t.Fatalf("runs = %+v, want one run of 3", pass.runs)
	}
	if pass.current(draws, active, nil, RenderLayerUI, vk.Extent2D{Width: 128, Height: 32}) {
		t.Fatalf("a new extent should rebuild the pass")
	}
}

func TestRetainedCaptureAllocatesNothing(t *testing.T) {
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
	frame()
	frame()
	if !state.retained.valid {
		t.Fatalf("the group should be retained")
	}
	if allocs := testing.AllocsPerRun(100, frame); allocs != 0 {
		t.Fatalf("an unchanged frame made %v allocations, want 0", allocs)
	}
	changed := r.instances[5]
	if allocs := testing.AllocsPerRun(100, func() {
		changed.MarkDataChanged()
		frame()
	}); allocs != 0 {
		t.Fatalf("a frame with one change made %v allocations, want 0", allocs)
	}
}

func TestUploadTrackerFallsBackToWholeCopy(t *testing.T) {
	var u uploadTracker
	const size = 2
	src := make([]byte, size*2*(maxPendingUploadRanges+2))
	for i := range src {
		src[i] = byte(i)
	}
	dst := make([]byte, len(src))
	u.apply(0, unsafe.Pointer(&dst[0]), src, size, size)
	for i := range src {
		src[i]++
	}
	// Scattered ranges past the limit make the slot copy everything.
	for i := 0; i <= maxPendingUploadRanges; i++ {
		u.add(i*2, i*2+1)
	}
	u.apply(0, unsafe.Pointer(&dst[0]), src, size, size)
	if !bytes.Equal(dst, src) {
		t.Fatalf("a slot past the range limit was not rewritten whole")
	}
}

func TestUploadTrackerRestridesOnlyPendingInstances(t *testing.T) {
	var u uploadTracker
	const size, stride, count = 3, 5, 6
	src := make([]byte, size*count)
	for i := range src {
		src[i] = byte(i + 1)
	}
	dst := bytes.Repeat([]byte{0xAA}, stride*count)
	slot := func(i int) []byte { return dst[i*stride : (i+1)*stride] }
	want := func(i int, written bool) []byte {
		w := bytes.Repeat([]byte{0xAA}, stride)
		if written {
			copy(w, src[i*size:(i+1)*size])
		}
		return w
	}
	if !u.needs(0) {
		t.Fatalf("a new slot should need the whole capture")
	}
	u.apply(0, unsafe.Pointer(&dst[0]), src, size, stride)
	for i := range count {
		if !bytes.Equal(slot(i), want(i, true)) {
			t.Fatalf("whole copy: instance %d = %v, want %v", i, slot(i), want(i, true))
		}
	}
	if u.needs(0) {
		t.Fatalf("a synced slot with nothing pending should need nothing")
	}
	// Adjacent and overlapping ranges merge; the padding is left alone.
	for i := range dst {
		dst[i] = 0xAA
	}
	u.add(1, 2)
	u.add(2, 3)
	u.add(1, 3)
	u.add(4, 5)
	if got := len(u.pending[0]); got != 2 {
		t.Fatalf("pending ranges = %d, want 2", got)
	}
	u.apply(0, unsafe.Pointer(&dst[0]), src, size, stride)
	for i := range count {
		written := i == 1 || i == 2 || i == 4
		if !bytes.Equal(slot(i), want(i, written)) {
			t.Fatalf("range copy: instance %d = %v, want %v", i, slot(i), want(i, written))
		}
	}
	// A dropped slot, such as one whose buffer could not hold the capture,
	// is rewritten whole.
	u.drop(0)
	for i := range dst {
		dst[i] = 0xAA
	}
	u.apply(0, unsafe.Pointer(&dst[0]), src, size, stride)
	for i := range count {
		if !bytes.Equal(slot(i), want(i, true)) {
			t.Fatalf("after drop: instance %d = %v, want %v", i, slot(i), want(i, true))
		}
	}
}
