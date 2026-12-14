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
		p.values[i] = [4]uint64{base * 3, base, base * 2, base << 32}
		p.passed[i] = base << 31
	}
	// Unused rows can still contain a previous frame's data.
	p.values[len(classes)] = [4]uint64{999, 999, 999, 999}
	p.passed[len(classes)] = 999
	want := GPUPipelineStatistics{
		Supported: true, PreciseOcclusion: true, Queries: len(classes),
		EarlyMasked:  GPUInvocationCounts{15, 5, 10, 5 << 32, 5 << 31},
		EarlySolid:   GPUInvocationCounts{6, 2, 4, 2 << 32, 2 << 31},
		LateSolid:    GPUInvocationCounts{24, 8, 16, 8 << 32, 8 << 31},
		LateMasked:   GPUInvocationCounts{48, 16, 32, 16 << 32, 16 << 31},
		ShadowSolid:  GPUInvocationCounts{96, 32, 64, 32 << 32, 32 << 31},
		ShadowMasked: GPUInvocationCounts{192, 64, 128, 64 << 32, 64 << 31},
		VFX:          GPUInvocationCounts{384, 128, 256, 128 << 32, 128 << 31},
	}
	want.Cascades[0].Solid = want.ShadowSolid
	want.Cascades[2].Masked = want.ShadowMasked
	dst := make([]GPUFrameTiming, 1)
	run := func() {
		g.CaptureGPUTimings(dst)
		timer.active = slot
		timer.submitted()
		slot.statistics.sample = GPUPipelineStatistics{Supported: true, PreciseOcclusion: true, Queries: len(classes)}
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
	// Unsupported precise queries must not leak stale sample counts.
	p.values[0] = [4]uint64{3, 1, 2, 3}
	p.passed[0] = 99
	slot.classes[0] = earlyMasked
	slot.sample.Queries = 1
	p.sum(slot)
	if slot.sample.EarlyMasked != (GPUInvocationCounts{3, 1, 2, 3, 0}) {
		t.Fatal("pipeline statistics without precise occlusion were corrupted")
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
