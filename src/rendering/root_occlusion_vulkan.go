// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const rootDepthShader = "root_occlusion.comp.spv"

// One lane per cluster. Match root_occlusion.comp and divide its workgroup evenly.
const (
	rootTile     = 4 // clusters per draw slot
	rootJobLanes = 2 * rootTile
	rootJobWords = 6
)

func rootDepthEnabled(g *GPUDevice, depth *RenderPassAttachmentDescriptionCompiled) bool {
	return g != nil && g.PhysicalDevice.IsValid() && depth.storedOpaqueDepth() &&
		depth.Image.Usage&gpu_types.ImageUsageSampledBit != 0 && depth.Image.Filter == gpu_types.FilterNearest && useRigidStream() &&
		os.Getenv("KAIJU_ROOT_HIZ") != "0" && g.PhysicalDevice.FindGraphicsFamiliy().IsCompute &&
		g.PhysicalDevice.Features.MultiDrawIndirect && g.PhysicalDevice.Features.DrawIndirectFirstInstance
}

type rootOcclusion struct {
	candidates []*geometryDrawState
	hasDepth   bool
	tried      bool
	shader     *Shader
	sets       [maxFramesInFlight]gpu_types.DescriptorSet
	pool       gpu_types.DescriptorPool
	jobs       []uint32
}

func (r *rootOcclusion) init(g *GPUDevice) {
	r.tried = true
	db := g.Painter.caches.AssetDatabase()
	if !db.Exists(rootDepthShader) {
		return
	}
	shader := newBuiltinComputeShader(rootDepthShader)
	if g.CreateShader(shader, db) != nil {
		g.destroyShaderHandleImpl(shader.RenderId)
		return
	}
	sets, pool, err := g.createDescriptorSet(shader.RenderId.descriptorSetLayout, 0)
	if err != nil {
		g.destroyShaderHandleImpl(shader.RenderId)
		return
	}
	r.shader, r.sets, r.pool = shader, sets, pool
}

func (r *rootOcclusion) destroy(g *GPUDevice) {
	if r.shader != nil {
		gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(r.pool, validDescriptorSets(r.sets))
		g.destroyShaderHandleImpl(r.shader.RenderId)
	}
}

// Pair adjacent draw slots within a placement. One GPU job can split at
// the largest hidden gap, even inside either half. Retain the original
// draw budget, index order and support for fixed-count indirect draws.
func (r *rootOcclusion) pack(f *geometryCommands, s *geometryDrawState, clip matrix.Mat4, limit uint32) {
	const step = skyClusterIndices * rootTile
	const batch = 2 * step
	var runs, jobs uint64
	for _, span := range s.ranges {
		if span.count == 0 || span.first%skyClusterIndices != 0 {
			return
		}
		jobs += uint64((span.count-1)/batch+1) * uint64(span.instances)
		runs += uint64((span.count-1)/step+1) * uint64(span.instances)
	}
	if runs == 0 || runs > uint64(limit) {
		return
	}
	boxes := s.rootCut.surface.clusters
	// Reserve GPU output and all pending input, including earlier groups.
	need := uint64(len(boxes))*6 + uint64(len(s.models))*16 + runs*5 + jobs*rootJobWords
	f.demandWords += need
	if need+uint64(len(r.jobs)) > uint64(cap(f.words)-len(f.words)-len(f.jobs)) {
		return
	}
	base := uint32(len(f.words))
	for _, b := range boxes {
		c, e := b.Center, b.Extent
		f.words = append(f.words, floatWord(c[0]), floatWord(c[1]), floatWord(c[2]), floatWord(e[0]), floatWord(e[1]), floatWord(e[2]))
	}
	models := uint32(len(f.words))
	for _, m := range s.models {
		for _, v := range matrix.Mat4Multiply(m, clip) {
			f.words = append(f.words, floatWord(v))
		}
	}
	start := uint32(len(f.words))
	out := start
	for _, span := range s.ranges {
		for i := range span.instances {
			instance := span.instance + i
			for first, end := span.first, span.first+span.count; first < end; {
				n := min(end-first, uint32(batch))
				r.jobs = append(r.jobs, out, models+16*instance, base+6*(first/skyClusterIndices), n, first, instance)
				out += 5 * ((n-1)/step + 1)
				first += n
			}
		}
	}
	// The dispatch writes all five words, including empty draws. Avoid
	// initializing mapped command memory only to overwrite it on the GPU.
	f.words = f.words[:out]
	s.indirect = append(s.indirect[:0], geometryIndirect{page: s.ranges[0].page, offset: start, runs: uint32(runs)})
}

// Only use a second pass when the prepass wrote depth and there is
// enough candidate geometry to amortize reducing a full-size image.
// A quarter of a triangle per pixel is a scheduling heuristic only.
func (r *rootOcclusion) worthwhile(width, height uint32) bool {
	if !r.hasDepth || width == 0 || height == 0 {
		return false
	}
	target := (uint64(width)*uint64(height) + 3) / 4
	var triangles uint64
	for _, s := range r.candidates {
		for _, span := range s.ranges {
			triangles += uint64(span.count/3) * uint64(span.instances)
			if triangles >= target {
				return true
			}
		}
	}
	return false
}

// Called after all ordinary geometry jobs have been recorded. Keep the
// original ranges available for the prepass, and don't replace any draw
// until the depth image, descriptors and dispatch are all available.
func (r *rootOcclusion) prepare(g *GPUDevice, pass *RenderPass, view RenderViewFrame) bool {
	defer clear(r.candidates)
	extent := pass.beginInfo.RenderArea.Extent
	if !r.worthwhile(extent.Width, extent.Height) {
		return false
	}
	f := g.geometry.compute.ensureFrame(g)
	if f == nil {
		return false
	}
	if !r.tried {
		r.init(g)
	}
	if r.shader == nil || !r.sets[g.Painter.currentFrame].IsValid() {
		return false
	}
	p := &g.geometry.depthPyramid
	depth, tex := p.prepare(g, pass, view)
	if depth == nil {
		return false
	}
	clip := matrix.Mat4Multiply(depth.key.camera, depth.key.projection)
	r.jobs = r.jobs[:0]
	for _, s := range r.candidates {
		r.pack(f, s, clip, g.PhysicalDevice.Properties.Limits.MaxDrawIndirectCount)
	}
	if len(r.jobs) == 0 {
		return false
	}
	pass.queries.selectClass(pass.activeSecondaryCommand().buffer, noDrawClass)
	pass.ExecuteSecondaryCommands()
	cmd := pass.activePrimaryCommand().buffer
	vk.CmdEndRenderPass(cmd)
	pass.nextOpaqueTiming(g, cmd, "opaque-depth")
	depth.reduce(cmd, &tex.TextureId, &p.shader.RenderId, p.verify)
	pass.nextOpaqueTiming(g, cmd, "opaque-cull")
	if view.stageRootDepth() {
		p.schedule.trackRoots(depth, r.jobs, &g.passes.geometry.Static)
	}
	r.record(g, cmd, f, depth)
	pass.nextOpaqueTiming(g, cmd, "opaque-late")
	return true
}

// An open view can have many triangles and almost no occlusion. Sample
// evenly across the existing indirect commands so checking the benefit
// has bounded cost. Feedback only schedules work, never hides geometry.
func (s *occlusionSchedule) trackRoots(f *depthFrame, jobs []uint32, stats *StaticInstanceStats) {
	stats.DepthSplits++
	s.track(f, stats)
	count := len(jobs) / rootJobWords
	n := min(count, 64)
	for i := range n {
		job := jobs[((2*i+1)*count/(2*n))*rootJobWords:]
		f.feedback.roots = append(f.feedback.roots, geometryCount{at: job[0], capacity: job[3]})
	}
}

func (s *occlusionSchedule) consumeRoots(f *depthFrame, words []uint32) {
	samples := f.feedback.roots
	f.feedback.roots = samples[:0]
	if !f.submitted || !s.matches(f.key) || f.feedback.probe != s.cooling {
		return
	}
	var total, visible uint64
	for _, sample := range samples {
		// Each job writes one or two VkDrawIndexedIndirectCommands.
		last := sample.at
		if sample.capacity > rootTile*skyClusterIndices {
			last += 5
		}
		if int(last) >= len(words) {
			return
		}
		total += uint64(sample.capacity)
		visible += uint64(words[sample.at])
		if last != sample.at {
			visible += uint64(words[last])
		}
	}
	if visible <= total {
		s.observe(total, total-visible)
	}
}

func (r *rootOcclusion) record(g *GPUDevice, cmd vk.CommandBuffer, f *geometryCommands, d *depthFrame) {
	set := vk.DescriptorSet(r.sets[g.Painter.currentFrame].Handle)
	info := bufferInfo(vk.Buffer(f.block.buffer.Handle), vk.DeviceSize(cap(f.words)*4))
	writes := [2]vk.WriteDescriptorSet{
		prepareSetWriteBuffer(set, []vk.DescriptorBufferInfo{info}, 0, vc.DescriptorTypeStorageBuffer),
		prepareSetWriteBuffer(set, d.buffers[:], 2, vc.DescriptorTypeStorageBuffer),
	}
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 2, &writes[0], 0, nil)
	layout := vk.PipelineLayout(r.shader.RenderId.pipelineLayout.Handle)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(r.shader.RenderId.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &set, 0, nil)
	start := uint32(len(f.words))
	f.words = append(f.words, r.jobs...)
	for left := uint32(len(r.jobs) / rootJobWords); left > 0; {
		n := min(left, uint32(65535*(64/rootJobLanes)))
		push := [5]uint32{d.key.packedWidth(), uint32(d.key.height), start, n, skyClusterIndices}
		vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, 20, unsafe.Pointer(&push))
		vk.CmdDispatch(cmd, (n*rootJobLanes+63)/64, 1, 1)
		start += rootJobWords * n
		left -= n
	}
	barrier := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessIndirectCommandReadBit)}
	dst := vk.PipelineStageFlags(vc.PipelineStageDrawIndirectBit)
	if len(d.feedback.roots) != 0 {
		dst |= vk.PipelineStageFlags(vc.PipelineStageHostBit)
		barrier.DstAccessMask |= vk.AccessFlags(vc.AccessHostReadBit)
	}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), dst, 0, 1, &barrier, 0, nil, 0, nil)
}
