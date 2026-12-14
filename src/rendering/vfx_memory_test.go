package rendering

import (
	"slices"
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
		vfxStorage: &vfxStorage{
			refs: 1, output: staticSlice{block: &geometryBlock{buffer: testBufferHandle(0), memory: testMemoryHandle(1)}},
			state: staticSlice{block: &geometryBlock{buffer: testBufferHandle(2), memory: testMemoryHandle(3)}},
		},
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

func TestVFXArenaIsolation(t *testing.T) {
	g := &GPUDevice{}
	g.PhysicalDevice.Properties.Limits.MinStorageBufferOffsetAlignment = 256
	a := &g.LogicalDevice.vfxArena
	block := &geometryBlock{capacity: vfxSlabBytes, free: []geometrySpan{{0, vfxSlabBytes}}}
	a.bytes = vfxSlabBytes
	a.blocks.local = []*geometryBlock{block}
	state := a.reserve(g, 6*vfxStateStride)
	draw := a.reserve(g, vfxOutputBytes(5))
	other := a.reserve(g, vfxStateStride)
	desc := vfxBufferInfo(draw, vfxOutputBytes(5))
	if state.block != draw.block || draw.block != other.block || desc.Offset != 512 || desc.Range != 352 || other.offset != 1024 {
		t.Fatalf("invalid VFX arena layout %+v %+v %+v", state, draw, other)
	}
	g.LogicalDevice.retireVFX(draw)
	for range maxFramesInFlight - 1 {
		a.advance(g)
	}
	if again := a.reserve(g, vfxOutputBytes(5)); again.offset <= other.offset {
		t.Fatal("reused in-flight storage")
	}
	a.advance(g)
	if a.reserve(g, vfxOutputBytes(5)) != draw || g.static.pages.stats.ArenaBytes != 0 {
		t.Fatal("failed to recycle the completed particle range independently of geometry")
	}
	if n := testing.AllocsPerRun(100, func() {
		g.LogicalDevice.retireVFX(draw)
		for range maxFramesInFlight {
			a.advance(g)
		}
		draw = a.reserve(g, vfxOutputBytes(5))
	}); n != 0 {
		t.Fatalf("arena recycling allocated %g times", n)
	}
}

func TestVFXSharedMotionTable(t *testing.T) {
	points := make([]matrix.Vec4, vfx.MaxMotionPoints+3)
	for i := range points {
		points[i] = matrix.Vec4{matrix.Float(i), -1, 2}
	}
	const prefix = vfxLayerWords + 240*vfxTickWords
	first := vfxView{vfxStorage: &vfxStorage{}, points: points, words: make([]uint32, vfxLayerWords+vfxTickWords, prefix)}
	first.words[0] = 1
	second := vfxView{vfxStorage: first.vfxStorage, points: points, words: make([]uint32, prefix)}
	second.words[0], second.words[prefix-1] = 2, 3
	want := make([]uint32, prefix+vfxPointWords(len(points)))
	packVFXPoints(want, points)
	device := make([]uint32, len(want))
	writes := 0
	upload := func(offset int, data []uint32) {
		if len(data) == 0 || len(data)*4 > 64<<10 {
			t.Fatal("invalid Vulkan update size")
		}
		copy(device[offset:], data)
		writes++
	}
	first.tableUpdates(upload)
	first.initialized = true
	copy(want, first.words)
	if writes != 3 || !slices.Equal(device, want) {
		t.Fatal("partial history or split point table was misplaced")
	}
	second.tableUpdates(upload)
	copy(want, second.words)
	if writes != 4 || !slices.Equal(device, want) {
		t.Fatal("second camera rewrote or damaged the immutable point table")
	}
	if n := testing.AllocsPerRun(100, func() { second.tableUpdates(upload) }); n != 0 {
		t.Fatalf("table update allocated %g times", n)
	}
}

func TestVFXSharedCameras(t *testing.T) {
	l := vfx.Sparks("Cameras")
	l.Lifetime = matrix.Vec2{1, 1}
	l.Emission = vfx.Emission{Bursts: []vfx.Burst{{Count: 30}}}
	l.Motion = []vfx.Motion{{Type: "flock", Strength: .2, Radius: 2}}
	p, err := vfx.Compile(vfx.NewEffect("Camera test", l))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := p.NewGPUPool(1, 1).Acquire()
	h.Step(vfx.Tick, matrix.Vec3{})
	b := &SpriteBatch{GPU: h.GPUStream(0)}
	g := NewDrawInstanceGroup(nil, b.Size(), nil)
	g.MaterialInstance = &Material{}
	g.AddInstance(b)
	a, z := newRenderViewFrame(newRenderView(RenderViewOptions{}, 1)), newRenderViewFrame(newRenderView(RenderViewOptions{}, 2))
	capture := func() {
		g.beginCaptureRound()
		g.CaptureDataForView(LightsForRender{}, a)
		g.CaptureDataForView(LightsForRender{}, z)
		g.endCaptureRound()
	}
	capture()
	x, y := g.viewStates[a.Key()].vfx, g.viewStates[z.Key()].vfx
	if x.vfxStorage != y.vfxStorage || x.refs != 2 || &x.words[0] == &y.words[0] {
		t.Fatal("views must share device buffers but own their snapshots")
	}
	if n := testing.AllocsPerRun(100, capture); n != 0 {
		t.Fatalf("multi-view capture allocated %g times", n)
	}
	// Simulate the first camera finishing compute. The second can skip
	// preparing descriptors entirely if the captured draw matches.
	x.command[0], x.last = 6, x
	if !y.reuseOutput(6) || y.reuseOutput(3) {
		t.Fatal("expected reuse for the same draw only")
	}
	y.words[0]++
	if y.reuseOutput(6) {
		t.Fatal("reused output after the candidate count changed")
	}
	y.words[0]--
	x.flockTick, x.flockGeneration = x.flock.tick, x.flock.generation
	h.Step(vfx.Tick, matrix.Vec3{})
	capture()
	if y.reuseOutput(6) || y.flock.lastGeneration != h.GPUStream(0).Generation || y.flock.survivors[0] != 30 {
		t.Fatal("stale draw or missing flock progress from the previous camera")
	}
	// Removing the camera that submitted a dispatch must leave both
	// buffers alive until the last descriptor owner has gone away.
	recorder := &recordingBufferTrashReleaser{}
	var ld GPULogicalDevice
	ld.bufferTrash.releaser = recorder
	x.last = x
	x.output.block = &geometryBlock{buffer: testBufferHandle(0), memory: testMemoryHandle(1)}
	x.state.block = &geometryBlock{buffer: testBufferHandle(2), memory: testMemoryHandle(3)}
	x.table = &geometryBlock{buffer: testBufferHandle(4), memory: testMemoryHandle(5)}
	ld.destroyGroupViewState(g.viewStates[a.Key()])
	for range maxFramesInFlight {
		ld.bufferTrash.Cycle()
	}
	if len(recorder.events) != 0 || y.refs != 1 || y.last != nil {
		t.Fatal("removing one camera broke shared state")
	}
	ld.destroyGroupViewState(g.viewStates[z.Key()])
	for range maxFramesInFlight {
		ld.bufferTrash.Cycle()
	}
	freed := 0
	for _, event := range recorder.events {
		if event == "free-memory" {
			freed++
		}
	}
	if freed != 3 {
		t.Fatalf("final camera freed %d buffers, expected one state, output and table", freed)
	}
}
