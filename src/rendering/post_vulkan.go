package rendering

import (
	"log/slog"
	"unsafe"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

type postRequest struct {
	shafts, meter, bloom bool
	revision             uint64
}

type postGPU struct {
	composite          *viewUniforms
	viewSize           matrix.Vec2
	camera             *cameraGPU
	graphs             *cameraPrograms
	sets               [maxFramesInFlight]gpu_types.DescriptorSet
	pool               gpu_types.DescriptorPool
	history            [2]*geometryBlock
	width, height, dst int
	last               postRequest
	recorded, ready    bool
	lastTime           matrix.Float
	push               struct {
		start, meter     uint32
		blend, threshold float32
	}
	set     vk.DescriptorSet
	images  [1]vk.DescriptorImageInfo
	buffers [2]vk.DescriptorBufferInfo
	writes  [3]vk.WriteDescriptorSet
	barrier vk.MemoryBarrier
}

// A docked pane can be smaller than the shared render attachments. Scene
// draws use the pane dimensions. All post dispatches and the combine draw
// address the attachments before the image is scaled into the pane.
func (s *globalUniformBufferSet) postUniforms() *viewUniforms {
	if s.post != nil && s.post.composite != nil {
		return s.post.composite
	}
	return &s.viewUniforms
}

func (g *GPUDevice) preparePostUniforms(s *globalUniformBufferSet, frame int, extent matrix.Vec2) error {
	p := s.post
	src := (*GlobalShaderData)(s.mapped[frame])
	if p.viewSize != src.ScreenSize {
		p.viewSize = src.ScreenSize
		p.ready = false
		if p.camera != nil {
			p.camera.valid = false
		}
	}
	if p.composite == nil {
		if src.ScreenSize == extent {
			return nil
		}
		buffers := new(viewUniforms)
		if err := g.allocateViewUniforms(buffers); err != nil {
			return err
		}
		p.composite = buffers
	}
	dst := p.composite.mapped[frame]
	if build.Editor {
		*(*viewportShaderData)(dst) = *(*viewportShaderData)(s.mapped[frame])
	} else {
		*(*GlobalShaderData)(dst) = *src
	}
	(*GlobalShaderData)(dst).ScreenSize = extent
	return nil
}

func (g *GPUDevice) releasePost(state *globalUniformBufferSet, deferFree bool) {
	g.releaseShafts(state, deferFree)
	p := state.post
	if p == nil {
		return
	}
	if p.composite != nil {
		if deferFree {
			g.retireViewUniforms(p.composite)
		} else {
			g.destroyViewUniforms(p.composite)
		}
	}
	g.releaseCamera(p, deferFree)
	g.releaseCameraPrograms(p)
	for _, b := range p.history {
		if b == nil {
			continue
		}
		if deferFree {
			g.LogicalDevice.retireGeometryBlock(b)
		} else {
			b.destroy(g)
		}
	}
	if p.pool.IsValid() {
		if deferFree {
			g.LogicalDevice.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight + 1, pool: p.pool, sets: p.sets})
		} else {
			gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(p.pool, validDescriptorSets(p.sets))
		}
	}
	state.post = nil
	g.invalidateDescriptorCache()
}

func (g *GPUDevice) postPipeline(p *postGPU) bool {
	if g.postShader == nil {
		shader := newBuiltinComputeShader("post.comp.spv")
		if err := g.CreateShader(shader, g.Painter.caches.AssetDatabase()); err != nil {
			slog.Error("camera compute", "error", err)
			g.destroyShaderHandleImpl(shader.RenderId)
			return false
		}
		g.postShader = shader
	}
	if !p.pool.IsValid() {
		sets, pool, err := g.createDescriptorSet(g.postShader.RenderId.descriptorSetLayout, 0)
		if err != nil {
			slog.Error("camera descriptors", "error", err)
			return false
		}
		p.sets, p.pool = sets, pool
	}
	return p.sets[g.Painter.currentFrame].IsValid()
}

// Double buffer by successful submission, independent of swapchain image order.
// The optional prefix stores a depth and scattering pair per quarter-res pixel.
// The remainder stores one exposure and optional packed FP16 bloom.
func (g *GPUDevice) recordPost(cmd vk.CommandBuffer, view *RenderView, inputs []*Texture) {
	color, pos := inputs[0], inputs[1]
	if color.Key != "opaque.color" || pos.Key != "opaque.position" {
		return
	}
	state := g.globalUniformsForView(view)
	if state == nil {
		return
	}
	r := state.request
	if !state.camera.enabled() && !(r.shafts || r.meter || r.bloom) {
		return
	}
	frame := g.Painter.currentFrame
	if color.Width != pos.Width || color.Height != pos.Height || !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute {
		return
	}
	width, height := color.Width, color.Height
	if state.targetSubrect {
		width, height = state.raster[0], state.raster[1]
	}
	w, h := (width+3)/4, (height+3)/4
	prefix := 0
	if r.shafts {
		prefix = 2 * w * h
	}
	words := prefix + 1
	if r.bloom {
		words += 2 * w * h
	}
	size := max(16, 4*words)
	if w <= 0 || h <= 0 || uint64(size) > uint64(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange) {
		return
	}
	p := state.post
	if p != nil && (p.width != w || p.height != h || p.history[0].capacity != size) {
		g.releasePost(state, true)
		p = nil
	}
	if p == nil {
		p = &postGPU{width: w, height: h}
		state.post = p
		for i := range p.history {
			p.history[i] = allocateGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit, gpu_types.MemoryPropertyDeviceLocalBit)
			if p.history[i] == nil {
				g.releasePost(state, true)
				return
			}
		}
	}
	if p.recorded {
		return
	}
	if err := g.preparePostUniforms(state, frame, matrix.Vec2{matrix.Float(width), matrix.Float(height)}); err != nil {
		slog.Error("post-processing uniforms", "error", err)
		return
	}
	u := (*GlobalShaderData)(state.postUniforms().mapped[frame])
	valid := p.ready && p.last == r
	p.ready = false
	current, previous := p.history[p.dst], p.history[p.dst^1]
	if r.shafts {
		g.recordShafts(cmd, state, pos, current, previous, valid)
	}
	if (r.meter || r.bloom) && g.postPipeline(p) {
		meterTiming := g.beginGPUTiming(cmd, "meter and bloom")
		p.set = vk.DescriptorSet(p.sets[frame].Handle)
		p.images[0] = imageInfoVk(vk.ImageView(color.View.Handle), vk.Sampler(color.Sampler.Handle))
		p.writes[0] = prepareSetWriteImage(p.set, p.images[:], 0, false)
		for i, b := range [2]*geometryBlock{previous, current} {
			p.buffers[i] = bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(size))
			p.writes[i+1] = prepareSetWriteBuffer(p.set, p.buffers[i:i+1], uint32(i+1), vc.DescriptorTypeStorageBuffer)
		}
		vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 3, &p.writes[0], 0, nil)
		p.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessMemoryWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit | vc.AccessShaderWriteBit)}
		vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageAllCommandsBit), vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), 0, 1, &p.barrier, 0, nil, 0, nil)
		p.push.start = uint32(prefix)
		p.push.meter = 0
		p.push.threshold = float32(u.Post.Lens[1])
		p.push.blend = 1
		u.Post.Runtime[2] = matrix.Float(prefix)
		if r.meter {
			p.push.meter = 1
			u.Post.Runtime[0] = max(1, -u.Post.Runtime[0])
			if valid {
				p.push.blend = float32(matrix.Clamp(3*(matrix.Float(u.Time)-p.lastTime), 0, 1))
			}
		}
		gx, gy := 1, 1
		if r.bloom {
			u.Post.Runtime[1] = max(1, -u.Post.Runtime[1])
			gx += (w + 7) / 8
			gy = (h + 7) / 8
		}
		id := g.postShader.RenderId
		layout := vk.PipelineLayout(id.pipelineLayout.Handle)
		vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
		vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &p.set, 0, nil)
		vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, 16, unsafe.Pointer(&p.push))
		vk.CmdDispatch(cmd, uint32(gx), uint32(gy), 1)
		meterTiming.end()
	}
	p.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit), 0, 1, &p.barrier, 0, nil, 0, nil)
	if state.camera.enabled() {
		g.recordCamera(cmd, state, inputs, current)
	} else {
		g.releaseCamera(p, true)
		g.releaseCameraPrograms(p)
	}
	p.recorded = true
	p.lastTime = matrix.Float(u.Time)
	p.last = r
	p.last.meter = u.Post.Runtime[0] > 0
}
