package rendering

import (
	"log/slog"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// GPUInvocationCounts contains input primitives, vertex invocations, primitives output
// by clipping, and fragment shader invocations. Fragment includes invocations
// that discard and is not a count of unique pixels or depth-test survivors.
type GPUInvocationCounts struct {
	InputPrimitives, Vertex, Clipping, Fragment uint64
	// SamplesPassed counts samples passing per-fragment tests at draw time
	// when PreciseOcclusion is true. Later draws may overwrite those samples.
	// Discard, depth, helper lanes and MSAA all affect comparisons to Fragment.
	SamplesPassed uint64
}

func (a GPUInvocationCounts) Add(b GPUInvocationCounts) GPUInvocationCounts {
	return GPUInvocationCounts{a.InputPrimitives + b.InputPrimitives, a.Vertex + b.Vertex, a.Clipping + b.Clipping,
		a.Fragment + b.Fragment, a.SamplesPassed + b.SamplesPassed}
}

// GPUPipelineStatistics covers opaque, VFX and shadow draws in all
// views. Set KAIJU_GPU_STATS=1 before device creation and enable GPU timing.
// Unsplit opaque draws are early. Masked denotes the stock PBR and depth
// cutout shaders. Discard samples with any dropped query ranges.
type GPUPipelineStatistics struct {
	Supported, PreciseOcclusion bool
	Queries, Dropped            int
	EarlySolid, EarlyMasked     GPUInvocationCounts
	LateSolid, LateMasked       GPUInvocationCounts
	ShadowSolid, ShadowMasked   GPUInvocationCounts
	VFX                         GPUInvocationCounts
	// Per-cascade subsets of ShadowSolid and ShadowMasked, including repairs.
	Cascades [MaxCascades]struct{ Solid, Masked GPUInvocationCounts }
	// Cube faces are separate from the directional totals and cascades.
	PointShadowSolid, PointShadowMasked GPUInvocationCounts
}

type gpuDrawClass uint8

const (
	noDrawClass gpuDrawClass = iota
	earlySolid
	earlyMasked
	lateSolid
	lateMasked
	shadowSolid
	shadowMasked
	vfxDraw
	pointShadowSolid
	pointShadowMasked
)

// A transparent pass can contain ordinary meshes too. Stop any active
// range at a non-VFX shader so those fragments never inflate VFX counts.
func (r *RenderPass) statisticsClass(shader *Shader, shadow, late bool) gpuDrawClass {
	if shadow || r.construction.Name == "opaque" {
		class := classifyDraw(shader.data.Fragment, shadow, late)
		if shadow && r.queries.pointShadow {
			if class == shadowMasked {
				return pointShadowMasked
			}
			return pointShadowSolid
		}
		return class
	}
	if isVFXVertex(shader.data.Vertex) {
		return vfxDraw
	}
	return noDrawClass
}

func classifyDraw(fragment string, shadow, late bool) gpuDrawClass {
	if shadow {
		if fragment == "depth_masked.frag.spv" {
			return shadowMasked
		}
		return shadowSolid
	}
	if late {
		if fragment == "pbr_masked.frag.spv" {
			return lateMasked
		}
		return lateSolid
	}
	if fragment == "pbr_masked.frag.spv" {
		return earlyMasked
	}
	return earlySolid
}

// Each contiguous run of like draws costs one query per pool regardless of
// instance, page or indirect draw count. Both pools use the same indices.
const maxStatisticsQueries = 256 + extraJungleQueries

type gpuStatisticsSlot struct {
	classes  [maxStatisticsQueries]gpuDrawClass
	cascades [maxStatisticsQueries]uint8 // one-based, zero for unassigned passes
	sample   GPUPipelineStatistics
}

type gpuStatisticsPool struct {
	pool, occlusion vk.QueryPool
	values          [maxStatisticsQueries][4]uint64
	passed          [maxStatisticsQueries]uint64
}

func newGPUStatisticsPool(g *GPUDevice) *gpuStatisticsPool {
	info := vk.QueryPoolCreateInfo{
		SType:      vc.StructureTypeQueryPoolCreateInfo,
		QueryType:  vc.QueryTypePipelineStatistics,
		QueryCount: maxFramesInFlight * maxStatisticsQueries,
		PipelineStatistics: vk.QueryPipelineStatisticFlags(vc.QueryPipelineStatisticInputAssemblyPrimitivesBit |
			vc.QueryPipelineStatisticVertexShaderInvocationsBit |
			vc.QueryPipelineStatisticClippingPrimitivesBit | vc.QueryPipelineStatisticFragmentShaderInvocationsBit),
	}
	p := new(gpuStatisticsPool)
	if res := vk.CreateQueryPool(vk.Device(g.LogicalDevice.Handle), &info, nil, &p.pool); res != vc.Success {
		slog.Warn("Failed to create pipeline statistics pool", "result", res)
		return nil
	}
	g.LogicalDevice.dbg.track(unsafe.Pointer(p.pool))
	// Non-precise occlusion can legally return just a boolean.
	if g.PhysicalDevice.Features.OcclusionQueryPrecise {
		info.QueryType = vc.QueryTypeOcclusion
		info.PipelineStatistics = 0
		var pool vk.QueryPool
		if res := vk.CreateQueryPool(vk.Device(g.LogicalDevice.Handle), &info, nil, &pool); res == vc.Success {
			p.occlusion = pool
			g.LogicalDevice.dbg.track(unsafe.Pointer(pool))
		} else {
			slog.Warn("Failed to create precise occlusion pool", "result", res)
		}
	}
	return p
}

// The first measured pass resets its slot outside the render pass. All
// measured primaries share the same queue stage and retain recording order.
func (g *GPUDevice) beginDrawStatistics(cmd vk.CommandBuffer) gpuDrawQueries {
	t := g.timing.Load()
	if t == nil || t.active == nil || t.statistics == nil {
		return gpuDrawQueries{}
	}
	slot := &t.active.statistics
	base := uint32(g.Painter.currentFrame * maxStatisticsQueries)
	if slot.sample.Queries == 0 {
		vk.CmdResetQueryPool(cmd, t.statistics.pool, base, maxStatisticsQueries)
		if t.statistics.occlusion != nil {
			vk.CmdResetQueryPool(cmd, t.statistics.occlusion, base, maxStatisticsQueries)
		}
	}
	return gpuDrawQueries{pool: t.statistics.pool, occlusion: t.statistics.occlusion, base: base, slot: slot}
}

// Queries are opened and closed in the same secondary or inline command
// buffer. No query is active across vkCmdExecuteCommands or a subpass end.
type gpuDrawQueries struct {
	pool, occlusion vk.QueryPool
	base            uint32
	slot            *gpuStatisticsSlot
	current         gpuDrawClass
	cascade         uint8
	pointShadow     bool
}

// A cube face reuses the cascade-zero depth pipeline but does not contribute
// to its directional totals. Route queries by the recorded pass name.
func (q *gpuDrawQueries) setPass(name string) {
	q.pointShadow = name == pointShadowPassName
	q.cascade = 0
	if index, ok := shadowCascadeIndex(name); ok {
		q.cascade = uint8(index + 1)
	}
}

func (q *gpuDrawQueries) selectClass(cmd vk.CommandBuffer, class gpuDrawClass) {
	if class == q.current {
		return
	}
	n := q.slot.sample.Queries
	if q.current != noDrawClass {
		if q.occlusion != nil {
			vk.CmdEndQuery(cmd, q.occlusion, q.base+uint32(n-1))
		}
		vk.CmdEndQuery(cmd, q.pool, q.base+uint32(n-1))
		q.current = noDrawClass
	}
	if class == noDrawClass {
		return
	}
	if n == maxStatisticsQueries {
		q.slot.sample.Dropped++
		return
	}
	q.slot.classes[n] = class
	q.slot.cascades[n] = q.cascade
	q.slot.sample.Queries++
	q.current = class
	vk.CmdBeginQuery(cmd, q.pool, q.base+uint32(n), 0)
	if q.occlusion != nil {
		vk.CmdBeginQuery(cmd, q.occlusion, q.base+uint32(n), vk.QueryControlFlags(vc.QueryControlPreciseBit))
	}
}

// Called after the normal frame fence. No extra wait or per-query readback.
func (p *gpuStatisticsPool) read(device vk.Device, slot *gpuStatisticsSlot, frame int) {
	n := slot.sample.Queries
	slot.sample.Supported = true
	slot.sample.PreciseOcclusion = p.occlusion != nil
	if n == 0 {
		return
	}
	const stride = unsafe.Sizeof(p.values[0])
	base := uint32(frame * maxStatisticsQueries)
	res := vk.GetQueryPoolResults(device, p.pool, base, uint32(n),
		uint(n)*uint(stride), unsafe.Pointer(&p.values[0]), vk.DeviceSize(stride), vk.QueryResultFlags(vc.QueryResult64Bit))
	if res == vc.Success && p.occlusion != nil {
		res = vk.GetQueryPoolResults(device, p.occlusion, base, uint32(n),
			uint(n)*8, unsafe.Pointer(&p.passed[0]), 8, vk.QueryResultFlags(vc.QueryResult64Bit))
	}
	if res != vc.Success {
		slot.sample.Dropped += n
		slot.sample.Queries = 0
		return
	}
	p.sum(slot)
}

// Vulkan packs selected statistics in increasing bit order. The optional
// occlusion query is a separate pool, with its own validity requirements.
func (p *gpuStatisticsPool) counts(i int) GPUInvocationCounts {
	v := p.values[i]
	return GPUInvocationCounts{InputPrimitives: v[0], Vertex: v[1], Clipping: v[2], Fragment: v[3]}
}

func (p *gpuStatisticsPool) sum(slot *gpuStatisticsSlot) {
	s := &slot.sample
	groups := [...]*GPUInvocationCounts{
		earlySolid: &s.EarlySolid, earlyMasked: &s.EarlyMasked,
		lateSolid: &s.LateSolid, lateMasked: &s.LateMasked,
		shadowSolid: &s.ShadowSolid, shadowMasked: &s.ShadowMasked,
		pointShadowSolid: &s.PointShadowSolid, pointShadowMasked: &s.PointShadowMasked,
		vfxDraw: &s.VFX,
	}
	for i, class := range slot.classes[:s.Queries] {
		group := groups[class]
		count := p.counts(i)
		if s.PreciseOcclusion {
			count.SamplesPassed = p.passed[i]
		}
		*group = group.Add(count)
		if id := slot.cascades[i]; id != 0 {
			c := &s.Cascades[id-1]
			switch class {
			case shadowSolid:
				c.Solid = c.Solid.Add(count)
			case shadowMasked:
				c.Masked = c.Masked.Add(count)
			}
		}
	}
}
