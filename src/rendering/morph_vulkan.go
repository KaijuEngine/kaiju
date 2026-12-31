// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
	"unsafe"
)

const morphShader = "morph.comp.spv"

type morphPush struct{ Count, Stride, Targets, Attributes uint32 }
type morphGPU struct {
	buffer  gpu_types.Buffer
	memory  gpu_types.DeviceMemory
	sets    [maxFramesInFlight]gpu_types.DescriptorSet
	pool    gpu_types.DescriptorPool
	weights []float32
	push    morphPush
}

func (m *morphGPU) destroy(g *GPUDevice) {
	if m == nil {
		return
	}
	if m.pool.IsValid() {
		gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(m.pool, validDescriptorSets(m.sets))
	}
	if m.buffer.IsValid() {
		g.DestroyBuffer(m.buffer)
		g.LogicalDevice.dbg.remove(m.buffer.Handle)
	}
	if m.memory.IsValid() {
		g.FreeMemory(m.memory)
		g.LogicalDevice.dbg.remove(m.memory.Handle)
	}
}

// The prefix is updated with vkCmdUpdateBuffer. Base and delta blocks
// remain resident. The vertex buffer doubles as the compute destination.
func (src *morphSource) pack(dst []float32) uint32 {
	clear(dst)
	dst = dst[len(src.targets):]
	put := func(off int, v matrix.Vec3) {
		for j, x := range v {
			dst[off+j] = float32(x)
		}
	}
	for i, v := range src.base {
		put(i*9, v.Position)
		put(i*9+3, v.Normal)
		put(i*9+6, v.Tangent.AsVec3())
	}
	var mask uint32
	for _, t := range src.targets {
		dst = dst[len(src.base)*9:]
		for k, deltas := range [][]matrix.Vec3{t.Positions, t.Normals, t.Tangents} {
			if len(deltas) > 0 {
				mask |= 1 << k
			}
			for i, v := range deltas {
				put(i*9+3*k, v)
			}
		}
	}
	return mask
}

func (g *GPUDevice) createMorphGPU(mesh *Mesh) *morphGPU {
	src := mesh.character.source
	// The resident compute layout contains only position, normal and
	// tangent blocks. Use the complete CPU blend for meshes morphing UVs.
	for _, target := range src.targets {
		if target.UV0 != nil || target.UV1 != nil {
			return nil
		}
	}
	n, t := len(src.base), len(src.targets)
	size := uint64(4) * (uint64(t) + 9*uint64(n)*uint64(t+1))
	limits := g.PhysicalDevice.Properties.Limits
	if g.Painter.caches == nil || !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute || n == 0 || t == 0 || t > 16384 ||
		size > uint64(limits.MaxStorageBufferRange) || uint64(n*geometryStride) > uint64(limits.MaxStorageBufferRange) || uint32((n-1)/64) >= limits.MaxComputeWorkGroupCount[0] {
		return nil
	}
	q := &g.deformUploads
	if q.morphShader == nil {
		db := g.Painter.caches.AssetDatabase()
		if !db.Exists(morphShader) {
			return nil
		}
		shader := newBuiltinComputeShader(morphShader)
		if err := g.CreateShader(shader, db); err != nil {
			g.releaseShaderHandle(shader.RenderId)
			return nil
		}
		q.morphShader = shader
	}
	m := &morphGPU{weights: make([]float32, t)}
	var err error
	m.buffer, m.memory, err = g.CreateBuffer(uintptr(size), gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageTransferDstBit, gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		return nil
	}
	var ptr unsafe.Pointer
	if err = g.MapMemory(m.memory, 0, uintptr(size), 0, &ptr); err != nil {
		m.destroy(g)
		return nil
	}
	mask := src.pack(unsafe.Slice((*float32)(ptr), int(size/4)))
	g.UnmapMemory(m.memory)
	m.push = morphPush{uint32(n), uint32(geometryStride / 4), uint32(t), mask}
	m.sets, m.pool, err = g.createDescriptorSet(q.morphShader.RenderId.descriptorSetLayout, 0)
	if err != nil {
		m.destroy(g)
		return nil
	}
	for binding, buffer := range []gpu_types.Buffer{m.buffer, mesh.MeshId.vertexBuffer} {
		info := []vk.DescriptorBufferInfo{{Buffer: vk.Buffer(buffer.Handle), Range: vk.DeviceSize(vc.WholeSize)}}
		write := prepareSetWriteBuffer(vk.DescriptorSet(m.sets[0].Handle), info, uint32(binding), vc.DescriptorTypeStorageBuffer)
		vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &write, 0, nil)
	}
	return m
}

func (m *morphGPU) record(cmd vk.CommandBuffer, shader *Shader, mesh *Mesh) {
	weights := mesh.morph.weights
	// Low bits select attributes to restore. High bits select attributes
	// needing normalization for the current set of active targets.
	m.push.Attributes &= 7
	for i, w := range weights {
		m.weights[i] = float32(w)
		if w != 0 {
			t := &mesh.character.source.targets[i]
			if t.Normals != nil {
				m.push.Attributes |= 2 << 3
			}
			if t.Tangents != nil {
				m.push.Attributes |= 4 << 3
			}
		}
	}
	vk.CmdUpdateBuffer(cmd, vk.Buffer(m.buffer.Handle), 0, vk.DeviceSize(len(weights)*4), (*uint32)(unsafe.Pointer(&m.weights[0])))
	barrier := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessTransferWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageTransferBit), vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), 0, 1, &barrier, 0, nil, 0, nil)
	id := &shader.RenderId
	layout := vk.PipelineLayout(id.pipelineLayout.Handle)
	set := vk.DescriptorSet(m.sets[0].Handle)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &set, 0, nil)
	vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, uint32(unsafe.Sizeof(m.push)), unsafe.Pointer(&m.push))
	vk.CmdDispatch(cmd, (m.push.Count-1)/64+1, 1, 1)
}

// Track only positions for motion vectors. Advanced ray backends also
// retain CPU geometry for acceleration structure rebuilds.
func (g *GPUDevice) morphComplete(mesh *Mesh) {
	src := mesh.character.source
	if g.rays != nil && mesh.rayData != nil {
		verts, _ := BlendMorphs(src.base, src.targets, mesh.morph.weights)
		g.vertexUploadComplete(mesh, verts)
		return
	}
	mesh.geometryRevision++
	if mesh.trackDeformation {
		if len(mesh.deformPositions) != len(src.base) {
			mesh.deformPositions = make([]matrix.Vec3, len(src.base))
		}
		for i, v := range src.base {
			mesh.deformPositions[i] = v.Position
		}
		for j, w := range mesh.morph.weights {
			if w == 0 {
				continue
			}
			for i, d := range src.targets[j].Positions {
				mesh.deformPositions[i].AddAssign(d.Scale(w))
			}
		}
	}
}
