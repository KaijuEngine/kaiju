package rendering

import (
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Histories advance in graphics queue submission order, independently of
// the swapchain image index and the number of frames in flight.
type gpuTemporal struct {
	tried, active, recorded, ready bool
	shader                         *Shader
	reconstruct                    *Shader
	triedReconstruct, scaled       bool
	inputWidth, inputHeight        int
	controller                     temporalController
	motion                         temporalMotion
	pool                           gpu_types.DescriptorPool
	sets                           [maxFramesInFlight]gpu_types.DescriptorSet
	history                        [2]*geometryBlock
	width, height, dst, phase      int
	key                            temporalKey
	camera                         matrix.Mat4
	next                           matrix.Mat4
	push                           temporalPush
	set                            vk.DescriptorSet
	images                         [2]vk.DescriptorImageInfo
	buffers                        [2]vk.DescriptorBufferInfo
	writes                         [3]vk.WriteDescriptorSet
	barrier                        vk.MemoryBarrier
	imageBarrier                   vk.ImageMemoryBarrier
	region                         vk.BufferImageCopy
}

type temporalKey struct {
	view       *RenderView
	revision   uint64
	mask       RenderLayerMask
	projection matrix.Mat4
	sky        SkyEnvironment
	clustered  bool
}

type temporalPush struct {
	previous         matrix.Mat4
	depth            matrix.Vec4
	valid            uint32
	jitterX, jitterY float32
	width, height    uint32
	motionCount      uint32
}

const temporalPushBytes = 84
const reconstructionPushBytes = 104
const temporalMotionBytes = TemporalMotionSlots * 64

func createTemporalShader(g *GPUDevice, path string, size uint32) *Shader {
	if !g.Painter.caches.AssetDatabase().Exists(path) {
		return nil
	}
	shader := NewShader(ShaderDataCompiled{Name: "Temporal AA", Compute: path, LayoutGroups: []ShaderLayoutGroup{
		{Type: "Compute", Layouts: []ShaderLayout{
			{Binding: 0, Count: 2, Type: "sampler2D"},
			{Binding: 1, Count: 1, Type: "StorageBuffer", Source: "buffer"},
			{Binding: 2, Count: 1, Type: "StorageBuffer", Source: "buffer"},
		}},
	}})
	shader.pipelineInfo = &ShaderPipelineDataCompiled{PushConstant: ShaderPipelinePushConstantCompiled{Size: size, StageFlags: gpu_enums.ShaderStageComputeBit}}
	if g.CreateShader(shader, g.Painter.caches.AssetDatabase()) != nil {
		g.destroyShaderHandleImpl(shader.RenderId)
		return nil
	}
	return shader
}

func (t *gpuTemporal) init(g *GPUDevice, w, h int) {
	t.tried = true
	const path = "temporal.comp.spv"
	limits := &g.PhysicalDevice.Properties.Limits
	size := w * h * 12
	if w <= 0 || h <= 0 || uint64(size) > uint64(limits.MaxStorageBufferRange) ||
		uint32((w+7)/8) > limits.MaxComputeWorkGroupCount[0] || uint32((h+7)/8) > limits.MaxComputeWorkGroupCount[1] ||
		!g.PhysicalDevice.FindGraphicsFamiliy().IsCompute || g.Painter.caches == nil {
		return
	}
	shader := createTemporalShader(g, path, temporalPushBytes)
	if shader == nil {
		return
	}
	sets, pool, err := g.createDescriptorSet(shader.RenderId.descriptorSetLayout, 0)
	if err != nil {
		g.destroyShaderHandleImpl(shader.RenderId)
		return
	}
	t.sets, t.pool, t.shader = sets, pool, shader
	if uint64(size+temporalMotionBytes) <= uint64(limits.MaxStorageBufferRange) {
		size += temporalMotionBytes
	} else {
		t.triedReconstruct = true
	}
	for i := range t.history {
		t.history[i] = allocateGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageTransferSrcBit|gpu_types.BufferUsageTransferDstBit, gpu_types.MemoryPropertyDeviceLocalBit)
		if t.history[i] == nil {
			t.destroy(g)
			t.tried = true
			return
		}
	}
	t.width, t.height = w, h
}

func (t *gpuTemporal) destroy(g *GPUDevice) {
	if t.reconstruct != nil {
		g.destroyShaderHandleImpl(t.reconstruct.RenderId)
	}
	if t.shader != nil {
		gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(t.pool, validDescriptorSets(t.sets))
		g.destroyShaderHandleImpl(t.shader.RenderId)
	}
	for _, b := range t.history {
		if b != nil {
			b.destroy(g)
		}
	}
	*t = gpuTemporal{}
}

func (t *gpuTemporal) prepare(g *GPUDevice, v RenderViewFrame, u *GlobalShaderData) {
	w, h := int(u.ScreenSize[0]), int(u.ScreenSize[1])
	// A project may supply its own opaque pass. Never jitter an incompatible
	// attachment or issue a copy into an image without transfer usage.
	pass := g.LogicalDevice.renderPassCache["opaque"]
	if pass == nil || len(pass.construction.AttachmentDescriptions) < 2 || len(pass.textures) < 2 {
		return
	}
	color, pos := &pass.textures[0], &pass.textures[1]
	attachments := pass.construction.AttachmentDescriptions
	if attachments[0].Image.Usage&gpu_types.ImageUsageTransferDstBit == 0 ||
		color.Key != "opaque.color" || pos.Key != "opaque.position" ||
		color.Format != gpu_types.FormatR16g16b16a16Sfloat || color.Width != w || color.Height != h ||
		pos.Width != w || pos.Height != h || attachments[0].Samples != gpu_types.SampleCount1Bit || attachments[1].Samples != gpu_types.SampleCount1Bit {
		return
	}
	// History allocations share the swapchain global uniform lifetime.
	if !t.tried {
		t.init(g, w, h)
	}
	if t.shader == nil || w != t.width || h != t.height || !t.sets[g.Painter.currentFrame].IsValid() {
		return
	}
	r := v.Options.resolution.normalized()
	if r.Scale < 1 && !t.triedReconstruct {
		t.reconstruct = createTemporalShader(g, "reconstruct.comp.spv", reconstructionPushBytes)
		t.triedReconstruct = true
	}
	t.inputWidth, t.inputHeight = w, h
	if r.Scale < 1 && t.reconstruct != nil && pass.construction.Width == 0 && pass.construction.Height == 0 && len(pass.construction.SubpassDescriptions) == 1 {
		var sequence uint64
		var gpuDuration time.Duration
		if r.GPUFrameBudget > 0 {
			if timer := g.timing.Load(); timer != nil && timer.enabled.Load() {
				timer.mu.Lock()
				sequence, gpuDuration = timer.latest.Sequence, timer.latest.Duration
				timer.mu.Unlock()
			}
		}
		scale := t.controller.update(r, sequence, gpuDuration)
		t.inputWidth, t.inputHeight = temporalExtent(w, h, scale)
	} else {
		t.controller = temporalController{}
	}
	scaled := t.inputWidth != w || t.inputHeight != h
	if scaled != t.scaled {
		t.ready = false
	}
	t.scaled = scaled
	t.motion.begin()
	if scaled {
		u.ScreenSize = matrix.Vec2{matrix.Float(t.inputWidth), matrix.Float(t.inputHeight)}
		u.SceneIndirect[3] = 1
	}
	t.jitter(v, u)
}

func (t *gpuTemporal) jitter(v RenderViewFrame, u *GlobalShaderData) {
	key := temporalKey{v.View, v.Options.temporalRevision, v.LayerMask(), u.Projection, v.Options.Sky, v.Options.ClusteredLighting}
	t.push.valid = 0
	if !t.ready || t.key != key {
		t.phase = 0
	} else if t.camera == u.View {
		t.push.valid = 2
	} else {
		t.push.valid = 1
	}
	// A failed submission must leave history invalid for the next attempt.
	t.key, t.camera, t.ready = key, u.View, false
	// Halton bases 2 and 3, centered over one eight-frame cycle.
	offsets := [8]matrix.Vec2{{.5, 3}, {.25, 6}, {.75, 1}, {.125, 4}, {.625, 7}, {.375, 2}, {.875, 5}, {.0625, 8}}
	offset := offsets[t.phase]
	if t.scaled {
		// Output history lives on an unjittered pixel grid. Jitter moves
		// samples in the input raster only.
		t.next = matrix.Mat4Multiply(u.View, u.Projection)
		t.push.jitterX, t.push.jitterY = float32(offset[0]-.4453125), float32(offset[1]/9-.5)
		t.push.width, t.push.height = uint32(t.inputWidth), uint32(t.inputHeight)
	}
	u.Projection[8] -= 2 * (offset[0] - .4453125) / u.ScreenSize[0]
	u.Projection[9] -= 2 * (offset[1]/9 - .5) / u.ScreenSize[1]
	if !t.scaled {
		t.next = matrix.Mat4Multiply(u.View, u.Projection)
	}
	t.push.depth = matrix.Vec4{-u.View[2], -u.View[6], -u.View[10], -u.View[14]}
	t.active = true
}

func (t *gpuTemporal) submitted() {
	t.ready = t.recorded
	t.motion.submit(t.ready && t.scaled)
	if t.ready {
		t.push.previous = t.next
		t.dst ^= 1
		t.phase = (t.phase + 1) % 8
	}
}

func (t *gpuTemporal) record(g *GPUDevice, cmd vk.CommandBuffer, color, pos *Texture) {
	if !t.active || t.recorded || color.Key != "opaque.color" || pos.Key != "opaque.position" ||
		color.Format != gpu_types.FormatR16g16b16a16Sfloat || color.Width != t.width || color.Height != t.height ||
		pos.Width != t.width || pos.Height != t.height {
		return
	}
	defer g.beginGPUTiming(cmd, "temporal").end()
	t.recorded = true
	if timer := g.timing.Load(); timer != nil && timer.active != nil {
		timer.active.temporalWidth, timer.active.temporalHeight = t.inputWidth, t.inputHeight
	}
	t.set = vk.DescriptorSet(t.sets[g.Painter.currentFrame].Handle)
	t.images[0] = imageInfoVk(vk.ImageView(color.View.Handle), vk.Sampler(color.Sampler.Handle))
	t.images[1] = imageInfoVk(vk.ImageView(pos.View.Handle), vk.Sampler(pos.Sampler.Handle))
	t.writes[0] = prepareSetWriteImage(t.set, t.images[:], 0, false)
	for i, b := range [2]*geometryBlock{t.history[t.dst^1], t.history[t.dst]} {
		t.buffers[i] = bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(b.capacity))
		t.writes[i+1] = prepareSetWriteBuffer(t.set, t.buffers[i:i+1], uint32(i+1), vc.DescriptorTypeStorageBuffer)
	}
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 3, &t.writes[0], 0, nil)

	const compute = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	const transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	t.push.motionCount = 0
	if t.scaled && t.motion.used > 0 && t.push.valid != 0 {
		t.motion.resolve(t.push.previous)
		t.push.motionCount = t.motion.used
		// Queue-ordered, disjoint tail of this slot's output buffer. Host
		// source data is copied immediately by vkCmdUpdateBuffer.
		t.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessShaderReadBit), DstAccessMask: vk.AccessFlags(vc.AccessTransferWriteBit)}
		vk.CmdPipelineBarrier(cmd, compute, transfer, 0, 1, &t.barrier, 0, nil, 0, nil)
		vk.CmdUpdateBuffer(cmd, vk.Buffer(t.history[t.dst].buffer.Handle), vk.DeviceSize(t.width*t.height*12), vk.DeviceSize(t.motion.used*64), (*uint32)(unsafe.Pointer(&t.motion.transforms[0])))
	}
	// Make the previous dispatch and this frame's raster output visible.
	// Wait for earlier reads (including copy-out) before reusing a slot.
	t.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessShaderWriteBit | vc.AccessColorAttachmentWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit | vc.AccessShaderWriteBit)}
	if t.push.motionCount != 0 {
		t.barrier.SrcAccessMask |= vk.AccessFlags(vc.AccessTransferWriteBit)
	}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageAllCommandsBit), compute, 0, 1, &t.barrier, 0, nil, 0, nil)
	id := &t.shader.RenderId
	pushBytes := uint32(temporalPushBytes)
	if t.scaled {
		id = &t.reconstruct.RenderId
		pushBytes = reconstructionPushBytes
	}
	layout := vk.PipelineLayout(id.pipelineLayout.Handle)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &t.set, 0, nil)
	vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, pushBytes, unsafe.Pointer(&t.push))
	w, h := uint32(t.width), uint32(t.height)
	vk.CmdDispatch(cmd, (w+7)/8, (h+7)/8, 1)

	// Only copy the packed RGBA16F prefix. The depth plane stays private.
	ib := &t.imageBarrier
	*ib = vk.ImageMemoryBarrier{SType: vc.StructureTypeImageMemoryBarrier, Image: vk.Image(color.Image.Handle),
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LevelCount: 1, LayerCount: 1},
		OldLayout:        vc.ImageLayoutShaderReadOnlyOptimal, NewLayout: vc.ImageLayoutTransferDstOptimal,
		SrcAccessMask: vk.AccessFlags(vc.AccessShaderReadBit), DstAccessMask: vk.AccessFlags(vc.AccessTransferWriteBit)}
	t.barrier.SrcAccessMask = vk.AccessFlags(vc.AccessShaderWriteBit)
	t.barrier.DstAccessMask = vk.AccessFlags(vc.AccessTransferReadBit)
	vk.CmdPipelineBarrier(cmd, compute, transfer, 0, 1, &t.barrier, 0, nil, 1, ib)
	t.region = vk.BufferImageCopy{ImageSubresource: vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LayerCount: 1}, ImageExtent: vk.Extent3D{Width: w, Height: h, Depth: 1}}
	vk.CmdCopyBufferToImage(cmd, vk.Buffer(t.history[t.dst].buffer.Handle), ib.Image, ib.NewLayout, 1, &t.region)
	ib.OldLayout, ib.NewLayout = ib.NewLayout, ib.OldLayout
	ib.SrcAccessMask, ib.DstAccessMask = ib.DstAccessMask, ib.SrcAccessMask
	vk.CmdPipelineBarrier(cmd, transfer, vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit), 0, 0, nil, 0, nil, 1, ib)
}
