package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestVFXDeviceUsesActualLayerLimits(t *testing.T) {
	compile := func(layers ...vfx.Layer) *vfx.Plan {
		t.Helper()
		p, err := vfx.Compile(vfx.NewEffect("Budget", layers...))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	// A 128 MiB SSBO limit can fit two layers of 1,048,576 sprites each,
	// but not a single 2,097,152-sprite output with its command header.
	limits := GPUPhysicalDeviceLimits{MaxStorageBufferRange: 128 << 20, MaxComputeWorkGroupCount: [3]uint32{65535, 65535, 65535}}
	l := vfx.Sparks("Layer")
	l.Capacity, l.Lifetime = 1<<20, matrix.Vec2{1, 1}
	l.WindResponse, l.Motion = 0, nil
	if !vfxFitsDevice(limits, compile(l, l.Clone("Other")), 1, 1, 0) {
		t.Fatal("device limit was applied to total rather than individual storage buffers")
	}
	l.Capacity = 2 << 20
	p := compile(l)
	if vfxFitsDevice(limits, p, 1, 1, 0) || !vfxFitsDevice(limits, p, 1, 1, l.Capacity-1) {
		t.Fatal("expected the command header to cost one sprite slot at the range boundary")
	}
	l.Capacity = vfx.MaxParticles
	if !vfxFitsDevice(limits, compile(l), 1, 1, 1<<20) {
		t.Fatal("capped analytical stream should only need the output plus a dummy state slot")
	}
	l.WindResponse = 1
	if vfxFitsDevice(limits, compile(l), 1, 1, 1<<20) {
		t.Fatal("drawing a subset cannot shrink the full stateful simulation cache")
	}
	// Check dispatch rounding, including a single invocation in the last group.
	limits.MaxComputeWorkGroupCount[0] = 1
	if !vfxFitsDevice(limits, p, 1, 1, vfxWorkgroupSize) || vfxFitsDevice(limits, p, 1, 1, vfxWorkgroupSize+1) {
		t.Fatal("per-dispatch workgroup limit ignored")
	}
	// For small draw caps, the tick directory can be the largest binding.
	h, _ := p.NewGPUPool(1, 1).Acquire()
	limits.MaxStorageBufferRange = uint32(vfxInputWords(h.GPUStream(0)) * 4)
	if !vfxFitsDevice(limits, p, 1, 1, 1) {
		t.Fatal("exact tick directory size rejected")
	}
	limits.MaxStorageBufferRange--
	if vfxFitsDevice(limits, p, 1, 1, 1) {
		t.Fatal("oversized tick directory accepted")
	}
}

func TestVFXCappedViewKeepsSimulationCapacity(t *testing.T) {
	l := vfx.Sparks("Stateful")
	l.Capacity, l.Rate, l.Lifetime = vfx.MaxParticles, vfx.MaxParticles, matrix.Vec2{1, 1}
	l.Emission = vfx.Emission{}
	p, err := vfx.Compile(vfx.NewEffect("Capped", l))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := p.NewGPUPool(1, 1).Acquire()
	b := &SpriteBatch{GPU: h.GPUStream(0), MaxDraw: 1 << 20}
	g := NewDrawInstanceGroup(nil, b.Size(), nil)
	g.MaterialInstance = &Material{}
	g.AddInstance(b)
	a, z := newRenderViewFrame(newRenderView(RenderViewOptions{}, 1)), newRenderViewFrame(newRenderView(RenderViewOptions{}, 2))
	g.CaptureDataForView(LightsForRender{}, a)
	s := g.viewStateForView(a.Key())
	if s.vfx != nil || s.visibleCount != 0 {
		t.Fatal("empty stream reserved a GPU view")
	}
	for range 90 {
		h.Step(vfx.Tick, matrix.Vec3Zero())
	}
	g.CaptureDataForView(LightsForRender{}, a)
	if s.visibleCount != b.MaxDraw || s.vfx.capacity != b.MaxDraw ||
		s.vfx.stateSlots != l.Capacity || int(s.vfx.words[0]) != b.MaxDraw || b.GPU.Live != l.Capacity {
		t.Fatal("draw cap altered state allocation or live serial count")
	}
	b.DrawPercent = 50
	g.CaptureDataForView(LightsForRender{}, z)
	other := g.viewStateForView(z.Key())
	if s.vfx == other.vfx || s.visibleCount != b.MaxDraw || other.visibleCount != b.MaxDraw/2 ||
		other.vfx.capacity != b.MaxDraw || other.vfx.stateSlots != l.Capacity {
		t.Fatal("density change affected the other view or resized a reservation")
	}
	if n := testing.AllocsPerRun(100, func() { g.CaptureDataForView(LightsForRender{}, z) }); n != 0 {
		t.Fatalf("capped capture allocated %g times", n)
	}
	h.Release()
	g.CaptureDataForView(LightsForRender{}, z)
	if other.visibleCount != 0 {
		t.Fatal("released stream left a nonempty dispatch")
	}
}

func TestVFXSharedOutputRetirement(t *testing.T) {
	recorder := &recordingBufferTrashReleaser{}
	var ld GPULogicalDevice
	ld.bufferTrash.releaser = recorder
	view := vfxView{
		output: &geometryBlock{buffer: testBufferHandle(0), memory: testMemoryHandle(1)},
		state:  &geometryBlock{buffer: testBufferHandle(2), memory: testMemoryHandle(3)},
	}
	const slots = 3
	for i := range slots {
		view.frames[i].input = &geometryBlock{buffer: testBufferHandle(4 + 2*i), memory: testMemoryHandle(5 + 2*i), mapped: []byte{0}}
	}
	view.destroy(&ld)
	for range maxFramesInFlight - 1 {
		ld.bufferTrash.Cycle()
	}
	if len(recorder.events) != 0 {
		t.Fatal("freed GPU resources before the fence")
	}
	ld.bufferTrash.Cycle()
	unmapped, freed := 0, 0
	for _, event := range recorder.events {
		switch event {
		case "unmap-memory":
			unmapped++
		case "free-memory":
			freed++
		}
	}
	if unmapped != slots || freed != slots+2 {
		t.Fatalf("expected %d fenced inputs and one shared output and state, unmapped %d freed %d", slots, unmapped, freed)
	}
}
