// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"runtime"
	"unsafe"

	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/gi/patches"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
	"kaijuengine.com/tinybvh"
)

// Android cannot retain a full scene per in-flight replacement. A bounded
// view waits for its readers and packs directly into coherent Vulkan memory.
const boundedPatchStorage = runtime.GOOS == "android"

const patchShader = "surface_patches.comp.spv"

type patchPass struct {
	queries   *patchQueries
	restored  bool
	volume    patches.Volume
	history   patches.History
	previous  *geometryBlock
	carry     []vk.BufferCopy
	kernel    chartPublisher
	lights    patches.Lighting
	scene     patches.Scene
	rigid     patches.RigidCache
	resident  patches.Residency
	meshes    map[*skySurface]*tinybvh.BVH
	submitted *bool
}

func (g *GPUDevice) preparePatches(state *globalUniformBufferSet, view RenderViewFrame, sources SurfaceSources) (stats SurfaceGIStats) {
	var clock chrono.HighResolutionTimer
	clock.Start()
	defer func() { stats.PatchPrepareNS = clock.Elapsed().Nanoseconds() }()
	settings := view.Options.surfaceGI
	fail := func(reason string) SurfaceGIStats {
		g.releaseSurfaceGI(state, true)
		return SurfaceGIStats{Fallback: reason}
	}
	if view.surface == nil || settings.ChartCheck != SurfaceChartOff || settings.VertexLattice ||
		(settings.Mode != SurfaceGILive && settings.Mode != SurfaceGIIndirect) {
		return fail("surface patches require opaque inputs and live or indirect mode")
	}
	if sources.failure != "" {
		return fail(sources.failure)
	}
	lights, err := patches.Lights(sources.values[:sources.count])
	if err != nil {
		return fail(err.Error())
	}
	if settings.transport().Enabled() && settings.Cascades == 0 {
		return fail("patch feedback requires cascades")
	}
	var volume patches.Volume
	if settings.Cascades != 0 {
		volume, err = patches.Around(state.patchEye, settings.PatchSize, settings.Cascades)
		if err != nil {
			return fail(err.Error())
		}
	}
	s := state.surface
	if s == nil || s.patches == nil || s.scene != view.surface || s.settings != settings || s.patches.volume != volume {
		next := &surfaceGPU{scene: view.surface, settings: settings, patches: &patchPass{volume: volume}}
		// Old GPU readers retain immutable packed nodes and descriptors.
		// Only the render thread touches the mutable CPU scene.
		if s != nil && s.patches != nil {
			next.patches.scene = s.patches.scene
			next.patches.meshes = s.patches.meshes
			next.patches.rigid = s.patches.rigid
			s.patches.rigid = patches.RigidCache{}
			next.stats.Updates = s.stats.Updates
		}
		carry := s != nil && s.patches != nil && s.scene == view.surface && s.settings == settings &&
			s.patches.lights == lights && s.patches.submitted != nil && *s.patches.submitted
		next.failure = next.buildPatches(g, s, carry)
		if next.failure == nil && next.patches.restored {
			next.patches.lights = lights
			next.patches.submitted = new(bool)
		} else if next.failure == nil && carry && volume.Levels == 0 {
			next.patches.history.Carry(s.patches.history, func(from, to, words uint32) {
				next.patches.carry = append(next.patches.carry, vk.BufferCopy{SrcOffset: vk.DeviceSize(from) * 4, DstOffset: vk.DeviceSize(to) * 4, Size: vk.DeviceSize(words) * 4})
				next.stats.PatchHistoryCopies += int(words) / 10
			})
			if len(next.patches.carry) > 0 {
				// Keep the source alive through the copy and any discarded command
				// buffer. Only a successful queue submission consumes this migration.
				next.patches.previous = s.slots[0].block
				s.slots[0].block = nil
				next.patches.lights = lights
				next.patches.submitted = new(bool)
			}
		}
		s = next
		g.replaceSurfaceGI(state, s, true)
		stats = s.stats
	} else {
		stats = s.stats
		stats.PatchRefits, stats.PatchRebuilt = 0, false
		stats.PatchNativeBuildNS, stats.PatchNativeScratchBytes = 0, 0
		stats.PatchHistoryCopies = 0
		stats.PatchReusedFaces = 0
		stats.PatchNativeInputBytes, stats.PatchNativeReusedFaces = 0, 0
		stats.UploadedBytes, stats.PatchBuildNS, stats.PatchScratchBytes = 0, 0, 0
	}
	if s.failure != nil {
		stats.Fallback = s.failure.Error()
		return stats
	}
	p := s.patches
	if p.previous != nil && (*p.submitted || p.lights != lights) {
		g.LogicalDevice.retireGeometryBlock(p.previous)
		p.previous = nil
		p.carry = nil
	}
	if p.submitted == nil || p.lights != lights {
		p.lights = lights
		p.restored = false
		p.submitted = new(bool)
	}
	if !*p.submitted {
		stats.UploadedBytes += 4 * len(lights.Local)
	}
	s.ready = true
	s.stats.Lights = sources.count
	stats.Lights = sources.count
	stats.UploadedBytes += patchPushBytes(settings, p.queries != nil)
	return stats
}

// Two adjacent lanes share a receiver. The ordinary 64-site dispatch
// remains available for other ray counts and large scenes on limited GPUs.
func mobilePairGroups(settings SurfaceGISettings, sites int, limit uint32) uint32 {
	if settings.Directions != 2 || settings.transport().Enabled() {
		return 0
	}
	groups := uint32((sites + 31) / 32)
	if groups > limit {
		return 0
	}
	return groups
}

// Count every recorded push, including the repeated light values used
// by the separate native environment dispatch.
func patchPushBytes(settings SurfaceGISettings, native bool) int {
	const size = 32
	if !settings.transport().Enabled() {
		return size
	}
	if native && settings.DistanceFallback {
		return 3 * size
	}
	return 2 * size
}

const patchUsage = gpu_types.BufferUsageStorageBufferBit | gpu_types.BufferUsageTransferDstBit | gpu_types.BufferUsageTransferSrcBit

func patchWordsMapped(block *geometryBlock) []uint32 {
	return unsafe.Slice((*uint32)(unsafe.Pointer(&block.mapped[0])), block.capacity/4)
}

func (s *surfaceGPU) buildPatches(g *GPUDevice, old *surfaceGPU, carry bool) error {
	if s.scene.failure != "" {
		return errors.New(s.scene.failure)
	}
	if s.scene.skipped != 0 {
		return errors.New("missing surface GI shader on a lit draw")
	}
	var err error
	var count int
	p := s.patches
	var clock chrono.HighResolutionTimer
	clock.Start()
	meshes := make(map[*skySurface]*tinybvh.BVH)
	placements := make([]tinybvh.Instance, len(s.scene.objects))
	for i, o := range s.scene.objects {
		count += len(o.mesh.indices) / 3
		tree := meshes[o.mesh]
		if tree == nil {
			tree = p.meshes[o.mesh]
		}
		if tree == nil {
			tree, err = tinybvh.New(o.mesh.points, o.mesh.indices, tinybvh.Options{})
			if err != nil {
				return err
			}
		}
		meshes[o.mesh] = tree
		placements[i] = tinybvh.Instance{BLAS: tree, Transform: o.model}
	}
	changes, err := p.scene.Update(placements)
	if err != nil {
		return err
	}
	elapsed := clock.Elapsed()
	p.meshes = meshes
	var grid patches.Grid
	scratch := count * int(unsafe.Sizeof(patches.Face{}))
	mapped := p.volume.Levels > 0
	if mapped {
		limit := int(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange / 4)
		p.resident.MaxWords = limit
		var saved []uint32
		reserve := func(n int) ([]uint32, error) {
			if uint64(n)*4 > uint64(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange) {
				return nil, errors.New("surface patch buffer exceeds storage limit")
			}
			var block *geometryBlock
			if old != nil && old.patches != nil && old.slots[0].block != nil {
				// Only previously submitted work is waited here. The current
				// frame fence may have been reset and is not yet submitted.
				if e := vk.Error(vk.DeviceWaitIdle(vk.Device(g.LogicalDevice.Handle))); e != nil {
					return nil, e
				}
				block = old.slots[0].block
				old.slots[0].block = nil
				if carry {
					saved = old.patches.history.Saved(patchWordsMapped(block))
				}
				if block.capacity < n*4 {
					block.destroy(g)
					block = nil
				} else if !boundedPatchStorage && old.failure == nil {
					p.resident = old.patches.resident
					old.patches.resident = patches.Residency{}
				}
			}
			if block == nil {
				capacity := n
				if !boundedPatchStorage && n >= 1<<20 {
					// Allow small changes in visible site and material counts.
					capacity = min(limit, (n+(1<<18)-1) & ^((1<<18)-1))
				}
				// Shading and traversal read this same snapshot every frame.
				// Prefer a coherent mapping on the GPU when available. Keep
				// bounded mobile allocation and the ordinary coherent fallback.
				allocate := newGeometryBlock
				if !boundedPatchStorage {
					allocate = newChartBlock
				}
				block = allocate(g, capacity*4, patchUsage)
				if block == nil && capacity > n {
					block = allocate(g, n*4, patchUsage)
				}
			}
			if block == nil {
				return nil, errors.New("surface patch buffer allocation failed")
			}
			s.slots[0].block = block
			return patchWordsMapped(block)[:n], nil
		}
		shiftScratch := 0
		if carry && !boundedPatchStorage && count >= 1<<16 {
			shiftScratch, err = p.rigid.Shift(p.volume, placements, func(i, tri int) patches.Face {
				o := s.scene.objects[i]
				instance := skyObject{model: o.model}
				var f patches.Face
				for k := range f.Points {
					f.Points[k] = instance.point(o.mesh.points[o.mesh.indices[3*tri+k]])
				}
				return f
			})
			if err != nil {
				return err
			}
		}
		grid, err = s.cascadeGrid(count, reserve)
		// The shift workers finish before packing begins.
		scratch = max(shiftScratch, p.volume.Levels*patches.Side*patches.Side*patches.Side*6*4+len(saved)*4)
		if err == nil && saved != nil {
			s.stats.PatchHistoryCopies = p.history.Restore(grid.Words, old.patches.history, saved)
			p.restored = s.stats.PatchHistoryCopies != 0
		}
	} else {
		faces, materials, e := s.scene.triangles()
		if e != nil {
			return e
		}
		inputs := make([]patches.Face, len(faces))
		for i, f := range faces {
			d := &materials[i]
			inputs[i] = patches.Face{Points: f.P, Diffuse: d.reflectance(1./3, 1./3), Emission: d.emitted(1./3, 1./3)}
		}
		scratch += count * int(unsafe.Sizeof(faces[0])+unsafe.Sizeof(materials[0]))
		grid, err = p.scene.Grid(inputs, s.settings.PatchSize, s.settings.Directions, uint32(s.settings.Mode))
	}
	if err != nil {
		return err
	}
	size := len(grid.Words) * 4
	pd := &g.PhysicalDevice
	limits := pd.Properties.Limits
	if !mapped {
		scratch += size
	}
	s.stats = SurfaceGIStats{Orders: 1, Updates: s.stats.Updates, PatchHistoryCopies: s.stats.PatchHistoryCopies,
		PatchRebuilt: changes.Rebuilt, PatchRefits: changes.Refits, PatchMeshes: len(meshes), PatchInstances: len(placements), Faces: count, PatchCenter: p.volume.Center, Sites: int(grid.Words[1]),
		PatchBuildNS: elapsed.Nanoseconds(), PatchBVHBytes: grid.BVHBytes,
		PatchScratchBytes: scratch,
		PatchReusedFaces:  p.rigid.Reused, PatchRigidBytes: p.rigid.Bytes,
		CPUBytes: p.resident.MetadataBytes() + p.rigid.Bytes + int(unsafe.Sizeof(*s.patches)) + cap(p.history.Sites)*int(unsafe.Sizeof(patches.Key{})) + cap(s.scene.objects)*int(unsafe.Sizeof(surfacePlacement{}))}
	if !pd.FindGraphicsFamiliy().IsCompute || uint64(size) > uint64(limits.MaxStorageBufferRange) ||
		limits.MaxPushConstantsSize < 32 || limits.MaxComputeWorkGroupSize[0] < 64 ||
		limits.MaxComputeWorkGroupInvocations < 64 || uint32((s.stats.Sites+63)/64) > limits.MaxComputeWorkGroupCount[0] {
		return errors.New("surface patch dispatch exceeds device compute or storage limits")
	}
	block := s.slots[0].block
	if !mapped {
		block = newGeometryBlock(g, size, patchUsage)
		if block == nil {
			return errors.New("surface patch buffer allocation failed")
		}
		s.slots[0].block = block
		copy(block.mapped, unsafe.Slice((*byte)(unsafe.Pointer(&grid.Words[0])), size))
	}
	s.stats.GPUBytes, s.stats.UploadedBytes = block.capacity, size-p.resident.UntouchedBytes()
	k := &s.patches.kernel
	shader := patches.Shader
	if boundedPatchStorage {
		shader = patches.MobileShader
	}
	if s.settings.transport().Enabled() {
		shader = patches.FeedbackShader
		s.stats.PatchDenoisePasses = s.settings.DenoisePasses
		if s.settings.DistanceFallback {
			s.stats.PatchProbeRays = 6 * patches.ProbeSamples
		}
		s.stats.PatchFeedback, s.stats.PatchFiltered = s.settings.MultiBounce, s.settings.SpatialFilter
		if s.settings.MultiBounce {
			s.stats.Orders = 2
		} // two or more via recursive feedback
	}
	if s.settings.HardwareQueries {
		if !g.LogicalDevice.RayQueriesEnabled() {
			s.stats.PatchQueryFailure = "Vulkan ray queries unavailable or not requested at startup"
		} else {
			clock.Start()
			q := new(patchQueries)
			var prev *patchQueries
			if old != nil && old.patches != nil {
				prev = old.patches.queries
			}
			err := q.prepare(g, s, block, count, prev)
			s.stats.PatchNativeBuildNS = clock.Elapsed().Nanoseconds()
			if err == nil {
				p.queries = q
				s.stats.PatchHardware = true
				return nil
			}
			q.release(g)
			s.stats.PatchSiteGroups = 0
			s.stats.PatchQueryFailure = err.Error()
		}
	}
	if boundedPatchStorage {
		// Publish at preparation, before the frame takes its stats snapshot.
		s.stats.PatchSiteGroups = mobilePairGroups(s.settings, s.stats.Sites, limits.MaxComputeWorkGroupCount[0])
		if s.stats.PatchSiteGroups != 0 {
			shader = patches.PairShader
		}
	}
	k.shader = newBuiltinComputeShader(patchShader)
	if err := g.createComputeModule(k.shader, shader); err != nil {
		return err
	}
	return k.describe(g, block)
}

// Serialize this view's persistent history against the previous frame on
// the same queue. The bounded path also makes history visible to a future host read.
func (s *surfaceGPU) recordPatches(g *GPUDevice, cmd vk.CommandBuffer) {
	const (
		compute  = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
		graphics = vk.PipelineStageFlags(vc.PipelineStageVertexShaderBit | vc.PipelineStageFragmentShaderBit)
		read     = vk.AccessFlags(vc.AccessShaderReadBit)
		write    = vk.AccessFlags(vc.AccessShaderWriteBit)
	)
	timer := g.beginGPUTiming(cmd, "surface-patches")
	defer timer.end()
	barrier := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: read | write, DstAccessMask: read | write}
	vk.CmdPipelineBarrier(cmd, compute|graphics, compute, 0, 1, &barrier, 0, nil, 0, nil)
	p := s.patches
	var layout vk.PipelineLayout
	if p.queries != nil {
		layout = p.queries.bind(cmd)
	} else {
		layout = p.kernel.bind(cmd)
	}
	push := p.lights.Sun
	if !*p.submitted {
		// Light edits invalidate visibility for the whole first-bounce
		// domain. Order the transfer after the preceding shader reads.
		const transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
		const update = vk.AccessFlags(vc.AccessTransferWriteBit)
		barrier.SrcAccessMask, barrier.DstAccessMask = read|write, update|vk.AccessFlags(vc.AccessTransferReadBit)
		vk.CmdPipelineBarrier(cmd, compute|graphics, transfer, 0, 1, &barrier, 0, nil, 0, nil)
		block := s.slots[0].block
		if p.previous != nil {
			vk.CmdCopyBuffer(cmd, vk.Buffer(p.previous.buffer.Handle), vk.Buffer(block.buffer.Handle), uint32(len(p.carry)), &p.carry[0])
		} else if !p.restored {
			push[7] = 1
		}
		vk.CmdUpdateBuffer(cmd, vk.Buffer(block.buffer.Handle), patches.LightOffset*4, patches.LightWords*4, &p.lights.Local[0])
		barrier.SrcAccessMask, barrier.DstAccessMask = update, read|write
		vk.CmdPipelineBarrier(cmd, transfer, compute, 0, 1, &barrier, 0, nil, 0, nil)
	}
	groups := uint32((s.stats.Sites + 63) / 64)
	if s.stats.PatchSiteGroups != 0 {
		groups = s.stats.PatchSiteGroups
	}
	if p.queries != nil && p.queries.site != nil {
		// Both dispatches read the previous published field. Only the probe
		// writes the six lobe records, only the sites write temporal storage.
		if s.settings.DistanceFallback {
			vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, 32, unsafe.Pointer(&push[0]))
			vk.CmdDispatch(cmd, 6, 1, 1)
		}
		layout = bindPatchKernel(cmd, p.queries.site)
	}
	vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, 32, unsafe.Pointer(&push[0]))
	vk.CmdDispatch(cmd, groups, 1, 1)
	if s.settings.transport().Enabled() {
		// Complete all prior-light reads before overwriting any site. The
		// filter must see the complete temporal field, including other groups.
		barrier.SrcAccessMask, barrier.DstAccessMask = read|write, read|write
		vk.CmdPipelineBarrier(cmd, compute, compute, 0, 1, &barrier, 0, nil, 0, nil)
		if p.queries != nil && p.queries.site != nil {
			layout = p.queries.bind(cmd)
		}
		push[7] = 2
		vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, 32, unsafe.Pointer(&push[0]))
		vk.CmdDispatch(cmd, uint32((s.stats.Sites+63)/64), 1, 1)
	}
	barrier.SrcAccessMask, barrier.DstAccessMask = write, read
	dst := graphics
	if p.volume.Levels > 0 {
		dst |= vk.PipelineStageFlags(vc.PipelineStageHostBit)
		barrier.DstAccessMask |= vk.AccessFlags(vc.AccessHostReadBit)
	}
	vk.CmdPipelineBarrier(cmd, compute, dst, 0, 1, &barrier, 0, nil, 0, nil)
	s.stats.Updates++
}
