package rendering

import (
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

type shaderMotionDescriptors struct {
	layout []DescriptorSetLayoutStructureType
	sets   [maxFramesInFlight]gpu_types.DescriptorSet
	pool   gpu_types.DescriptorPool
}

type shaderMotionGPU struct {
	slots       [maxFramesInFlight]*geometryBlock
	descriptors []shaderMotionDescriptors
	writes      descriptorBatch
}

// The same motion image can contain multiple programs with different
// sampled textures. Use a separate descriptor set per batch and frame slot.
func (t *gpuTemporal) prepareShaderMotion(g *GPUDevice, view RenderViewFrame, pass *RenderPass) *RenderPass {
	m, gpu := &t.rigid.custom, &t.custom
	size := m.uploadSize(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)
	if size == 0 {
		return nil
	}
	block := g.motionUpload(&gpu.slots, size, gpu_types.BufferUsageStorageBufferBit)
	if block == nil {
		return nil
	}
	m.pack(block.mapped[:size], t.push.previous)
	frame := g.Painter.currentFrame
	global, err := g.globalUniformBuffer(view.Key(), frame, false)
	if err != nil {
		return nil
	}
	gpu.writes.reset()
	for i, batch := range m.batches {
		mat := batch.material
		r := mat.renderPass
		if r == nil || !r.Buffer.IsValid() || len(r.textures) == 0 || (pass != nil && pass != r) {
			return nil
		}
		pass = r
		shader := mat.Shader
		if !shader.RenderId.graphicsPipeline.IsValid() {
			g.Painter.caches.ShaderCache().CreatePending()
			if !shader.RenderId.graphicsPipeline.IsValid() {
				return nil
			}
		}
		if i == len(gpu.descriptors) {
			gpu.descriptors = append(gpu.descriptors, shaderMotionDescriptors{})
		}
		d := &gpu.descriptors[i]
		layout := shader.DriverData.DescriptorSetLayoutStructure.Types
		if !d.sets[frame].IsValid() || !slices.Equal(layout, d.layout) {
			sets, pool, err := g.createDescriptorSet(shader.RenderId.descriptorSetLayout, 0)
			if err != nil {
				return nil
			}
			if d.pool.IsValid() {
				g.LogicalDevice.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight + 1, pool: d.pool, sets: d.sets})
			}
			d.sets, d.pool, d.layout = sets, pool, slices.Clone(layout)
		}
		set := vk.DescriptorSet(d.sets[frame].Handle)
		gpu.writes.addBuffer(set, 0, vc.DescriptorTypeUniformBuffer, bufferInfo(vk.Buffer(global.Handle), vk.DeviceSize(unsafe.Sizeof(GlobalShaderData{}))))
		gpu.writes.addBuffer(set, jointBinding, vc.DescriptorTypeStorageBuffer, bufferInfo(vk.Buffer(block.buffer.Handle), vk.DeviceSize(size)))
		if len(batch.images) != 0 {
			images := gpu.writes.addImages(set, 1, vc.DescriptorTypeCombinedImageSampler, len(batch.images))
			for j, src := range batch.images {
				images[j] = vk.DescriptorImageInfo{Sampler: vk.Sampler(src.Sampler.Handle), ImageView: vk.ImageView(src.ImageView.Handle), ImageLayout: vc.ImageLayout(src.ImageLayout)}
			}
		}
	}
	gpu.writes.submit(vk.Device(g.LogicalDevice.Handle))
	return pass
}

func (t *gpuTemporal) drawShaderMotion(cmd vk.CommandBuffer, frame int) {
	for i, batch := range t.rigid.custom.batches {
		id := &batch.material.Shader.RenderId
		set := vk.DescriptorSet(t.custom.descriptors[i].sets[frame].Handle)
		vk.CmdBindPipeline(cmd, vc.PipelineBindPointGraphics, vk.Pipeline(id.graphicsPipeline.Handle))
		vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointGraphics, vk.PipelineLayout(id.pipelineLayout.Handle), 0, 1, &set, 0, nil)
		mesh := &batch.mesh.MeshId
		buffer, offset := vk.Buffer(mesh.vertexBuffer.Handle), vk.DeviceSize(0)
		vk.CmdBindVertexBuffers(cmd, 0, 1, &buffer, &offset)
		vk.CmdBindIndexBuffer(cmd, vk.Buffer(mesh.indexBuffer.Handle), 0, vc.IndexTypeUint32)
		vk.CmdDrawIndexed(cmd, mesh.indexCount, uint32(batch.count), 0, 0, uint32(batch.first))
	}
}
