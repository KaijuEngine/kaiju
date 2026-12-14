package rendering

import "testing"

func TestVFXStatisticsExcludeOrdinaryTransparency(t *testing.T) {
	var pass RenderPass
	var shader Shader
	for _, name := range []string{"transparent", "vfx_additive", distortionPass} {
		pass.construction.Name = name
		shader.data.Vertex = "basic.vert.spv"
		if pass.statisticsClass(&shader, false, false) != noDrawClass {
			t.Fatalf("ordinary draw included in %s VFX count", name)
		}
		shader.data.Vertex = "vfx.vert.spv"
		if pass.statisticsClass(&shader, false, false) != vfxDraw {
			t.Fatalf("missing VFX count in %s", name)
		}
	}
}

func TestGPUStatisticsPublish(t *testing.T) {
	g := new(GPUDevice)
	g.SetGPUTimingEnabled(true)
	timer := g.timing.Load()
	timer.validBits, timer.period = 64, 1
	timer.values[1] = 100
	slot := &timer.slots[1]
	slot.count = 1
	// A change of shader separates two masked ranges in the same early pass.
	classes := [...]gpuDrawClass{
		classifyDraw("pbr_masked.frag.spv", false, false),
		classifyDraw("pbr_opaque.frag.spv", false, false),
		classifyDraw("pbr_masked.frag.spv", false, false),
		classifyDraw("pbr_opaque.frag.spv", false, true),
		classifyDraw("pbr_masked.frag.spv", false, true),
		classifyDraw("depth.frag.spv", true, false),
		classifyDraw("depth_masked.frag.spv", true, false),
		vfxDraw,
	}
	copy(slot.statistics.classes[:], classes[:])
	slot.statistics.cascades[5], slot.statistics.cascades[6] = 1, 3
	p := gpuStatisticsPool{}
	for i := range classes {
		base := uint64(1) << i
		p.values[i] = [3]uint64{base, base * 2, base << 32}
	}
	// Unused rows can still contain a previous frame's data.
	p.values[len(classes)] = [3]uint64{999, 999, 999}
	want := GPUPipelineStatistics{
		Supported: true, Queries: len(classes),
		EarlyMasked:  GPUInvocationCounts{5, 10, 5 << 32},
		EarlySolid:   GPUInvocationCounts{2, 4, 2 << 32},
		LateSolid:    GPUInvocationCounts{8, 16, 8 << 32},
		LateMasked:   GPUInvocationCounts{16, 32, 16 << 32},
		ShadowSolid:  GPUInvocationCounts{32, 64, 32 << 32},
		ShadowMasked: GPUInvocationCounts{64, 128, 64 << 32},
		VFX:          GPUInvocationCounts{128, 256, 128 << 32},
	}
	want.Cascades[0].Solid = want.ShadowSolid
	want.Cascades[2].Masked = want.ShadowMasked
	dst := make([]GPUFrameTiming, 1)
	run := func() {
		g.CaptureGPUTimings(dst)
		timer.active = slot
		timer.submitted()
		slot.statistics.sample = GPUPipelineStatistics{Supported: true, Queries: len(classes)}
		p.sum(&slot.statistics)
		timer.publish(slot)
		if dst[0].Statistics != want || dst[0] != g.GPUTiming() {
			t.Fatalf("wrong fenced statistics: %+v", dst[0].Statistics)
		}
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("statistics publication allocated %g times", n)
	}
}

func TestGPUStatisticsDisabledAndOverflow(t *testing.T) {
	g := new(GPUDevice)
	g.SetGPUTimingEnabled(true)
	timer := g.timing.Load()
	timer.active = &timer.slots[1]
	// Unsupported or disabled stats must not invoke any Vulkan command.
	q := g.beginDrawStatistics(nil)
	if q.slot != nil {
		t.Fatal("timestamp-only frame enabled statistics")
	}
	q.selectClass(nil, noDrawClass)
	slot := &timer.active.statistics
	p := gpuStatisticsPool{}
	p.read(nil, slot, 1)
	if slot.sample != (GPUPipelineStatistics{Supported: true}) {
		t.Fatal("empty frame should have supported, empty statistics")
	}
	q.slot = slot
	slot.sample.Queries = maxStatisticsQueries
	q.current = earlySolid
	q.selectClass(nil, earlySolid)
	if slot.sample.Dropped != 0 {
		t.Fatal("contiguous ranges should share a query")
	}
	q.current = noDrawClass
	q.selectClass(nil, earlyMasked)
	q.selectClass(nil, noDrawClass)
	if slot.sample.Dropped != 1 || slot.sample.Queries != maxStatisticsQueries || q.current != noDrawClass {
		t.Fatal("query overflow lost a measurement or started an invalid query")
	}
}
