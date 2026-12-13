package rendering

import (
	"fmt"
	"log/slog"
	"slices"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/scene_visibility"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

type staticInstanceChunk struct {
	pool   gpu_types.DescriptorPool
	sets   [maxFramesInFlight]gpu_types.DescriptorSet
	frames [maxFramesInFlight]staticInstanceFrame
}

type staticInstanceFrame struct {
	batch scene_visibility.CellBatch
	block *geometryBlock
	set   vk.DescriptorSet
	key   staticInstanceKey
}

type staticInstanceCompute struct {
	tried   bool
	shader  *Shader
	jobs    []*staticInstanceFrame
	barrier vk.MemoryBarrier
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
	const path = "scene_cells.comp.spv"
	if !db.Exists(path) {
		return
	}
	shader := NewShader(ShaderDataCompiled{Name: "Static instance visibility", Compute: path, LayoutGroups: []ShaderLayoutGroup{
		{Type: "Compute", Layouts: []ShaderLayout{{Binding: 0, Type: "StorageBuffer", Count: 1, Source: "buffer"}}},
	}})
	if g.CreateShader(shader, db) == nil {
		c.shader = shader
	}
}

func (c *staticInstanceCompute) record(cmd vk.CommandBuffer) {
	if len(c.jobs) == 0 {
		return
	}
	id := &c.shader.RenderId
	vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	for _, f := range c.jobs {
		vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointCompute, vk.PipelineLayout(id.pipelineLayout.Handle), 0, 1, &f.set, 0, nil)
		vk.CmdDispatch(cmd, f.batch.GroupsX, 1, 1)
	}
	clear(c.jobs)
	c.jobs = c.jobs[:0]
	c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vulkan_const.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(vulkan_const.AccessIndirectCommandReadBit | vulkan_const.AccessVertexAttributeReadBit | vulkan_const.AccessHostReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit), vk.PipelineStageFlags(vulkan_const.PipelineStageDrawIndirectBit|vulkan_const.PipelineStageVertexInputBit|vulkan_const.PipelineStageHostBit), 0, 1, &c.barrier, 0, nil, 0, nil)
}

func (v *staticInstanceView) destroy(ld *GPULogicalDevice) {
	for i := range v.chunks {
		ch := &v.chunks[i]
		trash := bufferTrash{delay: maxFramesInFlight, pool: ch.pool, sets: ch.sets}
		for slot := range ch.frames {
			if b := ch.frames[slot].block; b != nil {
				ld.bufferTrash.device.UnmapMemory(b.memory)
				trash.buffers[slot], trash.memories[slot] = b.buffer, b.memory
			}
		}
		ld.bufferTrash.Add(trash)
	}
	v.chunks = nil
}

func (v *staticInstanceView) init(g *GPUDevice, src *StaticInstances, stride int) error {
	g.static.init(g)
	batches, err := src.index.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry {
		return scene_visibility.DrawGeometry{IndexCount: src.mesh.MeshId.indexCount}
	}, uint32(stride))
	if err != nil {
		return err
	}
	for b := range batches {
		b.SetSharedTail(uint32(stride - 16))
		records := b.Records()
		for i, id := range b.PlacementIDs() {
			copy(records[i*stride:], unsafe.Slice((*uint32)(unsafe.Pointer(&src.models[id])), 16))
		}
		v.chunks = append(v.chunks, staticInstanceChunk{})
		ch := &v.chunks[len(v.chunks)-1]
		size := len(b.Words) * 4
		if g.static.shader != nil && uint64(size) <= uint64(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange) {
			ch.sets, ch.pool, err = g.createDescriptorSet(g.static.shader.RenderId.descriptorSetLayout, 0)
			if err != nil {
				return err
			}
		}
		for slot := range ch.frames {
			f := &ch.frames[slot]
			f.block = newGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageVertexBufferBit|gpu_types.BufferUsageIndirectBufferBit)
			if f.block == nil {
				return fmt.Errorf("could not allocate %d-byte static instance buffer", size)
			}
			f.batch = scene_visibility.CellBatch{GroupsX: b.GroupsX, GroupsY: 1, Words: unsafe.Slice((*uint32)(unsafe.Pointer(&f.block.mapped[0])), len(b.Words))}
			copy(f.batch.Words, b.Words)
			if ch.sets[slot].IsValid() {
				f.set = vk.DescriptorSet(ch.sets[slot].Handle)
				info := bufferInfo(vk.Buffer(f.block.buffer.Handle), vk.DeviceSize(size))
				write := prepareSetWriteBuffer(f.set, []vk.DescriptorBufferInfo{info}, 0, vulkan_const.DescriptorTypeStorageBuffer)
				vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &write, 0, nil)
			}
		}
	}
	return nil
}

// Slots are reused only after their fence. An unchanged view and material
// can draw the previous compacted instance stream without another dispatch.
func (f *staticInstanceFrame) update(key staticInstanceKey, tail []uint32) bool {
	b := &f.batch
	shared := b.SharedTail()
	if key == f.key && slices.Equal(shared[:len(tail)], tail) {
		return false
	}
	f.key = key
	copy(shared, tail)
	clear(shared[len(tail):])
	b.Prepare(0, key.frustum)
	b.Words[b.CommandOffset(0)] = key.indexCount
	return true
}

// On a graphics-only queue, use the same immutable spatial index and emit
// the same instance records directly into the fenced vertex stream.
func (f *staticInstanceFrame) compactCPU(src *StaticInstances, visible scene_visibility.Result, start uint32, stride int) {
	b := f.batch
	dst := b.Words[b.InstanceOffset(0):]
	n := uint32(0)
	end := start + uint32(len(b.PlacementIDs()))
	for _, span := range visible.Ranges {
		if span.First >= end {
			break
		}
		for j := max(start, span.First); j < min(end, span.First+span.Count); j++ {
			id := src.index.PlacementIDs()[j]
			copy(dst, unsafe.Slice((*uint32)(unsafe.Pointer(&src.models[id])), 16))
			copy(dst[16:], b.SharedTail())
			dst = dst[stride:]
			n++
		}
	}
	b.Words[b.CommandOffset(0)+1] = n
}

func (g *GPUDevice) prepareStatic(group *DrawInstanceGroup, state *DrawInstanceViewState, view RenderViewFrame, lights LightsForRender) bool {
	stride := int(state.instanceBuffer.size / 4)
	slot := g.Painter.currentFrame
	base := state.rawData.byteMapping[slot]
	if base == nil || stride < 16 || group.instanceSize < 64 || group.instanceSize > stride*4 || group.instanceSize%4 != 0 {
		return false
	}
	src := group.static
	if state.static == nil {
		v := &staticInstanceView{}
		if err := v.init(g, src, stride); err != nil {
			v.destroy(&g.LogicalDevice)
			slog.Error("Failed to create static instance stream", "error", err)
			return false
		}
		state.static = v
	}
	key := staticInstanceKey{frustum: view.geometryProjection().frustum, indexCount: group.Mesh.MeshId.indexCount}
	reference := view.Key() != nil && view.Key().GeometryView() == GeometryOriginal
	stats := &g.passes.geometry.Static
	if rp := group.MaterialInstance.renderPass; rp.IsShadowPass() {
		stats = nil
		key.frustum = geometry.Frustum{}
		if cascade, ok := shadowCascadeIndex(rp.construction.Name); ok {
			if light := lights.directionalShadowLightIndex(); light >= 0 {
				key.frustum.ExtractPlanes(lights.Lights[light].lightSpaceMatrix[cascade])
			}
		}
	}
	tail := unsafe.Slice((*uint32)(base), group.instanceSize/4)[16:]
	var first uint32
	var result scene_visibility.Result
	for i := range state.static.chunks {
		f := &state.static.chunks[i].frames[slot]
		b := &f.batch
		n := uint32(len(b.PlacementIDs()))
		key.direct = reference || f.set == nil
		if stats != nil {
			stats.Placements += int(n)
			stats.Visible += int(b.Words[b.CommandOffset(0)+1])
			if !key.direct {
				stats.IndirectDraws++
			} else {
				stats.DirectDraws++
			}
		}
		if f.update(key, tail) {
			if !key.direct {
				g.static.jobs = append(g.static.jobs, f)
				if stats != nil {
					stats.Dispatches++
				}
			} else {
				if state.static.cpu == nil {
					state.static.cpu = src.index.NewView()
				}
				if result.Ranges == nil {
					result = state.static.cpu.Cull(key.frustum)
				}
				f.compactCPU(src, result, first, stride)
			}
		}
		first += n
	}
	return true
}
