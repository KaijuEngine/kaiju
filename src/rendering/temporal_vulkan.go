package rendering

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Histories advance in graphics queue submission order, independently of
// the swapchain image index and the number of frames in flight.
type gpuTemporal struct {
	tried, active, recorded, ready bool
	historyFailed                  bool
	rigidPrepared                  bool
	paused                         bool
	pool                           gpu_types.DescriptorPool
	sets                           [maxFramesInFlight]gpu_types.DescriptorSet
	history                        [2]*geometryBlock
	width, height, dst, phase      int
	key                            temporalKey
	camera                         matrix.Mat4
	next                           matrix.Mat4
	push                           temporalPush
	set                            vk.DescriptorSet
	images                         [5]vk.DescriptorImageInfo
	reveal                         *Texture
	backendReveal                  bool
	hadReveal                      bool
	glass                          transparentMotion
	rigid                          rigidMotionFrame
	rigidTexture                   *Texture
	rigidInstances                 [maxFramesInFlight]*geometryBlock
	skin                           skinnedMotionGPU
	custom                         shaderMotionGPU
	motion                         vfxMotionFrame
	overlay                        *viewUniforms
	overlayPrepared                bool
	buffers                        [2]vk.DescriptorBufferInfo
	writes                         [3]vk.WriteDescriptorSet
	barrier                        vk.MemoryBarrier
	imageBarrier                   vk.ImageMemoryBarrier
	region                         vk.BufferImageCopy
}

type temporalKey struct {
	raster     uint32
	spatial    bool
	view       *RenderView
	target     *RenderTarget
	viewSize   matrix.Vec2
	revision   uint64
	mask       RenderLayerMask
	projection matrix.Mat4
	sky        SkyEnvironment
	clustered  bool
}

type temporalPush struct {
	previous matrix.Mat4
	depth    matrix.Vec4
	jitter   matrix.Vec4 // current and last submitted raster offsets, in pixels
	valid    uint32
	raster   uint32 // active width and height, each 16 bits. Zero means native.
	exposure matrix.Float
}

const temporalPushBytes = 108

func (t *gpuTemporal) upscaling() bool {
	return t != nil && t.active && t.push.raster != 0
}

func (t *gpuTemporal) rasterSize() (int, int) {
	if t.upscaling() {
		return int(t.push.raster & 65535), int(t.push.raster >> 16)
	}
	return t.width, t.height
}

func (t *gpuTemporal) rasterExtent() vk.Extent2D {
	w, h := t.rasterSize()
	return vk.Extent2D{Width: uint32(w), Height: uint32(h)}
}

func (t *gpuTemporal) init(g *GPUDevice, w, h int) {
	t.tried = true
	const path = "temporal.comp.spv"
	limits := &g.PhysicalDevice.Properties.Limits
	size := w * h * 12
	if w <= 0 || h <= 0 || uint64(size) > uint64(limits.MaxStorageBufferRange) ||
		uint32((w+7)/8) > limits.MaxComputeWorkGroupCount[0] || uint32((h+7)/8) > limits.MaxComputeWorkGroupCount[1] ||
		!g.PhysicalDevice.FindGraphicsFamiliy().IsCompute || g.Painter.caches == nil || !g.Painter.caches.AssetDatabase().Exists(path) {
		return
	}
	if g.temporalShader == nil {
		shader := newBuiltinComputeShader(path)
		if g.CreateShader(shader, g.Painter.caches.AssetDatabase()) != nil {
			g.destroyShaderHandleImpl(shader.RenderId)
			return
		}
		g.temporalShader = shader
	}
	sets, pool, err := g.createDescriptorSet(g.temporalShader.RenderId.descriptorSetLayout, 0)
	if err != nil {
		return
	}
	t.sets, t.pool = sets, pool
	t.width, t.height = w, h
}

func (g *GPUDevice) releaseTemporal(state *globalUniformBufferSet, deferFree bool) {
	if t := state.temporal; t != nil {
		t.release(g, deferFree)
		state.temporal = nil
	}
}

func (t *gpuTemporal) release(g *GPUDevice, deferFree bool) {
	if t.overlay != nil {
		if deferFree {
			g.retireViewUniforms(t.overlay)
		} else {
			g.destroyViewUniforms(t.overlay)
		}
	}
	releaseSets := func(pool gpu_types.DescriptorPool, sets [maxFramesInFlight]gpu_types.DescriptorSet) {
		if !pool.IsValid() {
			return
		}
		if deferFree {
			g.LogicalDevice.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight + 1, pool: pool, sets: sets})
		} else {
			gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(pool, validDescriptorSets(sets))
		}
	}
	releaseSets(t.pool, t.sets)
	releaseSets(t.skin.pool, t.skin.sets)
	for _, d := range t.custom.descriptors {
		releaseSets(d.pool, d.sets)
	}
	for _, blocks := range [][]*geometryBlock{t.history[:], t.rigidInstances[:], t.skin.slots[:], t.custom.slots[:]} {
		for _, b := range blocks {
			if b == nil {
				continue
			}
			if deferFree {
				g.LogicalDevice.retireGeometryBlock(b)
			} else {
				b.destroy(g)
			}
		}
	}
	*t = gpuTemporal{tried: true}
}

func (t *gpuTemporal) prepare(g *GPUDevice, v RenderViewFrame, u *GlobalShaderData) {
	// A project may supply its own opaque pass. Never jitter an incompatible
	// attachment or issue a copy into an image without transfer usage.
	pass := g.LogicalDevice.renderPassCache["opaque"]
	if pass == nil || len(pass.construction.AttachmentDescriptions) < 2 || len(pass.textures) < 2 {
		return
	}
	color, pos := &pass.textures[0], &pass.textures[1]
	// Target views render at the shared opaque extent before the final
	// resize into the pane. Jitter and history use these source pixels.
	w, h := color.Width, color.Height
	attachments := pass.construction.AttachmentDescriptions
	if attachments[0].Image.Usage&gpu_types.ImageUsageTransferDstBit == 0 ||
		color.Key != "opaque.color" || pos.Key != "opaque.position" ||
		color.Format != gpu_types.FormatR16g16b16a16Sfloat ||
		(v.Target() == nil && (w != int(u.ScreenSize[0]) || h != int(u.ScreenSize[1]))) ||
		pos.Width != w || pos.Height != h || attachments[0].Samples != gpu_types.SampleCount1Bit || attachments[1].Samples != gpu_types.SampleCount1Bit {
		return
	}
	// History allocations share the swapchain global uniform lifetime.
	if !t.tried {
		t.init(g, w, h)
	}
	if w != t.width || h != t.height || !t.sets[g.Painter.currentFrame].IsValid() {
		return
	}
	inFlight := t.history[0] != nil
	if !t.prepareResolve(v, u, func() *geometryBlock {
		return allocateGeometryBlock(g, w*h*12, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageTransferSrcBit, gpu_types.MemoryPropertyDeviceLocalBit)
	}) {
		t.release(g, inFlight)
	}
}

func (t *gpuTemporal) prepareResolve(v RenderViewFrame, u *GlobalShaderData, allocate func() *geometryBlock) bool {
	if t.history[0] == nil {
		t.history[0] = allocate()
		if t.history[0] == nil {
			return false
		}
	}
	if t.history[1] == nil {
		explicit, spatial := t.sceneRaster(v)
		// Suppress retries only while the same spatial fallback is active.
		if spatial || !explicit || t.key.revision != v.Options.temporalRevision {
			t.historyFailed = false
		}
		if !spatial && !t.historyFailed {
			t.history[1] = allocate()
			t.historyFailed = t.history[1] == nil
		}
		if t.historyFailed {
			if !explicit {
				return false
			}
			// Only the explicit scene raster can resolve without history.
			// Disable jitter and history reads on this frame's copy.
			v.Options.TemporalAA = false
		}
	}
	t.jitter(v, u)
	return true
}

func (t *gpuTemporal) sceneRaster(v RenderViewFrame) (explicit, spatial bool) {
	explicit = v.SceneSize.X > 0 && v.SceneSize.Y > 0 && v.SceneSize.X <= t.width && v.SceneSize.Y <= t.height &&
		(v.SceneSize.X < t.width || v.SceneSize.Y < t.height)
	spatial = explicit && (!v.Options.TemporalAA || v.Options.TemporalAAPaused)
	return
}

func (t *gpuTemporal) jitter(v RenderViewFrame, u *GlobalShaderData) {
	t.rigidPrepared = false
	t.reveal = nil
	t.backendReveal = false
	t.glass.reset()
	// Keep the allocations, but skip both the projection offset and the
	// temporal dispatch. No sample from before the pause can be reused.
	explicit, spatial := t.sceneRaster(v)
	t.paused = v.Options.TemporalAAPaused && !explicit
	t.push.raster = 0
	if t.paused {
		t.active, t.ready, t.recorded = false, false, false
		t.push.valid, t.phase = 0, 0
		return
	}
	if explicit {
		t.push.raster = uint32(v.SceneSize.X) | uint32(v.SceneSize.Y)<<16
	}
	key := temporalKey{
		raster: t.push.raster, spatial: spatial,
		view: v.View, target: v.Target(), viewSize: u.ScreenSize, revision: v.Options.temporalRevision,
		mask: v.LayerMask(), projection: u.Projection, sky: v.Options.Sky, clustered: v.Options.clusteredLighting(),
	}
	t.push.valid = 0
	t.push.exposure = u.SceneHorizon[3]
	if spatial || !t.ready || t.key != key {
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
	t.push.jitter[0], t.push.jitter[1] = offset[0]-.4453125, offset[1]/9-.5
	w, h := t.width, t.height
	if explicit {
		w, h = v.SceneSize.X, v.SceneSize.Y
		u.ScreenSize = matrix.Vec2{matrix.Float(w), matrix.Float(h)}
		if spatial {
			t.push.jitter = matrix.Vec4{}
		}
	} else if s := v.Options.TemporalScale; s >= .5 && s < 1 && w <= 65535 && h <= 65535 {
		w, h = int(matrix.Float(w)*s+.5), int(matrix.Float(h)*s+.5)
		if w != t.width || h != t.height {
			t.push.raster = uint32(w) | uint32(h)<<16
			u.ScreenSize = matrix.Vec2{matrix.Float(w), matrix.Float(h)}
		}
	}
	u.Projection[8] -= 2 * t.push.jitter[0] / matrix.Float(w)
	u.Projection[9] -= 2 * t.push.jitter[1] / matrix.Float(h)
	t.next = matrix.Mat4Multiply(u.View, u.Projection)
	t.overlayPrepared = false
	t.motion.reset(t.push.previous, u.Time)
	t.rigid.custom.pending.camera = matrix.NewVec4(u.CameraPosition[0], u.CameraPosition[1], u.CameraPosition[2], u.Time)
	t.rigid.custom.captureLights(&u.LightInfos)
	t.push.depth = matrix.Vec4{-u.View[2], -u.View[6], -u.View[10], -u.View[14]}
	t.active = true
}

func (t *gpuTemporal) submitted() {
	t.hadReveal = t.recorded && (t.reveal != nil || t.backendReveal)
	t.glass.previous = t.glass.current
	t.rigid.submitted()
	t.ready = t.recorded
	if t.ready {
		t.push.previous = t.next
		t.push.jitter[2], t.push.jitter[3] = t.push.jitter[0], t.push.jitter[1]
		t.dst ^= 1
		t.phase = (t.phase + 1) % 8
	}
}

func (t *gpuTemporal) stationary() bool {
	// Upscaling binds revealage before the camera pass. The glass
	// signature below determines whether that layer moved.
	if !t.active || t.push.valid&^16 != 2 || t.motion.texture != nil {
		return false
	}
	if t.reveal == nil && !t.backendReveal {
		return !t.hadReveal
	}
	return t.hadReveal && t.glass.still()
}

// The camera is fixed but some surfaces moved. Retain the raw raster
// for display accumulation and let the camera pass use reprojected HDR
// where the samples changed. A pure departure needs a full reset.
func (t *gpuTemporal) mixedMotion() bool {
	return t != nil && t.active && t.push.valid&3 == 3 && !t.upscaling() &&
		t.motion.texture == nil && t.push.valid&4 == 0 &&
		(len(t.rigid.draws)+len(t.rigid.skin.draws)+len(t.rigid.custom.draws) != 0)
}

func (t *gpuTemporal) historyBuffers() (previous, output *geometryBlock) {
	// Both bindings must be valid even when the spatial path skips
	// every history read. Alias the descriptor, not buffer ownership.
	if t.history[1] == nil {
		return t.history[0], t.history[0]
	}
	return t.history[t.dst^1], t.history[t.dst]
}

func (t *gpuTemporal) record(g *GPUDevice, cmd vk.CommandBuffer, color, pos *Texture, historyOnly bool) {
	if !t.active || t.recorded || color.Key != "opaque.color" || pos.Key != "opaque.position" ||
		color.Format != gpu_types.FormatR16g16b16a16Sfloat || color.Width != t.width || color.Height != t.height ||
		pos.Width != t.width || pos.Height != t.height {
		return
	}
	defer g.beginGPUTiming(cmd, "temporal").end()
	t.recorded = true
	t.set = vk.DescriptorSet(t.sets[g.Painter.currentFrame].Handle)
	t.images[0] = imageInfoVk(vk.ImageView(color.View.Handle), vk.Sampler(color.Sampler.Handle))
	t.images[1] = imageInfoVk(vk.ImageView(pos.View.Handle), vk.Sampler(pos.Sampler.Handle))
	t.images[2] = t.images[1]
	t.images[3] = t.images[1]
	t.images[4] = t.images[1]
	if reveal := t.reveal; reveal != nil {
		t.images[4] = imageInfoVk(vk.ImageView(reveal.View.Handle), vk.Sampler(reveal.Sampler.Handle))
		t.push.valid |= 16
		t.transitionReveal(cmd, true)
	}
	if m := t.rigidTexture; m != nil {
		t.images[3] = imageInfoVk(vk.ImageView(m.View.Handle), vk.Sampler(m.Sampler.Handle))
		t.push.valid |= 8
	}
	if m := t.motion.texture; m != nil {
		t.images[2] = imageInfoVk(vk.ImageView(m.View.Handle), vk.Sampler(m.Sampler.Handle))
		t.push.valid |= 4
	}
	t.writes[0] = prepareSetWriteImage(t.set, t.images[:], 0, false)
	previous, output := t.historyBuffers()
	for i, b := range [2]*geometryBlock{previous, output} {
		t.buffers[i] = bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(t.width*t.height*12))
		t.writes[i+1] = prepareSetWriteBuffer(t.set, t.buffers[i:i+1], uint32(i+1), vc.DescriptorTypeStorageBuffer)
	}
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 3, &t.writes[0], 0, nil)

	const compute = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	const transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	// Make the previous dispatch and this frame's raster output visible.
	// Wait for earlier reads (including copy-out) before reusing a slot.
	t.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessShaderWriteBit | vc.AccessColorAttachmentWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit | vc.AccessShaderWriteBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageAllCommandsBit), compute, 0, 1, &t.barrier, 0, nil, 0, nil)
	id := &g.temporalShader.RenderId
	layout := vk.PipelineLayout(id.pipelineLayout.Handle)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &t.set, 0, nil)
	vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, temporalPushBytes, (&pushWords{}).data(&temporalPushLayout, unsafe.Pointer(&t.push)))
	w, h := uint32(t.width), uint32(t.height)
	vk.CmdDispatch(cmd, (w+7)/8, (h+7)/8, 1)
	if t.reveal != nil {
		t.transitionReveal(cmd, false)
	}
	if historyOnly {
		return
	}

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
	vk.CmdCopyBufferToImage(cmd, vk.Buffer(output.buffer.Handle), ib.Image, ib.NewLayout, 1, &t.region)
	ib.OldLayout, ib.NewLayout = ib.NewLayout, ib.OldLayout
	ib.SrcAccessMask, ib.DstAccessMask = ib.DstAccessMask, ib.SrcAccessMask
	// Both compute post effects and the fragment compositor read this copy.
	vk.CmdPipelineBarrier(cmd, transfer, compute|vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit), 0, 0, nil, 0, nil, 1, ib)
}
