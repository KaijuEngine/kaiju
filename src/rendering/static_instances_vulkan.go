package rendering

import (
	"fmt"
	"log/slog"
	"os"
	"slices"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/scene_visibility"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

type staticInstanceChunk struct {
	cascades *shadowBindings
	output   staticSlice
	pages    *staticPageView
	inactive bool
	resident *geometryBlock
	latest   *staticInstanceFrame
	template scene_visibility.CellBatch
	source   []uint32 // immutable cells and matrices shared across streamed sections
	pool     gpu_types.DescriptorPool
	sets     [maxFramesInFlight]gpu_types.DescriptorSet
	frames   [maxFramesInFlight]staticInstanceFrame
	// Build and merge in ordinary memory. GPU-visible mappings can be
	// write-combined, making even a read of the previous command costly.
	scratch []vk.DrawIndexedIndirectCommand
}

type staticInstanceFrame struct {
	cascadeSet       vk.DescriptorSet
	joined           bool
	leader, follower *staticInstanceFrame
	sharedCommand    *staticInstanceFrame
	pageVersion      uint64
	cachedCaster     bool
	bound, header    staticSlice
	relist           bool
	chunk            *staticInstanceChunk
	region           vk.BufferCopy
	batch            scene_visibility.CellBatch
	block            *geometryBlock
	set              vk.DescriptorSet
	key              staticInstanceKey
	depth            depthDescriptor
	draws            []vk.DrawIndexedIndirectCommand
	clipped          int
}

type staticInstanceCompute struct {
	casters       shadowClassification
	visibility    staticVisibilityPass
	pages         staticPageCache
	tried         bool
	hiz           bool
	current       bool
	shader        *Shader
	jobs          []*staticInstanceFrame
	late          []*staticInstanceFrame
	shadows       [maxFramesInFlight]shadowCasterFrame
	feedbackFrame uint64
	barrier       vk.MemoryBarrier
}

func (c *staticInstanceCompute) init(g *GPUDevice) {
	if c.tried {
		return
	}
	c.tried = true
	if !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute || g.Painter.caches == nil {
		return
	}
	db := g.Painter.caches.AssetDatabase()
	path := "scene_cells.comp.spv"
	// Keep the single-buffer shader for the offscreen visibility tool and
	// devices running without a depth pyramid.
	const depthPath = "scene_cells_hiz.comp.spv"
	history := os.Getenv("KAIJU_HIZ") == "1" && os.Getenv("KAIJU_HIZ_STATIC") == "1"
	c.current = currentDepthEnabled()
	if (c.current || history) && db.Exists(depthPath) {
		path = depthPath
		c.hiz = true
	}
	if !db.Exists(path) {
		return
	}
	shader := newBuiltinComputeShader(path)
	if g.CreateShader(shader, db) == nil {
		c.shader = shader
	}
}

func (c *staticInstanceCompute) record(cmd vk.CommandBuffer, pass string, full bool) {
	// Section followers belong to this pass only. The cascade classifier
	// can share the input work but always emits independent output streams.
	clear(c.visibility)
	if c.casters.active != nil {
		cascade, _ := shadowCascadeIndex(pass)
		c.casters.collect(c.jobs, cascade, full)
	} else {
		c.dispatch(cmd, c.jobs)
	}
	c.jobs = c.jobs[:0]
}

func (c *staticInstanceCompute) recordLate(cmd vk.CommandBuffer) {
	c.dispatch(cmd, c.late)
	c.late = c.late[:0]
}

func (c *staticInstanceCompute) dispatch(cmd vk.CommandBuffer, jobs []*staticInstanceFrame) {
	if len(jobs) == 0 {
		return
	}
	// A large chunk has one GPU-local copy, shared between fence slots.
	// Wait for earlier draws and count readbacks before changing that copy.
	transfer := false
	for _, f := range jobs {
		ch := f.chunk
		if ch.resident == nil {
			continue
		}
		if !transfer {
			vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageVertexInputBit|vulkan_const.PipelineStageDrawIndirectBit|vulkan_const.PipelineStageTransferBit|vulkan_const.PipelineStageComputeShaderBit), vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit|vulkan_const.PipelineStageComputeShaderBit), 0, 0, nil, 0, nil, 0, nil)
			transfer = true
			c.pages.record(cmd)
		}
		// Full receiver crops can dispatch individually when another
		// cascade is cached or an input leaf still lives on the host.
		if f.cascadeSet == 0 && !f.joined && f.key.hull != (shadowHull{}) {
			f.writeCasterHull()
		}
		b := f.batch
		if ch.pages != nil {
			c.pages.transfers.header(f)
		} else if ch.latest == nil || f.relist {
			end := b.InstanceOffset(0)
			f.region = vk.BufferCopy{SrcOffset: f.header.offset, DstOffset: ch.output.offset, Size: vk.DeviceSize(end) * 4}
			vk.CmdCopyBuffer(cmd, vk.Buffer(f.block.buffer.Handle), vk.Buffer(ch.resident.buffer.Handle), 1, &f.region)
			// All subsequent slots only need a header and command. The CPU
			// reference path reads placements from the original spatial tree.
			ch.source = nil
			if len(ch.template.Words) > int(b.Words[1]) {
				ch.template.Words = slices.Clone(ch.template.Words[:b.Words[1]])
			}
		} else {
			// Only the planes, LOD parameters, material and indirect command change.
			vk.CmdUpdateBuffer(cmd, vk.Buffer(ch.resident.buffer.Handle), ch.output.offset, vk.DeviceSize(b.Words[1])*4, &b.Words[0])
		}
		ch.latest = f
	}
	if transfer {
		c.pages.transfers.record(cmd)
		c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vulkan_const.AccessTransferWriteBit), DstAccessMask: vk.AccessFlags(vulkan_const.AccessShaderReadBit | vulkan_const.AccessShaderWriteBit | vulkan_const.AccessIndirectCommandReadBit)}
		vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit), vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit|vulkan_const.PipelineStageDrawIndirectBit|vulkan_const.PipelineStageVertexShaderBit), 0, 1, &c.barrier, 0, nil, 0, nil)
	}
	var bound *Shader
	for i, f := range jobs {
		if f.joined {
			f.joined = false
			continue
		}
		set := &f.set
		shader := c.shader
		if f.cascadeSet != 0 {
			shader = c.casters.shader
			set = &f.cascadeSet
		} else if f.chunk.pages != nil {
			shader = c.pages.shader
			if f.chunk.pages.compact {
				shader = c.pages.compactShader
			}
		}
		id := &shader.RenderId
		changed := bound != shader
		if changed {
			vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
			bound = shader
		}
		vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointCompute, vk.PipelineLayout(id.pipelineLayout.Handle), 0, 1, set, 0, nil)
		// Binding a new chunk's descriptor does not disturb the camera
		// constants. Start each dispatch sequence with a fresh push.
		if c.hiz && f.cascadeSet == 0 && (changed || i == 0 || jobs[i-1].key.depth != f.key.depth) {
			vk.CmdPushConstants(cmd, vk.PipelineLayout(id.pipelineLayout.Handle), vk.ShaderStageFlags(vulkan_const.ShaderStageComputeBit), 0, uint32(unsafe.Sizeof(f.key.depth)), unsafe.Pointer(&f.key.depth))
		}
		vk.CmdDispatch(cmd, f.batch.GroupsX, 1, 1)
		f.cascadeSet = 0
	}
	c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vulkan_const.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(vulkan_const.AccessIndirectCommandReadBit | vulkan_const.AccessVertexAttributeReadBit | vulkan_const.AccessHostReadBit | vulkan_const.AccessTransferReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit), vk.PipelineStageFlags(vulkan_const.PipelineStageDrawIndirectBit|vulkan_const.PipelineStageVertexInputBit|vulkan_const.PipelineStageHostBit|vulkan_const.PipelineStageTransferBit), 0, 1, &c.barrier, 0, nil, 0, nil)
	if transfer {
		for _, f := range jobs {
			if f.chunk.resident == nil {
				continue
			}
			if f.chunk.pages != nil {
				c.pages.transfers.counts(f)
				continue
			}
			at := vk.DeviceSize(f.batch.CommandOffset(0)+1) * 4
			f.region = vk.BufferCopy{SrcOffset: at, DstOffset: at, Size: 20}
			vk.CmdCopyBuffer(cmd, vk.Buffer(f.chunk.resident.buffer.Handle), vk.Buffer(f.block.buffer.Handle), 1, &f.region)
		}
		c.pages.transfers.record(cmd)
		c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vulkan_const.AccessTransferWriteBit), DstAccessMask: vk.AccessFlags(vulkan_const.AccessHostReadBit | vulkan_const.AccessIndirectCommandReadBit)}
		vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit), vk.PipelineStageFlags(vulkan_const.PipelineStageHostBit|vulkan_const.PipelineStageDrawIndirectBit), 0, 1, &c.barrier, 0, nil, 0, nil)
	}
	clear(jobs)
}

func (v *staticInstanceView) destroy(ld *GPULogicalDevice) {
	if v.native != nil {
		v.native.Close()
		v.native = nil
	}
	for i := range v.chunks {
		ch := &v.chunks[i]
		if b := ch.cascades; b != nil {
			ld.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight, pool: b.pool, sets: b.sets})
		}
		ld.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight, pool: ch.pool, sets: ch.sets})
		if ch.pages != nil {
			ld.bufferTrash.device.static.pages.arena.retire(ch.output)
			ch.pages.src.release(ld)
		} else {
			ld.retireGeometryBlock(ch.resident)
		}
		for slot := range ch.frames {
			if b := ch.frames[slot].block; b != nil {
				if ch.pages != nil {
					ld.bufferTrash.device.static.pages.arena.retire(ch.frames[slot].header)
				} else {
					ld.retireGeometryBlock(b)
				}
				// A pending caster readback must not follow an unmapped stream.
				ch.frames[slot].batch.Words = nil
			}
		}
	}
	v.chunks = nil
}

// Reserve room for a 16-word material in addition to the matrix. Only the
// header and output stride differ between PBR and shadow draws. Unsupported
// layouts still go through the normal per-view packer.
const streamedRecordWords = 32

func copyStaticModels(dst []uint32, models []matrix.Mat4) {
	if unsafe.Sizeof(matrix.Mat4{}) == 64 {
		copy(dst, unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(models))), len(models)*16))
		return
	}
	for i := range models {
		for j, x := range models[i] {
			dst[i*16+j] = floatWord(x)
		}
	}
}

func (s *StaticInstances) packStaticSource() error {
	batches, err := s.index.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry {
		return scene_visibility.DrawGeometry{}
	}, streamedRecordWords)
	if err != nil {
		return err
	}
	start := 0
	for b := range batches {
		b.PackSourceTail(streamedRecordWords - 16)
		b.SplitStaticTail()
		n := int(b.PlacementCount())
		// BuildSpatiallyOrdered preserves a contiguous, identity remap.
		copyStaticModels(b.Records(), s.models[start:start+n])
		start += n
		s.packed = append(s.packed, scene_visibility.CellBatch{
			GroupsX: b.GroupsX, GroupsY: 1, Words: slices.Clone(b.Words[:b.InstanceOffset(0)]),
		})
	}
	return nil
}

func (v *staticInstanceView) init(g *GPUDevice, src *StaticInstances, stride int) error {
	g.static.init(g)
	return v.packBatches(src, stride, func(b scene_visibility.CellBatch, source []uint32) error {
		return v.addChunk(g, b, source)
	})
}

// Both graphics APIs consume the same packed cells, matrices and material
// template. Each backend decides how much of the input stays resident.
func (v *staticInstanceView) packBatches(src *StaticInstances, stride int, add func(scene_visibility.CellBatch, []uint32) error) error {
	if len(src.packed) > 0 && stride <= streamedRecordWords {
		for _, b := range src.packed {
			header := b.Words[1]
			source := b.Words[header:]
			b.Words = slices.Clone(b.Words[:header])
			if !v.split {
				b.Words[9], b.Words[10] = uint32(stride), uint32(stride-16)
			}
			if err := add(b, source); err != nil {
				return err
			}
		}
		return nil
	}
	batches, err := src.index.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry {
		return scene_visibility.DrawGeometry{IndexCount: src.drawIndexCount(src.mesh)}
	}, uint32(stride))
	if err != nil {
		return err
	}
	for b := range batches {
		b.PackSourceTail(uint32(stride - 16))
		if v.split {
			b.SplitStaticTail()
		}
		records := b.Records()
		for i, id := range b.PlacementIDs() {
			copyStaticModels(records[i*16:], src.models[id:id+1])
		}
		t := scene_visibility.CellBatch{GroupsX: b.GroupsX, GroupsY: 1, Words: slices.Clone(b.Words[:b.InstanceOffset(0)])}
		if err := add(t, nil); err != nil {
			return err
		}
	}
	return nil
}

func (v *staticInstanceView) addChunk(g *GPUDevice, b scene_visibility.CellBatch, source []uint32) error {
	v.chunks = append(v.chunks, staticInstanceChunk{template: b, source: source})
	ch := &v.chunks[len(v.chunks)-1]
	size := int(b.InstanceOffset(1)) * 4
	if g.static.shader != nil && uint64(size) <= uint64(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange) {
		var err error
		ch.sets, ch.pool, err = g.createDescriptorSet(g.static.shader.RenderId.descriptorSetLayout, 0)
		if err != nil {
			return err
		}
		if size >= 32<<10 && b.Words[1] <= 16384 {
			ch.resident = allocateGeometryBlock(g, size, staticStreamUsage|gpu_types.BufferUsageTransferDstBit|gpu_types.BufferUsageTransferSrcBit, gpu_types.MemoryPropertyDeviceLocalBit)
		}
	}
	return nil
}

const staticStreamUsage = gpu_types.BufferUsageStorageBufferBit | gpu_types.BufferUsageVertexBufferBit | gpu_types.BufferUsageIndirectBufferBit

func (ch *staticInstanceChunk) ensureFrame(g *GPUDevice, slot int, reference bool, commands int) error {
	if ch.pages != nil {
		return ch.ensurePages(g, slot)
	}
	f := &ch.frames[slot]
	b := ch.template
	size := int(b.InstanceOffset(1)) * 4
	// GPU-local chunks only read back the command counters.
	mappedSize := size + commands*int(unsafe.Sizeof(vk.DrawIndexedIndirectCommand{}))
	if ch.resident != nil && !reference && commands == 0 {
		mappedSize = int(b.Words[1]) * 4
		if ch.latest == nil {
			mappedSize = int(b.InstanceOffset(0)) * 4
		}
	}
	// Release the initial placement upload after this slot's first fence.
	// A settled GPU-local chunk needs only a header per swapchain slot.
	if f.block != nil && len(f.block.mapped) == mappedSize && cap(f.draws) == commands {
		return nil
	}
	f.chunk = ch
	next := newGeometryBlock(g, mappedSize, staticStreamUsage|gpu_types.BufferUsageTransferSrcBit|gpu_types.BufferUsageTransferDstBit)
	if next == nil {
		return fmt.Errorf("could not allocate %d-byte static instance buffer", mappedSize)
	}
	if f.block != nil {
		// This slot's fence has completed. Only the resident buffer can
		// still be in use by other slots.
		f.block.destroy(g)
		f.key = staticInstanceKey{}
	}
	f.block = next
	f.draws = nil
	if commands != 0 {
		if cap(ch.scratch) < commands {
			ch.scratch = make([]vk.DrawIndexedIndirectCommand, commands)
		}
		f.draws = unsafe.Slice((*vk.DrawIndexedIndirectCommand)(unsafe.Pointer(&next.mapped[size])), commands)[:0]
	}
	f.batch = scene_visibility.CellBatch{GroupsX: b.GroupsX, GroupsY: 1, Words: unsafe.Slice((*uint32)(unsafe.Pointer(&f.block.mapped[0])), min(size, mappedSize)/4)}
	copy(f.batch.Words, b.Words)
	if len(ch.source) > 0 {
		copy(f.batch.Words[b.Words[1]:], ch.source)
	}
	clear(f.batch.Words[b.CommandOffset(0) : b.RejectionOffset(0)+1])
	if ch.sets[slot].IsValid() {
		f.set = vk.DescriptorSet(ch.sets[slot].Handle)
		buf := f.block
		if ch.resident != nil {
			buf = ch.resident
		}
		info := bufferInfo(vk.Buffer(buf.buffer.Handle), vk.DeviceSize(size))
		write := prepareSetWriteBuffer(f.set, []vk.DescriptorBufferInfo{info}, 0, vulkan_const.DescriptorTypeStorageBuffer)
		vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &write, 0, nil)
	}
	return nil
}

// Each set belongs to a fenced slot. The no-history path still requires
// a valid descriptor, but the shader never reads it with zero dimensions.
func (f *staticInstanceFrame) bindDepth(g *GPUDevice, history *depthFrame) {
	block := f.block
	size := len(block.mapped)
	if history != nil {
		block, size = history.block, history.bytes
	}
	f.depth.bind(g, f.set, block.buffer, size)
}

// Slots are reused only after their fence. An unchanged view and material
// can draw the previous compacted instance stream without another dispatch.
func (f *staticInstanceFrame) update(key staticInstanceKey, tail []uint32) bool {
	b := &f.batch
	shared := b.SharedTail()
	// The same camera can see different occluders every frame. Always
	// reset the indirect and rejection counts for current-depth jobs.
	reuse := !key.late && key == f.key && slices.Equal(shared[:len(tail)], tail)
	if !key.direct && f.chunk != nil && f.chunk.resident != nil {
		last := f.chunk.latest
		reuse = reuse && last != nil && last.key == key && slices.Equal(last.batch.SharedTail()[:len(tail)], tail)
		if pages := f.chunk.pages; pages != nil {
			// Another slot may have rebuilt the resident output for a new
			// selection at the very same camera. The CPU count in this slot
			// must match before we can pass it on to a follower draw.
			reuse = reuse && f.pageVersion == pages.version
			f.pageVersion = pages.version
		}
	}
	if reuse {
		return false
	}
	f.key = key
	copy(shared, tail)
	clear(shared[len(tail):])
	b.PrepareDetail(0, key.frustum, key.detail)
	// The first sixteen words of the template are unused. The model comes
	// from each source record, only the material tail comes from this header.
	// scene_cells.comp reads alternate shadow planes or local camera bounds.
	at := b.Words[1] - b.Words[9]
	b.Words[at] = 0
	if key.twoStrips {
		b.Words[at] = 1
		for i, dot := range key.otherSides {
			b.Words[int(at)+1+i] = floatWord(dot)
		}
	} else if s := key.section; s != nil {
		// Mode 2 belongs to writeCasterHull. Mode 3 can only run without
		// depth history, so the first child can reuse the rejection counter.
		b.Words[at] = 3
		for i := range 3 {
			b.Words[int(at)+1+i] = floatWord(s.spatial.Center[i])
			b.Words[int(at)+4+i] = floatWord(s.spatial.Extent[i])
		}
		b.Words[at+7] = 0
		if s.firstIndex == 0 {
			b.Words[at+7] = 1
		}
	}
	b.Words[b.CommandOffset(0)] = key.indexCount
	return true
}

// On a graphics-only queue, use the same immutable spatial index and emit
// the same instance records directly into the fenced vertex stream.
func (f *staticInstanceFrame) compactCPU(src *StaticInstances, visible, other scene_visibility.Result, start uint32, stride int) {
	b := f.batch
	f.draws, f.clipped = f.draws[:0], 0
	dst := b.Words[b.InstanceOffset(0):]
	n := uint32(0)
	end := start + b.PlacementCount()
	// Merge ordered ranges. Casters spanning the corner appear in both
	// results and must be emitted only once into the fixed-size stream.
	a, z := visible.Ranges, other.Ranges
	for len(a)+len(z) != 0 {
		if len(a) == 0 || (len(z) != 0 && z[0].First < a[0].First) {
			a, z = z, a
		}
		span := a[0]
		a = a[1:]
		if span.First >= end {
			break
		}
		for j := max(start, span.First); j < min(end, span.First+span.Count); j++ {
			if !src.index.InBand(j, f.key.detail) {
				continue
			}
			id := src.index.PlacementIDs()[j]
			if f.key.ranged {
				f.appendRanges(src, src.models[id], n)
			}
			copyStaticModels(dst, src.models[id:id+1])
			copy(dst[16:], b.SharedTail())
			dst = dst[stride:]
			n++
		}
		start = max(start, span.First+span.Count)
	}
	b.Words[b.CommandOffset(0)+1] = n
	if len(f.draws) > 0 {
		copy(f.draws, f.chunk.scratch[:len(f.draws)])
	}
}

// Leave two pixels around every plane for temporal jitter. Distance to
// the farthest possible vertex bounds the size of a perspective pixel.
func (f *staticInstanceFrame) appendRanges(src *StaticInstances, model matrix.Mat4, instance uint32) {
	d := f.key.detail
	box := src.mesh.Bounds().Transform(model)
	far := box.Center.Subtract(d.Eye).Length() + box.Extent.Length()
	guard := 2 * max(1, far) / d.PixelScale
	first := len(f.draws)
	limit := first + cap(f.draws)/int(f.batch.PlacementCount())
	commands := src.ranges.appendVisible(f.chunk.scratch[:first:limit], model, f.key.frustum, instance, guard)
	f.draws = f.draws[:len(commands)]
	f.clipped += int(f.key.indexCount) / 3
	for _, cmd := range commands[first:] {
		f.clipped -= int(cmd.IndexCount) / 3
	}
}

// Reserve a bounded, disjoint command budget for each placement. If the
// device cannot support it, retain the regular whole-mesh draw.
func (s *StaticInstances) rangeCapacity(device *GPUPhysicalDevice) int {
	if s.ranges == nil || !device.Features.MultiDrawIndirect || !device.Features.DrawIndirectFirstInstance {
		return 0
	}
	n := len(s.models)
	limit := min(device.Properties.Limits.MaxDrawIndirectCount, 8192)
	return min(s.ranges.maxCommands(), int(limit)/n) * n
}

// Keep small groups in the first pass as occluders. The world-space boxes
// used by scene_cells must contain the actual vertices for every LOD.
const minDepthPlacements = 1024

func (group *DrawInstanceGroup) currentDepthCandidate() bool {
	src := group.static
	if src == nil || src.earlyDepth || len(src.models) < minDepthPlacements || !src.affine || src.ranges != nil ||
		src.mesh == nil || src.mesh != group.Mesh || src.mesh.dynamic ||
		!src.bounds.ContainsAABB(src.mesh.Bounds()) || group.shadowCaster {
		return false
	}
	return group.MaterialInstance.depthWritingPBR()
}

func (m *Material) depthWritingPBR() bool {
	if m == nil || m.renderPass == nil || m.renderPass.construction.Name != "opaque" ||
		m.Shader == nil || m.Shader.pipelineInfo == nil {
		return false
	}
	// Custom shaders may displace vertices or override fragment depth.
	s, p := &m.Shader.data, m.Shader.pipelineInfo
	compare := gpu_enums.CompareOpLess
	if m.renderPass.construction.reversedZ {
		compare = gpu_enums.CompareOpGreater
	}
	if !s.staticPBR() ||
		s.Geometry != "" || s.TessellationControl != "" || s.TessellationEvaluation != "" ||
		p.InputAssembly.Topology != gpu_enums.PrimitiveTopologyTriangleList ||
		p.Rasterization.PolygonMode != gpu_enums.PolygonModeFill || p.Rasterization.DepthBiasEnable ||
		p.Rasterization.DepthClampEnable || !p.DepthStencil.DepthTestEnable || !p.DepthStencil.DepthWriteEnable ||
		p.DepthStencil.DepthCompareOp != compare || p.DepthStencil.StencilTestEnable ||
		p.ColorBlend.LogicOpEnable {
		return false
	}
	for _, attachment := range p.ColorBlendAttachments {
		if attachment.BlendEnable {
			return false
		}
	}
	return true
}

// If any chunk needs CPU compaction, compact the entire group normally.
// The draw stays in its original position relative to the split.
func (v *staticInstanceView) canDefer(slot int) bool {
	for i := range v.chunks {
		if !v.chunks[i].sets[slot].IsValid() {
			return false
		}
	}
	return len(v.chunks) != 0
}

// Sections and detail bands share the same immutable spatial index. Cache
// its broad-phase test, including negative results, before per-band LOD and
// membership. Different proxy overhangs or clipping rules require a new test.
type staticCasterCut struct {
	light matrix.Mat4
	area  shadowUpdate
	pad   matrix.Float
	depth shadowDepthVolume
	hull  shadowHull
}

type staticCasterTest struct {
	index  *scene_visibility.Index
	cut    staticCasterCut
	frusta casterFrusta
	hull   shadowHull
	culled bool
}

func (t *staticCasterTest) resolve(index *scene_visibility.Index, cut staticCasterCut) {
	if t.index == index && t.cut == cut {
		return
	}
	t.index, t.cut = index, cut
	t.frusta.shadowFrusta(cut.light, cut.area)
	t.frusta.padShadowProxy(cut.light, cut.pad)
	cut.depth.clip(&t.frusta, cut.light, cut.pad)
	t.hull = cut.hull.world(cut.light, cut.pad)
	t.culled = cut.area.w > 0 && !index.IntersectsCells(t.frusta.frustum) &&
		(!t.frusta.twoStrips || !index.IntersectsCells(t.frusta.otherFrustum()))
}

// All static sections in this pass see the same camera and light snapshot.
// Resolve the view mode under its lock just once, even on a full redraw.
type staticPassInputs struct {
	projection geometryProjection
	light      int32
	reference  bool
	ready      bool
}

// A subdivision counts as one logical placement. Triangle and byte counters
// still use each child's actual indirect count. The fenced result may belong
// to a different visibility mode from the new selection.
func (stats *StaticInstanceStats) addPlacements(n, visible, rejected int, spatial bool) {
	stats.Placements += n
	stats.Visible += visible
	if spatial {
		stats.Visible += rejected
	} else {
		stats.Occluded += rejected
	}
}

func (g *GPUDevice) prepareStatic(group *DrawInstanceGroup, state *DrawInstanceViewState, view RenderViewFrame, lights LightsForRender, shader *Shader, depth *depthFrame, pass *staticPassInputs) bool {
	stride := int(state.instanceBuffer.size / 4)
	slot := g.Painter.currentFrame
	base := state.rawData.byteMapping[slot]
	if base == nil || stride < 16 || group.instanceSize < 64 || group.instanceSize > stride*4 || group.instanceSize%4 != 0 {
		return false
	}
	src := group.static
	// Reloads and view overrides can switch the vertex input layout.
	if !pass.ready {
		pass.projection = view.geometryProjection()
		pass.light = lights.directionalShadowLightIndex()
		pass.reference = view.Key() != nil && view.Key().GeometryView() == GeometryOriginal
		pass.ready = true
	}
	reference := pass.reference
	paged := src.pages != nil && !reference && stride <= streamedRecordWords
	var layout gpu_types.DescriptorSetLayout
	if paged {
		g.static.init(g)
		g.static.pages.init(g)
		layout = g.pagedLayout(shader)
	}
	compact := layout.IsValid()
	split := shader.RenderId.staticPipeline.IsValid() || compact
	if v := state.static; v != nil && (v.split != split || v.stride != stride || v.paged != paged || (paged && v.chunks[0].pages.compact != compact)) {
		v.destroy(&g.LogicalDevice)
		state.static = nil
	}
	if state.static == nil {
		v := &staticInstanceView{split: split, stride: stride, paged: paged}
		var err error
		if paged {
			if g.static.pages.shader == nil {
				err = fmt.Errorf("paged placement compute shader unavailable")
			} else {
				err = v.initPages(g, src, stride, group.MaterialInstance.renderPass.IsShadowPass(), layout)
			}
		} else {
			err = v.init(g, src, stride)
		}
		if err != nil {
			v.destroy(&g.LogicalDevice)
			slog.Error("Failed to create static instance stream", "error", err)
			return false
		}
		state.static = v
	}
	if split {
		stride = 16
	}
	p := &pass.projection
	key := staticInstanceKey{casterFrusta: p.casterFrusta, indexCount: src.drawIndexCount(group.Mesh)}
	if src.minPixels != 0 || src.maxPixels != 0 || src.ranges != nil {
		key.detail = scene_visibility.DetailBand{Eye: p.eye, PixelScale: p.pixelScale, MinPixels: src.minPixels, MaxPixels: src.maxPixels}
	}
	stats := &g.passes.geometry.Static
	state.geometry.culled = false
	var history *depthFrame
	if rp := group.MaterialInstance.renderPass; rp.IsShadowPass() {
		stats = nil
		if key.detail.PixelScale != 0 {
			key.detail.Eye = g.shadowDetailEye(p.eye)
			key.detail.PixelScale = src.shadowDetailScale(p.pixelScale)
		}
		key.frustum = geometry.Frustum{}
		if cascade, ok := shadowCascadeIndex(rp.construction.Name); ok {
			if light := pass.light; light >= 0 {
				m := lights.Lights[light].lightSpaceMatrix[cascade]
				// Skip a whole ordered field before dispatch when even its
				// largest placement falls below the far map's texel budget.
				if limit := view.Options.Lighting.MinRadius; limit > 0 && paged && src.affine && cascade > 0 && cascade == view.shadowCascadeCount()-1 {
					scale := shadowPixelScale(m)
					if src.index.MaxRadiusSquared()*scale*scale < limit*limit {
						state.geometry.culled = true
						return true
					}
				}
				area := g.passes.shadowUpdate
				cover := g.passes.shadowCoverage
				cropped := cover.w > 0 && src.pages != nil && src.affine
				if cropped {
					area = cover
				}
				var local staticCasterTest
				test := &local
				if paged {
					test = &state.static.chunks[0].pages.src.caster
				}
				cut := staticCasterCut{light: m, area: area}
				if area.w != 0 && src.pages != nil && src.affine {
					cut.pad = src.shadowPadding()
					if g.passes.shadowDepth.end > 0 && shader.clipsShadowDepth() {
						cut.depth = g.passes.shadowDepth
						if cropped && compact {
							cut.hull = g.passes.shadowCache[cascade].hull
						}
					}
				}
				test.resolve(src.index, cut)
				key.casterFrusta, key.hull = test.frusta, test.hull
				// Repairs and receiver crops can miss an entire prototype.
				// Keep its last fenced stream and skip dispatch and draw.
				if test.culled {
					state.geometry.culled = true
					return true
				}
			}
		}
	} else if g.static.hiz && !reference && rp.construction.depthPyramid {
		if g.static.current {
			if depth != nil && depth.key.view == view.Key() && state.static.canDefer(slot) {
				history, key.late = depth, true
			}
		} else {
			history = g.depthHistory(view)
		}
	}
	commands := 0
	if stats != nil && !reference && (!g.static.hiz || g.static.current) && p.pixelScale > 0 && len(state.static.chunks) == 1 {
		commands = src.rangeCapacity(&g.PhysicalDevice)
	}
	key.ranged = commands > 0
	if src.spatial != nil && src.earlyDepth && stats != nil && compact && history == nil && key.detail.PixelScale > 0 &&
		group.MaterialInstance.depthWritingPBR() {
		key.section = src
	}
	share := compact && key.section == nil && !g.static.pages.disableSharing
	key.depth = staticHistory(history)
	tail := unsafe.Slice((*uint32)(base), group.instanceSize/4)[16:]
	var first uint32
	var result, other scene_visibility.Result
	for i := range state.static.chunks {
		ch := &state.static.chunks[i]
		if ch.pages != nil {
			ch.inactive = ch.pages.list.count == 0
			if ch.inactive {
				continue
			}
		}
		f := &ch.frames[slot]
		// A changed leaf list can clear the key before we read the old counts.
		wasSpatial := f.key.section != nil
		f.beginSelection()
		var shared staticVisibility
		var err error
		if share {
			shared = g.static.visibility.lookup(ch, history, key)
		}
		if shared.frame != nil {
			err = ch.ensurePageHeader(g, slot)
		} else {
			err = ch.ensureFrame(g, slot, reference, commands)
		}
		if err != nil {
			slog.Error("Failed to allocate static instance stream", "error", err)
			return false
		}
		if shared.frame != nil && stats == nil {
			// Shadow feedback is tracked on the leader alone. The private
			// material still belongs to this section's fenced frame slot.
			f.followCaster(shared, key, tail)
			if shared.dispatched {
				g.static.pages.stats.SharedDispatches++
				if f.commandFrame() != f {
					g.static.pages.stats.ShadowSharedCommands++
				}
			}
			continue
		}
		b := &f.batch
		if shared.frame != nil {
			b.Words[6] = shared.frame.batch.PlacementCount()
		}
		n := b.PlacementCount()
		key.direct = reference || f.set == 0 || key.ranged
		if stats != nil {
			visible := int(b.Words[b.CommandOffset(0)+1])
			if src.firstIndex == 0 {
				stats.addPlacements(int(n), visible, int(b.Words[b.RejectionOffset(0)]), wasSpatial)
			}
			if shader := group.MaterialInstance.Shader; shader != nil && shader.pipelineInfo != nil &&
				shader.pipelineInfo.InputAssembly.Topology == gpu_enums.PrimitiveTopologyTriangleList {
				triangles := visible * int(key.indexCount/3)
				if key.ranged {
					triangles -= f.clipped
				}
				stats.Triangles += triangles
				if shader.data.Fragment == "pbr_masked.frag.spv" {
					stats.MaskedTriangles += triangles
					stats.MaskedInstances += visible
				}
			}
			if !compact {
				stats.InstanceBytes += visible * stride * 4
			} else if shared.frame == nil {
				stats.InstanceBytes += visible * 4
			}
			if key.ranged {
				if len(f.draws) > 0 {
					stats.IndirectDraws++
				}
				stats.Subranges += len(f.draws)
				stats.ClippedTriangles += f.clipped
			} else if !key.direct {
				stats.IndirectDraws++
			} else {
				stats.DirectDraws++
			}
		}
		compactTail := tail
		if split {
			// The separate material binding can change without invalidating
			// the compacted model stream or scheduling another dispatch.
			b.WriteStaticTail(tail)
			compactTail = nil
		}
		if shared.frame != nil {
			f.follow(shared, key)
			f.cachedCaster = false
			if shared.dispatched {
				g.static.pages.stats.SharedDispatches++
			}
			continue
		}
		update := f.update(key, compactTail)
		f.cachedCaster = compact && stats == nil && !update
		if share && !key.direct {
			g.static.visibility.remember(f, history, update)
		}
		if update {
			if !key.direct {
				if compact {
					g.static.pages.stats.VisibilityDispatches++
				}
				if g.static.hiz {
					f.bindDepth(g, history)
				}
				if key.late {
					g.static.late = append(g.static.late, f)
				} else {
					g.static.jobs = append(g.static.jobs, f)
				}
				if stats != nil {
					stats.Dispatches++
				} else {
					g.passes.geometry.ShadowStaticDispatches++
					g.static.shadows[slot].track(view.Key(), f, g.passes.shadowUpdate.w > 0)
				}
			} else {
				if state.static.cpu == nil {
					state.static.cpu = src.index.NewView()
					if rp := group.MaterialInstance.renderPass; rp.IsShadowPass() {
						state.static.other = src.index.NewView()
					}
				}
				if result.Ranges == nil {
					result = state.static.cpu.Cull(key.frustum)
					if key.twoStrips {
						other = state.static.other.Cull(key.otherFrustum())
					}
				}
				f.compactCPU(src, result, other, first, stride)
			}
		}
		first += n
	}
	return true
}
