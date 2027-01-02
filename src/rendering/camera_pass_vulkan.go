package rendering

import (
	"log/slog"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/lighting"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// One resolve followed by N display-space filters. See cameraPlan.route.
type cameraPush struct {
	kernel, src, dst, distortion uint32
	params, background           matrix.Vec4
}
type cameraPlan struct {
	accumulate bool
	active     lighting.CameraStack
	graphs     bool
	count      int
	steps      [lighting.MaxCameraPasses + 1]cameraPush
}

func (plan *cameraPlan) enabled() bool { return plan.accumulate || plan.count > 0 }

// A resolve alone needs a single image. Filters ping-pong between two,
// and temporal graphs retain a third image from the previous submission.
func (plan *cameraPlan) imageCount(history bool) int {
	if history {
		return 3
	}
	if plan.count > 0 {
		return 2
	}
	return 1
}

// Eight RGB8 samples and eight four-bit outline coverages per pixel.
const cameraSampleBytes = 24 + 4

// Retain the sample window while paused. stationary() still rejects those
// frames, so the display resolve uses only the current color and outline.
func (plan *cameraPlan) canAccumulate(t *gpuTemporal, limit uint32) bool {
	return t != nil && !t.key.spatial && (t.active || t.paused) && uint64(t.width)*uint64(t.height)*uint64(8*plan.imageCount(plan.graphs)+cameraSampleBytes) <= uint64(limit)
}

func (plan *cameraPlan) prepare(u *GlobalShaderData, post *lighting.Post, background matrix.Vec4) {
	plan.accumulate = false
	plan.steps[0] = cameraPush{background: background}
	plan.count = 0
	plan.graphs = false
	plan.active = lighting.CameraStack{}
	if post.BypassPasses || u.Post.Grade[3] == 0 || u.SceneSky[3] <= 0 || u.SkyTint[3] > 0 || u.SceneIndirect[3] < 0 {
		return
	}
	for _, pass := range post.Passes {
		if pass.Effect == "" {
			break
		}
		if pass.Disabled {
			continue
		}
		def, ok := pass.Definition()
		if !ok {
			continue
		}
		plan.active[plan.count] = pass
		plan.graphs = plan.graphs || pass.Effect == lighting.CameraGraph
		plan.count++
		plan.steps[plan.count] = cameraPush{kernel: def.Kernel, params: pass.Values}
	}
	if plan.count == 0 {
		return
	}
	plan.route(uint32(u.ScreenSize[0])*uint32(u.ScreenSize[1]), false, false, 0, 0)
}

type cameraWindow struct {
	samples  int
	mixed    bool
	upscaled bool
}

// Keep the eight raw phases on entry to object motion. The outline word
// holds a change mask during motion, so use live outlines and restart
// coverage accumulation when the view settles.
func (w *cameraWindow) advance(resolve *cameraPush, offset uint32, valid, still, mixed, upscaled bool) int {
	resolve.params = matrix.Vec4{}
	// Native motion compares the eighth prior sample. Upscaling keeps
	// only seven, in a different layout. Never reuse one as the other.
	if !valid || !still && !mixed || w.mixed && !mixed || w.upscaled != upscaled {
		*w = cameraWindow{}
	}
	if !still && !mixed {
		return 0
	}
	resolve.src = offset
	w.upscaled = upscaled
	if upscaled {
		resolve.params[3] = 1
	}
	if mixed {
		resolve.params[1] = 1
		if w.mixed {
			resolve.params[1] = 2
		}
		if w.samples == 8 {
			resolve.params[2] = 1
		}
	}
	w.mixed = mixed
	w.samples = min(8, w.samples+1)
	resolve.params[0] = matrix.Float(w.samples)
	if mixed {
		return 0
	}
	return w.samples
}

type cameraGPU struct {
	window        cameraWindow
	valid         bool
	active        lighting.CameraStack
	width, height int
	sets          [maxFramesInFlight]gpu_types.DescriptorSet
	pool          gpu_types.DescriptorPool
	scratch       *geometryBlock
	recorded      bool
	images        [4]vk.DescriptorImageInfo
	buffers       [4]vk.DescriptorBufferInfo
	writes        [5]vk.WriteDescriptorSet
	barrier       vk.MemoryBarrier
}

func (g *GPUDevice) releaseCamera(p *postGPU, deferFree bool) {
	c := p.camera
	if c == nil {
		return
	}
	if deferFree {
		g.LogicalDevice.retireGeometryBlock(c.scratch)
		g.LogicalDevice.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight + 1, pool: c.pool, sets: c.sets})
	} else {
		c.scratch.destroy(g)
		gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(c.pool, validDescriptorSets(c.sets))
	}
	p.camera = nil
	g.invalidateDescriptorCache()
}

func (g *GPUDevice) cameraPipeline(p *postGPU, size int) *cameraGPU {
	if p.camera != nil {
		if p.camera.scratch.capacity == size {
			return p.camera
		}
		g.releaseCamera(p, true)
	}
	if g.cameraShader == nil {
		shader := newBuiltinComputeShader("camera.comp.spv")
		if err := g.CreateShader(shader, g.Painter.caches.AssetDatabase()); err != nil {
			slog.Error("camera passes", "error", err)
			g.destroyShaderHandleImpl(shader.RenderId)
			return nil
		}
		g.cameraShader = shader
	}
	scratch := allocateGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit, gpu_types.MemoryPropertyDeviceLocalBit)
	if scratch == nil {
		return nil
	}
	sets, pool, err := g.createDescriptorSet(g.cameraShader.RenderId.descriptorSetLayout, 0)
	if err != nil {
		scratch.destroy(g)
		slog.Error("camera pass descriptors", "error", err)
		return nil
	}
	p.camera = &cameraGPU{sets: sets, pool: pool, scratch: scratch}
	return p.camera
}

func (g *GPUDevice) recordCamera(cmd vk.CommandBuffer, state *globalUniformBufferSet, inputs []*Texture, post *geometryBlock) {
	p := state.post
	if p.camera != nil {
		p.camera.recorded = false
	}
	frame := g.Painter.currentFrame
	u := (*GlobalShaderData)(state.postUniforms().mapped[frame])
	// Skylight debug is selected later than global uniform preparation.
	if u.SkyTint[3] > 0 {
		return
	}
	width, height := inputs[0].Width, inputs[0].Height
	// Keep the sample window separate from the filter and graph images.
	temporal := g.prepareCameraPrograms(p, &state.camera)
	still := state.camera.accumulate && state.temporal.stationary()
	// Moving upscaled views can keep the inline display resolve. Leaving
	// recorded false invalidates the window without freeing its storage.
	if state.temporal.upscaling() && !still && state.camera.count == 0 {
		return
	}
	images := state.camera.imageCount(temporal)
	imageBytes := uint64(width) * uint64(height) * 8
	limit := uint64(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)
	size := imageBytes * uint64(images)
	if state.camera.accumulate {
		size += uint64(width) * uint64(height) * cameraSampleBytes
	}
	if len(inputs) < 3 || inputs[1].Width != width || inputs[1].Height != height || size > limit {
		return
	}
	c := g.cameraPipeline(p, int(size))
	if c == nil || !c.sets[frame].IsValid() {
		return
	}
	delta := matrix.Float(u.Time) - p.lastTime
	// c.valid records submission of the previous camera stack. post.ready
	// has already been consumed by exposure and bloom for this frame.
	valid := c.valid && p.last.revision == state.request.revision && c.active == state.camera.active && c.width == width && c.height == height && delta >= 0
	final := state.camera.route(uint32(width*height), temporal, valid, p.dst, delta)
	mixed := state.camera.accumulate && state.temporal.mixedMotion() && state.temporal.recorded
	outlines := c.window.advance(&state.camera.steps[0], uint32(images*width*height), valid, still, mixed, state.temporal.upscaling())
	resolved := post // Unused binding outside object motion.
	if mixed {
		_, resolved = state.temporal.historyBuffers()
	}
	c.active, c.width, c.height = state.camera.active, width, height
	defer g.beginGPUTiming(cmd, "camera passes").end()
	set := vk.DescriptorSet(c.sets[frame].Handle)
	for i := range c.images {
		tex := inputs[min(i, len(inputs)-1)]
		c.images[i] = imageInfoVk(vk.ImageView(tex.View.Handle), vk.Sampler(tex.Sampler.Handle))
	}
	if len(inputs) >= 4 {
		state.camera.steps[0].distortion = 1
	}
	c.buffers[0] = bufferInfo(vk.Buffer(state.postUniforms().buffers[frame].Handle), vk.DeviceSize(globalUniformBytes))
	c.writes[0] = prepareSetWriteBuffer(set, c.buffers[:1], 0, vc.DescriptorTypeUniformBuffer)
	c.writes[1] = prepareSetWriteImage(set, c.images[:], 1, false)
	for i, b := range [3]*geometryBlock{post, c.scratch, resolved} {
		c.buffers[i+1] = bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(b.capacity))
		c.writes[i+2] = prepareSetWriteBuffer(set, c.buffers[i+1:i+2], uint32(i+2), vc.DescriptorTypeStorageBuffer)
	}
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), uint32(len(c.writes)), &c.writes[0], 0, nil)
	id := g.cameraShader.RenderId
	layout := vk.PipelineLayout(id.pipelineLayout.Handle)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	// Use the same persistent descriptor handle as the update above. Taking
	// the address of a local handle here would allocate on every camera pass.
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &c.writes[0].DstSet, 0, nil)
	c.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessMemoryWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit | vc.AccessShaderWriteBit)}
	source := vk.PipelineStageFlags(vc.PipelineStageAllCommandsBit)
	for i := 0; i <= state.camera.count; i++ {
		vk.CmdPipelineBarrier(cmd, source, vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), 0, 1, &c.barrier, 0, nil, 0, nil)
		step := &state.camera.steps[i]
		if i > 0 && p.graphs != nil {
			shader := p.graphs.entries[i].shader
			if shader == nil {
				shader = g.cameraShader
				if state.camera.active[i-1].Effect == lighting.CameraGraph {
					step.kernel = ^uint32(0)
				}
			}
			if shader.RenderId.computePipeline != id.computePipeline {
				id = shader.RenderId
				vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
			}
		}
		vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, uint32(cameraPushLayout.size), (&pushWords{}).data(&cameraPushLayout, unsafe.Pointer(step)))
		vk.CmdDispatch(cmd, uint32((width+7)/8), uint32((height+7)/8), 1)
		source = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	}
	c.barrier.DstAccessMask = vk.AccessFlags(vc.AccessShaderReadBit)
	vk.CmdPipelineBarrier(cmd, source, vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit), 0, 1, &c.barrier, 0, nil, 0, nil)
	c.recorded = true
	// combine.frag uses the integer slot and a binary-exact sample count.
	u.Post.Lens[3] = matrix.Float(1+final) + matrix.Float(outlines)/16
}
