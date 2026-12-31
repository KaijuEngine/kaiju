package rendering

import (
	"os"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Select at resource creation, like the legacy stationary history mode.
func currentDepthEnabled() bool {
	mode := os.Getenv("KAIJU_HIZ_CURRENT")
	return mode == "1" || mode == "adaptive"
}

// The compute read barrier expects a stored, single-layer depth image in
// attachment layout. Also check this for custom passes that explicitly set
// the sampled usage bit and bypass the automatic upgrade below.
func (a *RenderPassAttachmentDescriptionCompiled) storedOpaqueDepth() bool {
	return a.IsDepthFormat() && a.Samples == gpu_types.SampleCount1Bit &&
		a.StoreOp == gpu_types.AttachmentStoreOpStore && a.FinalLayout == gpu_types.ImageLayoutDepthStencilAttachmentOptimal &&
		a.Image.LayerCount == 1 && a.Image.MipLevels == 1 && a.Image.Tiling == gpu_types.ImageTilingOptimal &&
		a.Image.Aspect == gpu_types.ImageAspectDepthBit
}

// Reduced VFX, depth collisions and the optional depth pyramid all need
// nearest sampling. Determine support before registering these consumers.
func configureOpaqueDepth(g *GPUDevice, a *RenderPassAttachmentDescriptionCompiled) (enablePyramid bool) {
	if g == nil || !g.PhysicalDevice.IsValid() || !a.storedOpaqueDepth() {
		return false
	}
	if g.PhysicalDevice.FormatProperties(a.Format).OptimalTilingFeatures&gpu_types.FormatFeatureSampledImageBit == 0 {
		return false
	}
	a.Image.Usage |= gpu_types.ImageUsageSampledBit
	a.Image.Filter = gpu_types.FilterNearest
	return (currentDepthEnabled() || os.Getenv("KAIJU_HIZ") == "1") && g.PhysicalDevice.FindGraphicsFamiliy().IsCompute
}

type gpuDepthPyramid struct {
	roots                 rootOcclusion
	static, verify, tried bool
	adaptive              bool
	schedule              occlusionSchedule
	shader                *Shader
	pool                  gpu_types.DescriptorPool
	sets                  [maxFramesInFlight]gpu_types.DescriptorSet
	frames                [maxFramesInFlight]depthFrame
}

// One scratch record per fenced descriptor set. Residency changes can
// invalidate the depth pyramid even during a fully warmed camera traversal.
type depthDescriptor struct {
	info  [1]vk.DescriptorBufferInfo
	write vk.WriteDescriptorSet
}

func (d *depthDescriptor) bind(g *GPUDevice, set vk.DescriptorSet, buffer gpu_types.Buffer, size int) {
	info := bufferInfo(vk.Buffer(buffer.Handle), vk.DeviceSize(size))
	if d.info[0] == info && d.write.DstSet == set {
		return
	}
	d.info[0] = info
	d.write = prepareSetWriteBuffer(set, d.info[:], 2, vc.DescriptorTypeStorageBuffer)
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &d.write, 0, nil)
}

type depthKey struct {
	reversedZ          bool
	view               *RenderView
	mask               RenderLayerMask
	width, height      int
	camera, projection matrix.Mat4
	revision           uint64
}

// Keep the push layout shared by all three culling kernels. Widths use
// only the low 31 bits. The pyramid itself stores raw min/max in either mode.
func (k depthKey) packedWidth() uint32 {
	width := uint32(k.width)
	if k.reversedZ {
		width |= 1 << 31
	}
	return width
}

func depthViewKey(v RenderViewFrame, width, height int, reversed bool) (depthKey, bool) {
	// The static history assumes exactly the same raster projection.
	if v.Options.TemporalAA {
		return depthKey{}, false
	}
	return rasterDepthKey(v, width, height, reversed)
}

func rasterDepthKey(v RenderViewFrame, width, height int, reversed bool) (depthKey, bool) {
	if v.Target() != nil || v.Name() != DefaultRenderViewName {
		return depthKey{}, false
	}
	return opaqueDepthKey(v, width, height, reversed)
}

// The perspective Stage pane renders opaque geometry into the shared
// attachment before copying the result to its target. Only its current
// prepass is usable. Never publish a target as main-camera history.
func (v RenderViewFrame) stageRootDepth() bool {
	return v.Target() != nil && v.Name() == "stage-main" && v.Options.viewportDisplay() != nil &&
		!v.Options.UIIsolation && !v.Options.NativeUI
}

func opaqueDepthKey(v RenderViewFrame, width, height int, reversed bool) (depthKey, bool) {
	if !v.IsEnabled() || v.ViewMode() != RenderViewModeNormal || width < 1 || height < 1 ||
		v.View == nil || v.View.GeometryView() != GeometryShaded || v.View.GeometryFrozen() {
		return depthKey{}, false
	}
	cam, ok := v.Camera().(*cameras.SnapshotCamera)
	if !ok || cam == nil {
		return depthKey{}, false
	}
	return depthKey{
		view: v.View, mask: v.LayerMask(), width: width, height: height,
		camera: cam.View(), projection: rasterProjection(cam, reversed),
		reversedZ: reversed, revision: v.Options.temporalRevision,
	}, true
}

func (k *depthKey) useRaster(area vk.Rect2D, size vk.Extent2D) bool {
	if area.Offset != (vk.Offset2D{}) || area.Extent != size || size.Width == 0 || size.Height == 0 ||
		size.Width > uint32(k.width) || size.Height > uint32(k.height) {
		return false
	}
	k.width, k.height = int(size.Width), int(size.Height)
	return true
}

type depthFrame struct {
	key                        depthKey
	feedback                   occlusionFeedback
	block                      *geometryBlock
	bytes                      int
	recorded, submitted, ready bool
	set                        vk.DescriptorSet
	images                     [1]vk.DescriptorImageInfo
	buffers                    [1]vk.DescriptorBufferInfo
	writes                     [2]vk.WriteDescriptorSet
	imageBarrier               vk.ImageMemoryBarrier
	barrier                    vk.MemoryBarrier
	push                       [4]uint32
}

func (p *gpuDepthPyramid) submitted(g *GPUDevice) {
	f := &p.frames[g.Painter.currentFrame]
	f.submitted = f.recorded
}

// The owning frame fence has signaled. Never consume another slot's
// results, or history from a recorded command that wasn't submitted.
func (p *gpuDepthPyramid) beginFrame(g *GPUDevice) {
	f := &p.frames[g.Painter.currentFrame]
	if p.adaptive {
		p.schedule.consume(f)
	} else if len(f.feedback.roots) != 0 {
		// The slot's coherent commands are still mapped until compute.beginFrame.
		p.schedule.consumeRoots(f, g.geometry.compute.frames[g.Painter.currentFrame].words)
	}
	f.ready = f.submitted
	f.submitted, f.recorded = false, false
}

// Even an unmoving scene can change silhouettes after a page replacement.
// Retire all histories, including pending slots, without waiting on a fence.
func (p *gpuDepthPyramid) invalidate() {
	// Adaptive scheduling only reads count feedback. A streaming upload
	// invalidates depth history but can't invalidate completed work counts.
	if p.adaptive {
		return
	}
	for i := range p.frames {
		f := &p.frames[i]
		f.ready, f.submitted = false, false
	}
}

// A target view or shadow can record a dispatch before the main camera.
// Bind its slot's depth buffer up front, but only enable tests when the
// complete view key matches. A resized target can replace the allocation.
func (g *GPUDevice) depthBinding() *depthFrame {
	p := &g.geometry.depthPyramid
	f := &p.frames[g.Painter.currentFrame]
	if !p.static || !f.ready || f.recorded || f.block == nil {
		return nil
	}
	ext := g.LogicalDevice.SwapChain.renderExtent()
	if f.key.width == int(ext.Width()) && f.key.height == int(ext.Height()) {
		return f
	}
	return nil
}

// The stationary hierarchy covers the whole depth attachment. A reduced
// raster only writes its upper-left rectangle, even with temporal AA off.
func (g *GPUDevice) fullDepthRaster(view *RenderView, width, height int) bool {
	if u := g.globalUniformsForView(view); u != nil {
		full := vk.Extent2D{Width: uint32(width), Height: uint32(height)}
		return u.sceneRasterExtent(full) == full
	}
	return true
}

func (g *GPUDevice) depthHistory(v RenderViewFrame) *depthFrame {
	if f := g.depthBinding(); f != nil {
		key, ok := depthViewKey(v, f.key.width, f.key.height, g.reversedZ)
		if ok && f.key == key && g.fullDepthRaster(v.Key(), key.width, key.height) {
			return f
		}
	}
	return nil
}

// Used by the optional CPU vs GPU verification path only. Normal runs keep
// the pyramid entirely on the GPU.
func (f *depthFrame) occluded(center matrix.Vec3, radius matrix.Float) bool {
	if f == nil || f.block == nil || f.bytes == 0 || len(f.block.mapped) < f.bytes {
		return false
	}
	limits := unsafe.Slice((*depthInterval)(unsafe.Pointer(&f.block.mapped[0])), f.bytes/8)
	k := &f.key
	return depthOccluded(limits, k.width, k.height, center, radius, matrix.Mat4Multiply(k.camera, k.projection), k.reversedZ)
}

func (p *gpuDepthPyramid) init(g *GPUDevice) {
	p.tried = true
	p.adaptive = os.Getenv("KAIJU_HIZ_CURRENT") == "adaptive"
	p.static = !currentDepthEnabled() && os.Getenv("KAIJU_HIZ_STATIC") == "1"
	p.verify = os.Getenv("KAIJU_VERIFY_GEOMETRY") == "1"
	const path = "depth_pyramid.comp.spv"
	if g.Painter.caches == nil || !g.Painter.caches.AssetDatabase().Exists(path) {
		return
	}
	shader := newBuiltinComputeShader(path)
	if g.CreateShader(shader, g.Painter.caches.AssetDatabase()) != nil {
		g.destroyShaderHandleImpl(shader.RenderId)
		return
	}
	sets, pool, err := g.createDescriptorSet(shader.RenderId.descriptorSetLayout, 0)
	if err != nil {
		g.destroyShaderHandleImpl(shader.RenderId)
		return
	}
	p.shader, p.sets, p.pool = shader, sets, pool
}

func (p *gpuDepthPyramid) destroy(g *GPUDevice) {
	p.roots.destroy(g)
	if p.shader != nil {
		gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(p.pool, validDescriptorSets(p.sets))
		g.destroyShaderHandleImpl(p.shader.RenderId)
	}
	for i := range p.frames {
		if b := p.frames[i].block; b != nil {
			b.destroy(g)
		}
	}
	*p = gpuDepthPyramid{}
}

func (p *gpuDepthPyramid) record(g *GPUDevice, cmd vk.CommandBuffer, pass *RenderPass, view RenderViewFrame) {
	if !pass.construction.depthPyramid || pass.construction.currentDepth {
		return
	}
	if f, tex := p.prepare(g, pass, view); f != nil {
		f.reduce(cmd, &tex.TextureId, &p.shader.RenderId, p.verify)
	}
}

// Prepare storage and descriptors before choosing a draw phase. Any failure
// leaves all groups on the usual single-pass path. Never read a previous
// slot's depth while deciding visibility for a changing scene.
func (p *gpuDepthPyramid) prepare(g *GPUDevice, pass *RenderPass, view RenderViewFrame) (*depthFrame, *Texture) {
	idx := g.Painter.currentFrame
	f := &p.frames[idx]
	if f.recorded {
		return nil, nil
	}
	tex, ok := pass.findTextureByName("opaque.depth")
	if !ok || !tex.TextureId.IsValid() || !tex.Sampler.IsValid() || !tex.View.IsValid() {
		return nil, nil
	}
	// A history descriptor may have been recorded earlier in this command
	// buffer. Its dimensions already match the swapchain, so only permit
	// replacement when the earlier lookup necessarily failed.
	ext := g.LogicalDevice.SwapChain.renderExtent()
	var key depthKey
	stage := pass.construction.rootDepth && view.stageRootDepth()
	if stage {
		key, ok = opaqueDepthKey(view, tex.Width, tex.Height, g.reversedZ)
	} else {
		key, ok = rasterDepthKey(view, tex.Width, tex.Height, g.reversedZ)
	}
	if !ok || tex.Width != int(ext.Width()) || tex.Height != int(ext.Height()) {
		return nil, nil
	}
	if pass.construction.currentDepth || pass.construction.rootDepth {
		// Use the exact matrices sent to the vertex shader including any
		// temporal jitter. A view can request TAA even when it is unavailable.
		u := g.globalUniformsForView(view.Key())
		if u == nil || u.mapped[idx] == nil {
			return nil, nil
		}
		if stage || u.temporal.upscaling() {
			// Root culling reads this pass only. Its top-left raster can be
			// smaller than the backing image. Never resize a buffer already
			// bound by a history consumer in the same command buffer.
			full := vk.Extent2D{Width: uint32(tex.Width), Height: uint32(tex.Height)}
			if !pass.construction.rootDepth || p.static || !key.useRaster(pass.beginInfo.RenderArea, u.sceneRasterExtent(full)) {
				return nil, nil
			}
		}
		globals := (*GlobalShaderData)(u.mapped[idx])
		key.camera, key.projection = globals.View, globals.Projection
	} else if view.Options.TemporalAA || !g.fullDepthRaster(view.Key(), tex.Width, tex.Height) {
		return nil, nil
	}
	if !p.tried {
		p.init(g)
	}
	if p.shader == nil || !p.sets[idx].IsValid() {
		return nil, nil
	}
	limits := &g.PhysicalDevice.Properties.Limits
	size := depthPyramidElements(key.width, key.height) * 8
	if size <= 0 || uint64(size) > uint64(limits.MaxStorageBufferRange) ||
		uint32((key.width+15)/16) > limits.MaxComputeWorkGroupCount[0] ||
		uint32((key.height+15)/16) > limits.MaxComputeWorkGroupCount[1] {
		return nil, nil
	}
	if (p.adaptive || stage) && p.schedule.bypass(key) {
		g.passes.geometry.Static.DepthBypasses++
		return nil, nil
	}
	if f.block == nil || f.bytes != size {
		if f.block != nil {
			f.block.destroy(g)
		}
		flags := gpu_types.MemoryPropertyDeviceLocalBit
		if p.verify {
			flags = gpu_types.MemoryPropertyHostVisibleBit | gpu_types.MemoryPropertyHostCoherentBit
		}
		f.block = allocateGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit, flags)
		if f.block == nil {
			return nil, nil
		}
		f.bytes = size
	}
	f.key = key
	f.set = vk.DescriptorSet(p.sets[idx].Handle)
	f.images[0] = imageInfoVk(vk.ImageView(tex.View.Handle), vk.Sampler(tex.Sampler.Handle))
	f.buffers[0] = bufferInfo(vk.Buffer(f.block.buffer.Handle), vk.DeviceSize(size))
	f.writes[0] = prepareSetWriteImage(f.set, f.images[:], 0, false)
	f.writes[1] = prepareSetWriteBuffer(f.set, f.buffers[:], 1, vc.DescriptorTypeStorageBuffer)
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 2, &f.writes[0], 0, nil)
	return f, tex
}

func (f *depthFrame) reduce(cmd vk.CommandBuffer, tex *TextureId, shader *ShaderId, verify bool) {
	f.recorded = true
	const tests = vk.PipelineStageFlags(vc.PipelineStageEarlyFragmentTestsBit | vc.PipelineStageLateFragmentTestsBit)
	const compute = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	const depthAccess = vk.AccessFlags(vc.AccessDepthStencilAttachmentReadBit | vc.AccessDepthStencilAttachmentWriteBit)
	aspects := vk.ImageAspectFlags(vc.ImageAspectDepthBit)
	if formatHasStencil(tex.Format) {
		aspects |= vk.ImageAspectFlags(vc.ImageAspectStencilBit)
	}
	ib := &f.imageBarrier
	*ib = vk.ImageMemoryBarrier{
		SType: vc.StructureTypeImageMemoryBarrier, Image: vk.Image(tex.Image.Handle),
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{AspectMask: aspects, LevelCount: 1, LayerCount: 1},
		OldLayout:        vc.ImageLayoutDepthStencilAttachmentOptimal, NewLayout: vc.ImageLayoutShaderReadOnlyOptimal,
		SrcAccessMask: depthAccess, DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit),
	}
	// Wait for both raster depth writes and any compute reads of this
	// frame slot's previous pyramid before reusing its storage.
	vk.CmdPipelineBarrier(cmd, tests|compute, compute, 0, 0, nil, 0, nil, 1, ib)
	layout := vk.PipelineLayout(shader.pipelineLayout.Handle)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(shader.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &f.set, 0, nil)
	f.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit)}
	w, h := uint32(f.key.width), uint32(f.key.height)
	var src, dst uint32
	for {
		f.push = [4]uint32{w, h, src, dst}
		vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, 16, unsafe.Pointer(&f.push))
		w, h = (w+1)/2, (h+1)/2
		vk.CmdDispatch(cmd, (w+7)/8, (h+7)/8, 1)
		if w == 1 && h == 1 {
			break
		}
		vk.CmdPipelineBarrier(cmd, compute, compute, 0, 1, &f.barrier, 0, nil, 0, nil)
		src, dst = dst, dst+w*h
	}
	ib.OldLayout, ib.NewLayout = ib.NewLayout, ib.OldLayout
	ib.SrcAccessMask, ib.DstAccessMask = ib.DstAccessMask, ib.SrcAccessMask
	dest := compute | tests
	if verify {
		dest |= vk.PipelineStageFlags(vc.PipelineStageHostBit)
		f.barrier.DstAccessMask |= vk.AccessFlags(vc.AccessHostReadBit)
	}
	vk.CmdPipelineBarrier(cmd, compute, dest, 0, 1, &f.barrier, 0, nil, 1, ib)
}
