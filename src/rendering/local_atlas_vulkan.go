// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Each view owns its own persistent depth and a command recorder per fence
// slot. Only the render thread reads or writes them. The graphics queue
// orders the atlas update, its receivers and the next frame's update.
type localAtlasDepth struct {
	depth       TextureId
	framebuffer gpu_types.FrameBuffer
	commands    [maxFramesInFlight]CommandRecorder
	begin       vk.RenderPassBeginInfo
	clear       vk.ClearAttachment
	rect        vk.ClearRect
	viewport    vk.Viewport
	push        uint32
	streams     []localCasterStream
}

func (g *GPUDevice) localAtlasTexture(view *RenderView) *TextureId {
	if state := g.globalUniformsForView(view); state != nil && state.localDepth.framebuffer.IsValid() {
		return &state.localDepth.depth
	}
	return nil
}

func (a *localAtlasDepth) retire(g *GPUDevice) {
	if !a.framebuffer.IsValid() {
		return
	}
	old := *a
	*a = localAtlasDepth{}
	g.LogicalDevice.bufferTrash.enqueue(maxFramesInFlight + 1).releaseGroup = func() { old.destroy(g) }
}

func (a *localAtlasDepth) destroy(g *GPUDevice) {
	for i := range a.commands {
		if c := &a.commands[i]; c.buffer != vk.NullCommandBuffer {
			c.Destroy(g)
		}
	}
	if a.framebuffer.IsValid() {
		g.DestroyFrameBuffer(a.framebuffer)
		g.LogicalDevice.dbg.remove(a.framebuffer.Handle)
	}
	if a.depth.Image.IsValid() {
		g.LogicalDevice.freeTextureImpl(&a.depth)
	}
	*a = localAtlasDepth{}
}

// The local atlas owns its image. Its pipeline must match the first
// directional pass, but its dimensions need not match the sun's map.
func (p *RenderPass) supportsLocalAtlas() bool {
	r := &p.construction
	if len(r.AttachmentDescriptions) != 1 || len(r.SubpassDescriptions) != 1 ||
		len(r.SubpassDescriptions[0].DepthStencilAttachment) != 1 {
		return false
	}
	a := &r.AttachmentDescriptions[0]
	return (a.Format == gpu_types.FormatD16Unorm || a.Format == gpu_types.FormatD32Sfloat) &&
		a.Samples == gpu_types.SampleCount1Bit && a.LoadOp == gpu_types.AttachmentLoadOpClear &&
		a.StoreOp == gpu_types.AttachmentStoreOpStore && a.InitialLayout == gpu_types.ImageLayoutShaderReadOnlyOptimal &&
		a.FinalLayout == a.InitialLayout
}

func (a *localAtlasDepth) create(g *GPUDevice, pass *RenderPass) (err error) {
	const size = localShadowAtlasSize
	limits := &g.PhysicalDevice.Properties.Limits
	if min(limits.MaxImageDimension2D, limits.MaxFramebufferWidth, limits.MaxFramebufferHeight) < size {
		return errors.New("local shadow atlas exceeds device dimensions")
	}
	defer func() {
		if err != nil {
			a.destroy(g)
		}
	}()
	if err = g.CreateImage(&a.depth, gpu_types.MemoryPropertyDeviceLocalBit, GPUImageCreateRequest{
		ImageType: gpu_types.ImageType2d, Format: pass.construction.AttachmentDescriptions[0].Format,
		Extent: matrix.Vec3i{size, size, 1}, MipLevels: 1, ArrayLayers: 1,
		Tiling: gpu_types.ImageTilingOptimal, Samples: gpu_types.SampleCount1Bit,
		Usage: gpu_types.ImageUsageSampledBit | gpu_types.ImageUsageDepthStencilAttachmentBit,
	}); err != nil {
		return err
	}
	if err = g.LogicalDevice.CreateImageView(&a.depth, gpu_types.ImageAspectDepthBit, gpu_types.ImageViewType2d); err != nil {
		return err
	}
	if a.depth.Sampler, err = g.CreateTextureSampler(1, gpu_types.FilterNearest); err != nil {
		return err
	}
	if a.framebuffer, err = g.CreateFrameBuffer(pass, []gpu_types.ImageView{a.depth.View}, size, size); err != nil {
		return err
	}
	a.begin = vk.RenderPassBeginInfo{
		SType:       vc.StructureTypeRenderPassBeginInfo,
		Framebuffer: vk.Framebuffer(a.framebuffer.Handle),
		RenderArea:  vk.Rect2D{Extent: vk.Extent2D{Width: size, Height: size}},
	}
	a.clear.AspectMask = vk.ImageAspectFlags(vc.ImageAspectDepthBit)
	a.clear.ClearValue.SetDepthStencil(1, 0)
	a.rect.LayerCount = 1
	return nil
}

func (g *GPUDevice) drawLocalShadows(d *Drawings, view RenderViewFrame, state *globalUniformBufferSet) error {
	grid, cache, atlas := &state.localGrid, &state.localShadows, &state.localDepth
	if view.Options.NativeUI || view.Options.UIIsolation {
		cache.clear(view.Key())
		atlas.retire(g)
		return nil
	}
	var jobs []localShadowDraw
	var pass *RenderPassGroup
	if len(grid.Sources) != 0 {
		if grid.hasShadowCaster {
			pass = d.localShadowCasters(view)
		}
		grid.SyncLegacy((*GlobalShaderData)(state.mapped[g.Painter.currentFrame]))
	}
	if pass != nil && pass.renderPass.atlasLoad != vk.NullRenderPass {
		globals := (*GlobalShaderData)(state.mapped[g.Painter.currentFrame])
		format := pass.renderPass.construction.AttachmentDescriptions[0].Format
		if atlas.framebuffer.IsValid() && format != atlas.depth.Format {
			cache.invalidate()
			atlas.retire(g)
		}
		cache.texelBytes = 2
		if format == gpu_types.FormatD32Sfloat {
			cache.texelBytes = 4
		}
		if atlas.framebuffer.IsValid() || cache.allocateDepth(view, func() error {
			return atlas.create(g, pass.renderPass)
		}) {
			jobs = cache.prepare(grid, state.localSources, globals.CameraPosition.AsVec3(), cache.damage(view, pass))
		}
	} else {
		cache.clear(view.Key())
		atlas.retire(g)
	}
	if err := g.uploadLocalGrid(view.Key()); err != nil {
		cache.invalidate()
		return err
	}
	if len(jobs) == 0 {
		return nil
	}
	if err := atlas.record(g, view, pass, jobs); err != nil {
		cache.invalidate()
		return err
	}
	return nil
}

// Local and directional depth reuse the same immutable capture and regular
// instance upload. GPU-selected static or virtual casters need independent
// commands: the sun's cropped visibility is wrong for a local projection.
// Drawings.Render holds the drawings lock until the stream is restored.
type localCasterStream struct {
	group    *DrawInstanceGroup
	original *DrawInstanceViewState
}

func (a *localAtlasDepth) useLocalStream(group *DrawInstanceGroup, key *RenderView) {
	if group.IsEmpty() || group.Mesh == nil || (group.static == nil && group.Mesh.virtual == nil) {
		return
	}
	s := group.viewStates[key]
	if s == nil {
		return
	}
	if s.localCaster == nil {
		local := NewDrawInstanceViewState(group.instanceSize)
		s.localCaster = &local
	}
	local := s.localCaster
	group.syncCapturePadding(local)
	if !local.frameData.ready || local.frameData.revision != s.frameData.revision {
		local.upload.invalidate()
	}
	local.frameData = s.frameData
	a.streams = append(a.streams, localCasterStream{group, s})
	group.viewStates[key] = local
}

func (a *localAtlasDepth) restoreStreams(key *RenderView) {
	for _, stream := range a.streams {
		stream.group.viewStates[key] = stream.original
		stream.group.bindInstanceDriverData(stream.original)
	}
	clear(a.streams)
	a.streams = a.streams[:0]
}

// Round the guarded damage out to whole pixels. Crop only the CPU culling
// frustum, leaving rasterization on the original pixel grid. A perspective
// crop is a scale and translation in homogeneous clip coordinates.
func (job *localShadowDraw) repair(first bool) (vk.Rect2D, geometry.Frustum) {
	m := job.Matrix
	x, y, w, h := 0, 0, job.Size, job.Size
	if job.damage.active && !first {
		d := job.damage.rect
		half := matrix.Float(job.Size) * .5
		for axis := range 2 {
			lo := int(matrix.Floor((matrix.Clamp(d[axis], -1, 1) + 1) * half))
			hi := int(matrix.Ceil((matrix.Clamp(d[axis+2], -1, 1) + 1) * half))
			if hi <= lo || hi-lo == job.Size {
				continue
			}
			if axis == 0 {
				x, w = lo, hi-lo
			} else {
				y, h = lo, hi-lo
			}
			// One extra texel on either side for the CPU plane tests.
			scale := matrix.Float(job.Size) / matrix.Float(hi-lo+2)
			bias := matrix.Float(job.Size-lo-hi) / matrix.Float(hi-lo+2)
			for col := range 4 {
				m[4*col+axis] = scale*m[4*col+axis] + bias*m[4*col+3]
			}
		}
	}
	var frustum geometry.Frustum
	frustum.ExtractPlanes(m)
	return vk.Rect2D{Offset: vk.Offset2D{X: int32(job.X + x), Y: int32(job.Y + y)},
		Extent: vk.Extent2D{Width: uint32(w), Height: uint32(h)}}, frustum
}

func (a *localAtlasDepth) record(g *GPUDevice, view RenderViewFrame, pass *RenderPassGroup, jobs []localShadowDraw) error {
	slot := g.Painter.currentFrame
	rec := &a.commands[slot]
	if rec.buffer == vk.NullCommandBuffer {
		var err error
		if *rec, err = NewCommandRecorder(g); err != nil {
			return err
		}
	}
	mask := view.LayerMask()
	scratch := &g.Painter.drawScratch
	scratch.begin(len(pass.draws), 0)
	defer clear(scratch.materials)
	defer a.restoreStreams(view.Key())
	g.passes.shadowFailed = false
	var split opaqueSplit
	var shared drawShadowBindings
	for i := range pass.draws {
		draw := &pass.draws[i]
		for j := range draw.instanceGroups {
			group := &draw.instanceGroups[j]
			if group.MatchesLayer(mask) {
				a.useLocalStream(group, view.Key())
			}
		}
		mat := g.materialForRenderView(view, draw.material)
		scratch.materials[i] = mat
		// No directional selection: local casters can lie outside every
		// sun cascade and even outside the camera's view.
		scratch.active[i] = g.writeDrawingDescriptors(mat, draw.instanceGroups, nil, LightsForRender{}, &shared, view, mask, &split, i)
	}
	scratch.descriptors.submit(vk.Device(g.LogicalDevice.Handle))
	rec.Begin()
	cmd := rec.buffer
	timing := g.beginGPUTiming(cmd, "local_shadows")
	g.static.record(cmd, pass.renderPass.construction.Name, false)
	g.geometry.compute.record(cmd, slot)
	a.begin.RenderPass = pass.renderPass.atlasLoad
	first := a.depth.Layout == gpu_types.ImageLayoutUndefined
	if first {
		g.TransitionImageLayout(&a.depth, gpu_types.ImageLayoutShaderReadOnlyOptimal, gpu_types.ImageAspectDepthBit, gpu_types.AccessShaderReadBit, rec)
		a.begin.RenderPass = pass.renderPass.Handle
		a.begin.ClearValueCount = 1
		a.begin.PClearValues = &a.clear.ClearValue
	} else {
		// The render pass covers sampling dependencies. Also order the
		// previous frame's stored depth against this frame's load operation.
		const tests = vk.PipelineStageFlags(vc.PipelineStageEarlyFragmentTestsBit | vc.PipelineStageLateFragmentTestsBit)
		rec.imageBarrier = vk.ImageMemoryBarrier{
			SType: vc.StructureTypeImageMemoryBarrier, Image: vk.Image(a.depth.Image.Handle),
			SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
			SubresourceRange: vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vc.ImageAspectDepthBit), LevelCount: 1, LayerCount: 1},
			OldLayout:        vc.ImageLayoutShaderReadOnlyOptimal, NewLayout: vc.ImageLayoutShaderReadOnlyOptimal,
			SrcAccessMask: vk.AccessFlags(vc.AccessDepthStencilAttachmentWriteBit),
			DstAccessMask: vk.AccessFlags(vc.AccessDepthStencilAttachmentReadBit | vc.AccessDepthStencilAttachmentWriteBit),
		}
		vk.CmdPipelineBarrier(cmd, tests, tests, 0, 0, nil, 0, nil, 1, &rec.imageBarrier)
	}
	vk.CmdBeginRenderPass(cmd, &a.begin, vc.SubpassContentsInline)
	a.begin.ClearValueCount, a.begin.PClearValues = 0, nil
	for i := range jobs {
		job := &jobs[i]
		var frustum geometry.Frustum
		a.rect.Rect, frustum = job.repair(first)
		if !first {
			vk.CmdClearAttachments(cmd, 1, &a.clear, 1, &a.rect)
		}
		a.viewport = vk.Viewport{X: float32(job.X), Y: float32(job.Y), Width: float32(job.Size), Height: float32(job.Size), MaxDepth: 1}
		vk.CmdSetViewport(cmd, 0, 1, &a.viewport)
		vk.CmdSetScissor(cmd, 0, 1, &a.rect.Rect)
		// Negative push values address matrices in local light storage.
		a.push = ^job.Offset
		for j := range pass.draws {
			if !scratch.active[j] {
				continue
			}
			groups := pass.draws[j].instanceGroups
			for k := range groups {
				group := &groups[k]
				s := group.viewStates[view.Key()]
				if s != nil && group.MatchesLayer(mask) && s.localShadowVisible(group, frustum) {
					g.renderInstanceRange(cmd, groups[k:k+1], scratch.materials[j].Shader, unsafe.Pointer(&a.push), view, mask, 0, 0)
				}
			}
		}
	}
	vk.CmdEndRenderPass(cmd)
	timing.end()
	rec.End()
	g.Painter.forceQueueCommand(*rec, false)
	if g.passes.shadowFailed {
		return errors.New("local shadow caster preparation failed")
	}
	return nil
}
