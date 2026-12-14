package rendering

import (
	"log/slog"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Volumetrics share ping-pong storage and synchronization with the other
// low-resolution post effects. The first two words per pixel are sunlight
// scattering and linear eye depth, independent of bloom and camera exposure.
type shaftGPU struct {
	sets [maxFramesInFlight]gpu_types.DescriptorSet
	pool gpu_types.DescriptorPool
	last *geometryBlock
	sun  matrix.Vec3
	push struct {
		previous     matrix.Mat4
		valid, phase uint32
	}
	set     vk.DescriptorSet
	images  [4]vk.DescriptorImageInfo
	buffers [3]vk.DescriptorBufferInfo
	writes  [4]vk.WriteDescriptorSet
	barrier vk.MemoryBarrier
}

const shaftPushBytes = 72

func (g *GPUDevice) releaseShafts(state *globalUniformBufferSet, deferFree bool) {
	s := state.lights.atmosphere.shafts
	if s == nil {
		return
	}
	if s.pool.IsValid() {
		if deferFree {
			g.LogicalDevice.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight + 1, pool: s.pool, sets: s.sets})
		} else {
			gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(s.pool, validDescriptorSets(s.sets))
		}
	}
	state.lights.atmosphere.shafts = nil
}

func (g *GPUDevice) shaftPipeline(c *atmosphereCache) *shaftGPU {
	if g.shaftsShader == nil {
		db := g.Painter.caches.AssetDatabase()
		shader := NewShader(ShaderDataCompiled{Name: "Volumetric sunlight", Compute: "atmosphere.comp.spv", LayoutGroups: []ShaderLayoutGroup{
			{Type: "Compute", Layouts: []ShaderLayout{
				{Binding: 0, Count: 1, Type: "UniformBufferObject", Source: "uniform"},
				{Binding: 1, Count: 4, Type: "sampler2D"},
				{Binding: 2, Count: 1, Type: "StorageBuffer", Source: "buffer"},
				{Binding: 3, Count: 1, Type: "StorageBuffer", Source: "buffer"},
			}},
		}})
		shader.pipelineInfo = &ShaderPipelineDataCompiled{PushConstant: ShaderPipelinePushConstantCompiled{Size: shaftPushBytes, StageFlags: gpu_enums.ShaderStageComputeBit}}
		if err := g.CreateShader(shader, db); err != nil {
			slog.Error("volumetric sunlight compute", "error", err)
			g.destroyShaderHandleImpl(shader.RenderId)
			return nil
		}
		g.shaftsShader = shader
	}
	if c.shafts == nil {
		sets, pool, err := g.createDescriptorSet(g.shaftsShader.RenderId.descriptorSetLayout, 0)
		if err != nil {
			slog.Error("volumetric sunlight descriptors", "error", err)
			return nil
		}
		c.shafts = &shaftGPU{sets: sets, pool: pool}
	}
	return c.shafts
}

func (g *GPUDevice) recordShafts(cmd vk.CommandBuffer, state *globalUniformBufferSet, pos *Texture, current, previous *geometryBlock, historyValid bool) {
	frame := g.Painter.currentFrame
	ubo := (*GlobalShaderData)(state.mapped[frame])
	c := &state.lights.atmosphere
	if !c.active || ubo.Atmosphere.Controls[0] <= 0 || ubo.Atmosphere.Controls[1] <= 0 ||
		ubo.SceneSunRadiance[3] <= 0 || ubo.CascadeCount <= 0 || ubo.SceneSun[1] < 0 ||
		ubo.CameraPosition[3] != 0 || pos == nil || pos.Key != "opaque.position" ||
		pos.Width != int(ubo.ScreenSize[0]) || pos.Height != int(ubo.ScreenSize[1]) {
		return
	}
	for i := range min(int(ubo.CascadeCount), MaxCascades) {
		if !c.shadows[i].IsValid() {
			return
		}
	}
	s := g.shaftPipeline(c)
	if s == nil || !s.sets[frame].IsValid() {
		return
	}
	defer g.beginGPUTiming(cmd, "volumetric sunlight").end()
	s.set = vk.DescriptorSet(s.sets[frame].Handle)
	s.images[0] = imageInfoVk(vk.ImageView(pos.View.Handle), vk.Sampler(pos.Sampler.Handle))
	for i := range MaxCascades {
		tex := &c.shadows[min(i, int(ubo.CascadeCount)-1)]
		s.images[i+1] = imageInfoVk(vk.ImageView(tex.View.Handle), vk.Sampler(tex.Sampler.Handle))
	}
	s.buffers[0] = bufferInfo(vk.Buffer(state.buffers[frame].Handle), vk.DeviceSize(unsafe.Sizeof(GlobalShaderData{})))
	s.writes[0] = prepareSetWriteBuffer(s.set, s.buffers[0:1], 0, vc.DescriptorTypeUniformBuffer)
	s.writes[1] = prepareSetWriteImage(s.set, s.images[:], 1, false)
	w, h := (pos.Width+3)/4, (pos.Height+3)/4
	for i, b := range [2]*geometryBlock{previous, current} {
		s.buffers[i+1] = bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(w*h*8))
		s.writes[i+2] = prepareSetWriteBuffer(s.set, s.buffers[i+1:i+2], uint32(i+2), vc.DescriptorTypeStorageBuffer)
	}
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 4, &s.writes[0], 0, nil)
	// Include writes to cached depth pages, including the transfer path
	// of a scrolling cascade, and previous compute reads before slot reuse.
	s.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessMemoryWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit | vc.AccessShaderWriteBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageAllCommandsBit), vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), 0, 1, &s.barrier, 0, nil, 0, nil)
	s.push.valid = 0
	if historyValid && s.last == previous && s.sun.Dot(c.sky.SunDirection) > .999 {
		s.push.valid = 1
	} else {
		s.push.phase = 0
	}
	id := &g.shaftsShader.RenderId
	layout := vk.PipelineLayout(id.pipelineLayout.Handle)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &s.set, 0, nil)
	vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, shaftPushBytes, unsafe.Pointer(&s.push))
	vk.CmdDispatch(cmd, uint32((w+7)/8), uint32((h+7)/8), 1)
	s.push.previous = matrix.Mat4Multiply(ubo.View, ubo.Projection)
	s.push.phase = (s.push.phase + 1) % 16
	s.sun, s.last = c.sky.SunDirection, current
	ubo.Post.Runtime[3] = 1
}
