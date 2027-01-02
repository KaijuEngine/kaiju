/******************************************************************************/
/* gpu_device_drawing_vulkan.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"encoding/binary"
	"log/slog"
	"slices"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// Split the original draw sequence at one boundary. Reordering even opaque
// groups changes depth ties and can move cutouts across blended draws.
type opaqueSplit struct {
	pass        *RenderPass
	frame       *depthFrame
	depth       *Texture
	occluders   bool
	draw, group int
}

func (s *opaqueSplit) candidate(g *GPUDevice, view RenderViewFrame, group *DrawInstanceGroup, drawIndex, groupIndex int) *depthFrame {
	if s.pass == nil {
		return nil
	}
	if !group.currentDepthCandidate() {
		s.occluders = true
		return nil
	}
	if !s.occluders {
		return nil
	}
	if s.frame == nil {
		s.frame, s.depth = g.geometry.depthPyramid.prepare(g, s.pass, view)
		s.draw, s.group = drawIndex, groupIndex
		if s.frame == nil {
			s.pass = nil
		}
	}
	return s.frame
}

// Run the same full-cascade virtual geometry cuts as a redraw. Their
// feedback keeps page requests and last-use ages current even if the
// memory budget cannot accommodate the requested detail for many frames.
func (g *GPUDevice) refreshShadowFeedback(view RenderViewFrame, pass *RenderPassGroup, lights LightsForRender) bool {
	r := pass.renderPass
	frame := g.Painter.currentFrame
	if view.Target() != nil {
		if err := r.useViewCommandSet(g, frame); err != nil {
			return false
		}
		defer r.useDefaultCommandSet()
	} else {
		r.useDefaultCommandSet()
	}
	for i := range pass.draws {
		groups := pass.draws[i].instanceGroups
		for j := range groups {
			group := &groups[j]
			if group.static != nil || group.destroyed || !group.MatchesLayer(view.LayerMask()) || group.Mesh.virtual == nil {
				continue
			}
			// staticShadowKey already verified the captured state. No
			// instance or material buffers are read by the selector.
			s := group.viewStates[view.Key()]
			if s.frameData.visibleCount > 0 {
				s.visibleCount = s.frameData.visibleCount
				s.geometry.models = s.frameData.models
				g.prepareGeometry(group, s, view, lights, true)
			}
		}
	}
	compute := &g.geometry.compute
	if len(compute.frames[frame].jobs) != 0 {
		r.frame = frame
		cmd := r.activePrimaryCommand()
		cmd.Begin()
		timing := g.beginGPUTiming(cmd.buffer, r.construction.Name)
		compute.record(cmd.buffer, frame)
		timing.end()
		cmd.End()
		g.Painter.forceQueueCommand(*cmd, false)
	}
	return true
}

// Native UI views use a single compatible color attachment. Its framebuffer
// lives exactly as long as the target image, independent of the swapchain size.
type uiAttachment struct {
	color  *Texture
	buffer gpu_types.FrameBuffer
}

func (t *RenderTarget) uiAttachment(g *GPUDevice, pass *RenderPass) (uiAttachment, error) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	color := t.outputs[RenderTargetOutputColor]
	if color == nil || !color.IsValid() {
		return uiAttachment{}, ErrRenderTargetNotRealized
	}
	if !t.uiBuffer.IsValid() {
		fb, err := g.CreateFrameBuffer(pass, []gpu_types.ImageView{color.View}, int32(color.Width), int32(color.Height))
		if err != nil {
			return uiAttachment{}, err
		}
		t.uiBuffer = fb
	}
	return uiAttachment{color, t.uiBuffer}, nil
}

// Depth reduction must cover exactly the pixels written by the opaque pass.
// A pane's output dimensions can differ from all three of these extents.
func (s *globalUniformBufferSet) sceneRasterExtent(full vk.Extent2D) vk.Extent2D {
	if s.targetSubrect {
		return vk.Extent2D{Width: uint32(s.raster[0]), Height: uint32(s.raster[1])}
	}
	if s.temporal.upscaling() {
		return s.temporal.rasterExtent()
	}
	return full
}

func (g *GPUDevice) renderPassExtent(view *RenderView, pass *RenderPassDataCompiled, ext vk.Extent2D) vk.Extent2D {
	switch pass.Name {
	case "opaque", "transparent", "vfx_additive", distortionPass, reducedPass, "combine", "gizmo_overlay":
	default:
		// A shared depth attachment uses the same pixel coordinates as opaque.
		// Sampling depth as input alone does not constrain the viewport.
		if !pass.SkipCombine || pass.Width != 0 || pass.Height != 0 || len(pass.SubpassDescriptions) == 0 {
			return ext
		}
		refs := pass.SubpassDescriptions[0].DepthStencilAttachment
		if len(refs) != 1 || refs[0].Attachment >= uint32(len(pass.AttachmentDescriptions)) ||
			pass.AttachmentDescriptions[refs[0].Attachment].Image.ExistingImage != "opaque.depth" {
			return ext
		}
	}
	// Temporal reconstruction returns to the full composite extent.
	// A direct offscreen view keeps its rectangle through the final blit.
	if state := g.globalUniformsForView(view); state != nil {
		if state.targetSubrect || (pass.Name != "combine" && pass.Name != "gizmo_overlay") {
			return state.sceneRasterExtent(ext)
		}
	}
	return ext
}

func (g *GPUDevice) drawImpl(renderPass *RenderPass, drawings []ShaderDraw, lights LightsForRender, shadows []TextureId, view RenderViewFrame, layerMask RenderLayerMask) {
	defer tracing.NewRegion("GPUDevice.drawImpl").End()
	if view.Target() != nil {
		if err := renderPass.useViewCommandSet(g, g.Painter.currentFrame); err != nil {
			slog.Error("failed to create render target draw command set", "renderPass", renderPass.construction.Name, "error", err)
			return
		}
		defer renderPass.useDefaultCommandSet()
	} else {
		renderPass.useDefaultCommandSet()
	}
	scratch := &g.Painter.drawScratch
	scratch.begin(len(drawings), len(renderPass.construction.ImageClears))
	doDrawings, viewMaterials := scratch.active, scratch.materials
	defer clear(viewMaterials)
	var split opaqueSplit
	if renderPass.continuation != 0 && renderPass.construction.currentDepth {
		split.pass = renderPass
	}
	shared := drawShadowBindings{shadows: shadows}
	if cascade, ok := shadowCascadeIndex(renderPass.construction.Name); ok {
		if light := lights.directionalShadowLightIndex(); light >= 0 {
			shared.directional = true
			area := g.passes.shadowUpdate
			if area.w == 0 {
				area = g.passes.shadowCoverage
			}
			shared.casters.shadowFrusta(lights.Lights[light].lightSpaceMatrix[cascade], area)
		}
	}
	for i := range drawings {
		d := &drawings[i]
		viewMaterials[i] = g.materialForRenderView(view, d.material)
		doDrawings[i] = g.writeDrawingDescriptors(viewMaterials[i], d.instanceGroups, renderPass.drawInputs, lights, &shared, view, layerMask, &split, i)
	}
	if len(g.static.late) == 0 {
		split.draw = len(drawings)
	} else if g.geometry.depthPyramid.adaptive {
		// A later bypass can move every late chunk into the early queue.
		// Reserve the combined capacity during scene warmup.
		g.static.jobs = slices.Grow(g.static.jobs, len(g.static.late))
	}
	scratch.descriptors.submit(vk.Device(g.LogicalDevice.Handle))
	extent := g.LogicalDevice.SwapChain.renderExtent()
	w := extent.Width()
	h := extent.Height()
	if renderPass.construction.Width > 0 {
		w = int32(renderPass.construction.Width)
	}
	if renderPass.construction.Height > 0 {
		h = int32(renderPass.construction.Height)
	}
	ext := vk.Extent2D{
		Width:  uint32(w),
		Height: uint32(h),
	}
	ext = g.renderPassExtent(view.Key(), &renderPass.construction, ext)
	clears := scratch.clears
	for i := range renderPass.construction.ImageClears {
		c := &renderPass.construction.ImageClears[i]
		if c.IsDepth {
			clears[i].SetDepthStencil(c.Depth, c.Stencil)
		} else if i == 0 && renderPass.construction.Name == "opaque" && (view.hasSky() || view.Options.viewportDisplay() != nil) {
			// Uncovered HDR pixels must contribute no light before OIT
			// resolves against them and the compositor supplies the sky.
			clears[i] = vk.ClearValue{}
		} else if bg := view.Options.WorldBackground; i == 0 && renderPass.construction.Name == "opaque" && bg[3] > 0 {
			clears[i].SetColor(bg[:])
		} else {
			clears[i].SetColor([]float32{c.R, c.G, c.B, c.A})
		}
	}
	if renderPass.construction.Name == reducedPass {
		renderPass.reduction.prepare(drawings, view, ext, g.reversedZ)
	}
	var attachment uiAttachment
	if view.Options.NativeUI {
		var err error
		attachment, err = view.Target().uiAttachment(g, renderPass)
		if err != nil {
			slog.Error("preparing isolated UI framebuffer", "error", err)
			return
		}
		ext = vk.Extent2D{Width: uint32(attachment.color.Width), Height: uint32(attachment.color.Height)}
	}
	renderPass.beginSubpass(g, ext, clears, &g.geometry.compute, attachment)
	if g.passes.base == nil && g.passes.shadowEyeOverride && g.static.casters.recording.enqueue(g, renderPass, drawings, view, layerMask) {
		// Reserve the primary's place in submission order now. The render
		// thread closes it after joining the independent depth recorders.
		g.Painter.forceQueueCommand(*renderPass.activePrimaryCommand(), false)
		return
	}
	if renderPass.construction.Name == "ui_css" {
		g.renderOrderedUI(renderPass.activeSecondaryCommand().buffer, drawings, viewMaterials, doDrawings, view, layerMask, ext)
		renderPass.ExecuteSecondaryCommands()
	} else {
		shadow := renderPass.IsShadowPass()
		if shadow {
			scratch.cascade, _ = shadowCascadeIndex(renderPass.construction.Name)
		}
		record := func(cmd vk.CommandBuffer, late bool) {
			start, end := 0, min(split.draw+1, len(drawings))
			if late {
				start, end = split.draw, len(drawings)
			}
			for i := start; i < end; i++ {
				if !doDrawings[i] {
					continue
				}
				d := &drawings[i]
				groups := d.instanceGroups
				if i == split.draw {
					if late {
						groups = groups[split.group:]
					} else {
						groups = groups[:split.group]
					}
					if len(groups) == 0 {
						continue
					}
				}
				shader := viewMaterials[i].Shader
				push := d.pushConstantData
				if shadow {
					push = unsafe.Pointer(&scratch.cascade)
				}
				if renderPass.queries.slot != nil {
					class := renderPass.statisticsClass(shader, shadow, late)
					if g.profileJungleDraw(&renderPass.queries, class, cmd, groups, shader, push, view, layerMask) {
						continue
					}
					renderPass.queries.selectClass(cmd, class)
				}
				g.renderInstanceRange(cmd, groups, shader, push, view, layerMask, 0, 0)
			}
			renderPass.queries.selectClass(cmd, noDrawClass)
		}
		var roots *rootOcclusion
		if renderPass.construction.Name == "opaque" && split.frame == nil && view.ViewMode() == RenderViewModeNormal {
			if renderPass.construction.rootDepth && renderPass.continuation != 0 && (view.Target() == nil || view.stageRootDepth()) {
				roots = &g.geometry.depthPyramid.roots
				roots.candidates = roots.candidates[:0]
				roots.hasDepth = false
			}
			if renderPass.queries.slot != nil {
				renderPass.queries.selectClass(renderPass.activeSecondaryCommand().buffer, earlySolid)
			}
			g.drawOccluders(renderPass.activeSecondaryCommand().buffer, view, drawings, scratch, layerMask, roots)
		}
		base := g.passes.base
		if base != nil {
			scratch.subset = baseCasters
			if base.reuse {
				scratch.subset = liveCasters
			}
		}
		if roots != nil && roots.prepare(g, renderPass, view) {
			record(renderPass.beginContinuation(), false)
		} else if base != nil && shadow {
			record(renderPass.activePrimaryCommand().buffer, false)
		} else {
			record(renderPass.activeSecondaryCommand().buffer, false)
			renderPass.ExecuteSecondaryCommands()
		}
		if base != nil && !base.reuse {
			scratch.subset = liveCasters
			record(base.beginLive(renderPass), false)
		}
		scratch.subset = allCasters
		if len(g.static.late) != 0 {
			// Finish storing the actual occluders before consuming their
			// depth. Keep both phases inside the opaque GPU timing interval.
			cmd := renderPass.activePrimaryCommand().buffer
			vk.CmdEndRenderPass(cmd)
			renderPass.nextOpaqueTiming(g, cmd, "opaque-depth")
			pyramid := &g.geometry.depthPyramid
			pyramid.trackSplit(split.frame, g.static.late, &g.passes.geometry.Static)
			split.frame.reduce(cmd, &split.depth.TextureId, &pyramid.shader.RenderId, pyramid.verify)
			renderPass.nextOpaqueTiming(g, cmd, "opaque-cull")
			g.static.recordLate(cmd)
			renderPass.nextOpaqueTiming(g, cmd, "opaque-late")
			record(renderPass.beginContinuation(), true)
		}
		if patches := &g.passes.shadowPatches; shadow && patches.count > 1 {
			for _, patch := range patches.patches[1:patches.count] {
				record(renderPass.beginNextShadowPatch(patch, clears), false)
			}
		}
	}
	for i := range renderPass.subpasses {
		s := &renderPass.subpasses[i]
		renderPass.beginNextSubpass(g, ext, clears, nil)
		cmd := renderPass.activeSubpassCommand(i)
		vk.CmdBindPipeline(cmd.buffer, vulkan_const.PipelineBindPointGraphics,
			vk.Pipeline(s.shader.RenderId.graphicsPipeline.Handle))
		set := vk.DescriptorSet(renderPass.activeSubpassDescriptorSet(i, g.Painter.currentFrame).Handle)
		for j, idx := range s.sampledImages {
			t := &renderPass.textures[idx].TextureId
			kind := vulkan_const.DescriptorTypeInputAttachment
			if renderPass.construction.Name == reducedPass {
				kind = vulkan_const.DescriptorTypeCombinedImageSampler
			}
			infos := scratch.descriptors.addImages(set, uint32(j), kind, 1)
			infos[0] = imageInfoVk(vk.ImageView(t.View.Handle), vk.Sampler(t.Sampler.Handle))
		}
		if renderPass.construction.Name == reducedPass {
			scratch.descriptors.addImages(set, 2, vulkan_const.DescriptorTypeCombinedImageSampler, 1)[0] = renderPass.drawInputs[0]
			writePushConstants(s.shader, cmd.buffer, vk.PipelineLayout(s.shader.RenderId.pipelineLayout.Handle), (&pushWords{}).data(&vfxReductionLayout, unsafe.Pointer(&renderPass.reduction.push)))
		}
		scratch.descriptors.submit(vk.Device(g.LogicalDevice.Handle))
		scratch.bindSet(cmd.buffer, vk.PipelineLayout(s.shader.RenderId.pipelineLayout.Handle), set)
		mid := &s.renderQuad.MeshId
		scratch.bindVertex(cmd.buffer, 0, vk.Buffer(mid.vertexBuffer.Handle), 0)
		vk.CmdBindIndexBuffer(cmd.buffer, vk.Buffer(mid.indexBuffer.Handle), 0, vulkan_const.IndexTypeUint32)
		vk.CmdDrawIndexed(cmd.buffer, mid.indexCount, 1, 0, 0, 0)
		renderPass.ExecuteSecondaryCommands()
	}
	renderPass.finishSubpasses(g, view, attachment.color)
	if attachment.color != nil {
		view.finishUI()
	}
	if renderPass.construction.Name == "transparent" && slices.Contains(doDrawings, true) {
		if s := g.globalUniformsForView(view.Key()); s != nil && s.temporal != nil && s.temporal.active {
			s.temporal.captureReveal(renderPass)
		}
	}
	// Preserve the compiled order within each view. Moving all shadows ahead
	// of all views lets later cameras overwrite earlier cameras' shadow maps.
	// Resource uploads still run in the earlier transfer stage.
	g.Painter.forceQueueCommand(*renderPass.activePrimaryCommand(), false)
}

func colorBlitRegion(src *TextureId, dstWidth, dstHeight int32) (vk.ImageBlit, bool) {
	if src.Width <= 0 || src.Height <= 0 || dstWidth <= 0 || dstHeight <= 0 {
		return vk.ImageBlit{}, false
	}
	layers := vk.ImageSubresourceLayers{
		AspectMask: vk.ImageAspectFlags(vulkan_const.ImageAspectColorBit),
		LayerCount: 1,
	}
	region := vk.ImageBlit{SrcSubresource: layers, DstSubresource: layers}
	region.SrcOffsets[1] = vk.Offset3D{X: int32(src.Width), Y: int32(src.Height), Z: 1}
	region.DstOffsets[1] = vk.Offset3D{X: dstWidth, Y: dstHeight, Z: 1}
	return region, true
}

func presentationFilter(view RenderViewFrame) vulkan_const.Filter {
	if cameras.LayoutOf(view.Camera()).Active() {
		return vulkan_const.FilterNearest
	}
	return vulkan_const.FilterLinear
}

func (g *GPUDevice) blitTargetsImpl(passes []*RenderPass, view RenderViewFrame) {
	defer tracing.NewRegion("GPUDevice.blitTargetsImpl").End()
	frame := g.Painter.currentFrame
	idxSF := g.Painter.imageIndex[frame]
	swapChain := &g.LogicalDevice.SwapChain
	if !swapChain.IsValid() || idxSF >= uint32(len(swapChain.Images)) || !swapChain.Images[idxSF].IsValid() {
		return
	}
	combined := g.prepCombinedTargets(passes, view)
	img := g.combineTargets(combined, view)
	if img == nil {
		return
	}
	r := view.GameArea
	swapChain.presentNearest = presentationFilter(view) == vulkan_const.FilterNearest
	swapChain.fittedActive = false
	if !r.Empty() && swapChain.fitted == nil {
		var err error
		swapChain.fitted, err = newRenderTargetColorTexture(g, RenderTargetOptions{Name: "game-output", ColorFormat: img.Format}, img.Width, img.Height)
		if err != nil {
			slog.Error("creating fitted game output", "error", err)
			return
		}
	}
	cmd := &g.Painter.blitCmds[frame]
	cmd.Begin()
	defer cmd.End()
	defer g.beginGPUTiming(cmd.buffer, "blit").end()
	g.Painter.forceQueueCommand(*cmd, false)
	defer g.cleanupCombined(cmd, combined)

	region, ok := colorBlitRegion(img, swapChain.Extent.Width(), swapChain.Extent.Height())
	if !ok || !img.IsValid() {
		return
	}

	g.TransitionImageLayout(&swapChain.Images[idxSF],
		gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit,
		gpu_types.AccessTransferWriteBit, cmd)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutTransferSrcOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessTransferReadBit, cmd)
	source := img
	if !r.Empty() && r.Max.X <= img.Width && r.Max.Y <= img.Height {
		// Retain the exact presented image for screenshots, including the bars.
		dst := &swapChain.fitted.TextureId
		g.TransitionImageLayout(dst, gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit, gpu_types.AccessTransferWriteBit, cmd)
		black := vk.ClearColorValue{3: 0x3f800000}
		sub := vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vulkan_const.ImageAspectColorBit), LevelCount: 1, LayerCount: 1}
		vk.CmdClearColorImage(cmd.buffer, vk.Image(dst.Image.Handle), dst.Layout.ToVulkan(), &black, 1, &sub)
		transfer := vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit)
		write := vk.AccessFlags(vulkan_const.AccessTransferWriteBit)
		barrier := vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier, SrcAccessMask: write, DstAccessMask: write}
		vk.CmdPipelineBarrier(cmd.buffer, transfer, transfer, 0, 1, &barrier, 0, nil, 0, nil)
		fitted := region
		fitted.DstOffsets[0] = vk.Offset3D{X: int32(r.Min.X), Y: int32(r.Min.Y)}
		fitted.DstOffsets[1] = vk.Offset3D{X: int32(r.Max.X), Y: int32(r.Max.Y), Z: 1}
		vk.CmdBlitImage(cmd.buffer, vk.Image(img.Image.Handle), img.Layout.ToVulkan(), vk.Image(dst.Image.Handle), dst.Layout.ToVulkan(), 1, &fitted, presentationFilter(view))
		g.TransitionImageLayout(dst, gpu_types.ImageLayoutTransferSrcOptimal, gpu_types.ImageAspectColorBit, gpu_types.AccessTransferReadBit, cmd)
		source = dst
		swapChain.fittedActive = true
	}
	g.Painter.drawScratch.blit = region
	vk.CmdBlitImage(cmd.buffer, vk.Image(source.Image.Handle), source.Layout.ToVulkan(),
		vk.Image(swapChain.Images[idxSF].Image.Handle), vulkan_const.ImageLayoutTransferDstOptimal,
		1, &g.Painter.drawScratch.blit, presentationFilter(view))
	g.TransitionImageLayout(img, gpu_types.ImageLayoutColorAttachmentOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)
	g.TransitionImageLayout(&swapChain.Images[idxSF], gpu_types.ImageLayoutPresentSrc,
		gpu_types.ImageAspectColorBit, gpu_types.AccessTransferWriteBit, cmd)
}

func (g *GPUDevice) blitTargetsToRenderTargetImpl(passes []*RenderPass, target *RenderTarget, view RenderViewFrame) {
	if view.Options.NativeUI {
		return // The UI pass rendered into the target itself.
	}
	defer tracing.NewRegion("GPUDevice.blitTargetsToRenderTargetImpl").End()
	if err := target.ensureRealized(g); err != nil {
		slog.Error("failed to realize render target", "target", target.Name(), "error", err)
		return
	}
	targetTexture, err := target.Texture(RenderTargetOutputColor)
	if err != nil {
		slog.Error("failed to resolve render target color output", "target", target.Name(), "error", err)
		return
	}
	var combined *combinedTargetDrawEntry
	var img *TextureId
	if view.Options.UIIsolation && len(passes) == 1 {
		if color := passes[0].SelectOutputAttachment(g); color != nil {
			img = &color.TextureId
		}
	} else {
		combined = g.prepCombinedTargets(passes, view)
		img = g.combineTargets(combined, view)
	}
	if img == nil {
		return
	}
	cmd, err := g.Painter.nextTargetBlitCommand(g)
	if err != nil {
		slog.Error("failed to create render target blit command", "target", target.Name(), "error", err)
		return
	}
	defer cmd.End()
	defer g.beginGPUTiming(cmd.buffer, "blit").end()
	g.Painter.forceQueueCommand(*cmd, false)
	defer g.cleanupCombined(cmd, combined)
	region, ok := colorBlitRegion(img, int32(targetTexture.Width), int32(targetTexture.Height))
	if !ok || !img.IsValid() || !targetTexture.TextureId.IsValid() {
		return
	}
	if state := g.globalUniformsForView(view.Key()); state != nil && state.targetSubrect {
		region.SrcOffsets[1].X, region.SrcOffsets[1].Y = int32(state.raster[0]), int32(state.raster[1])
	}
	g.TransitionImageLayout(&targetTexture.TextureId,
		gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit,
		gpu_types.AccessTransferWriteBit, cmd)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutTransferSrcOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessTransferReadBit, cmd)
	g.Painter.drawScratch.blit = region
	vk.CmdBlitImage(cmd.buffer, vk.Image(img.Image.Handle), img.Layout.ToVulkan(),
		vk.Image(targetTexture.Image.Handle), vulkan_const.ImageLayoutTransferDstOptimal,
		1, &g.Painter.drawScratch.blit, presentationFilter(view))
	targetTexture.contentRevision++
	g.TransitionImageLayout(img, gpu_types.ImageLayoutColorAttachmentOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)
	g.TransitionImageLayout(&targetTexture.TextureId, gpu_types.ImageLayoutShaderReadOnlyOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessShaderReadBit, cmd)
}

func (group *DrawInstanceGroup) retireEmptyStatic(retire func(*DrawInstanceViewState)) {
	if (group.static != nil || group.spriteBatch) && group.IsEmpty() {
		for _, state := range group.viewStates {
			retire(state)
		}
		group.viewStates = nil
		group.static = nil
		group.destroyed = true
	}
}

// A pass's receivers all use the same shadow and cube arrays. Resolve and
// hash them once on first use, before extending the signature per group.
type drawShadowBindings struct {
	directional bool
	casters     casterFrusta
	shadows     []TextureId
	fallback    [2]vk.DescriptorImageInfo
	images      [2][MaxLocalLights]vk.DescriptorImageInfo
	signature   DescriptorWriteSignature
	ready       bool
	static      staticPassInputs
}

func (b *drawShadowBindings) prepare(fallback, cube *TextureId) {
	b.signature = NewDescriptorWriteSignature()
	for j, neutral := range [2]*TextureId{fallback, cube} {
		b.fallback[j] = imageInfoVk(vk.ImageView(neutral.View.Handle), vk.Sampler(neutral.Sampler.Handle))
		addTextureIdToDescriptorSignature(&b.signature, neutral)
		for i := range b.images[j] {
			t := neutral
			if j == 0 && i < len(b.shadows) && b.shadows[i].IsValid() {
				t = &b.shadows[i]
			}
			addTextureIdToDescriptorSignature(&b.signature, t)
			b.images[j][i] = imageInfoVk(vk.ImageView(t.View.Handle), vk.Sampler(t.Sampler.Handle))
		}
	}
	b.ready = true
}

func (g *GPUDevice) writeDrawingDescriptors(material *Material, groups []DrawInstanceGroup, inputs []vk.DescriptorImageInfo, lights LightsForRender, shadows *drawShadowBindings, view RenderViewFrame, layerMask RenderLayerMask, split *opaqueSplit, drawIndex int) bool {
	defer tracing.NewRegion("Vulkan.writeDrawingDescriptors").End()
	// Delayed shader creation already reported the failure. Until a reload
	// succeeds, skip descriptor setup but still retire empty static groups
	// and keep incomplete shadows out of the cache.
	if !material.Shader.RenderId.IsValid() {
		for i := range groups {
			group := &groups[i]
			if !group.MatchesLayer(layerMask) {
				continue
			}
			if !group.IsReady() {
				group.retireEmptyStatic(g.LogicalDevice.destroyGroupViewState)
				continue
			}
			if state := group.viewStates[view.Key()]; state != nil {
				state.visibleCount = 0
			}
			g.passes.shadowFailed = true
		}
		return false
	}
	batch := &g.Painter.drawScratch.descriptors
	frame := g.Painter.currentFrame
	sd := &material.Shader.data
	bindings := sd.drawInputs
	if sd.samplesScene {
		inputs = material.renderPass.sceneInputs[:]
	}
	hasGlobal := sd.DescriptorCount(0, vulkan_const.DescriptorTypeUniformBuffer) > 0
	var feedback *geometryBlock
	var grid *geometryBlock
	if sd.DescriptorCount(localLightBinding, vulkan_const.DescriptorTypeStorageBuffer) > 0 {
		uniforms := g.globalUniformsForView(view.Key())
		if uniforms == nil || uniforms.localUploads[frame] == nil {
			if err := g.uploadLocalGrid(view.Key()); err != nil {
				slog.Error("local light upload", "error", err)
				return false
			}
		}
		grid = uniforms.localUploads[frame]
	}
	hasAtlas := sd.DescriptorCount(localAtlasBinding, vulkan_const.DescriptorTypeCombinedImageSampler) > 0
	texCount := sd.DescriptorCount(1, vulkan_const.DescriptorTypeCombinedImageSampler)
	shadowCounts := [2]int{sd.DescriptorCount(2, vulkan_const.DescriptorTypeCombinedImageSampler), sd.DescriptorCount(3, vulkan_const.DescriptorTypeCombinedImageSampler)}
	if sd.Fragment == reducedFragment {
		// Binding 2 is the full-resolution depth input for this pass.
		shadowCounts[0] = 0
	}
	if shadowCounts[0] > MaxLocalLights || shadowCounts[1] > MaxLocalLights {
		slog.Error("unsupported shadow descriptor count", "material", material.Id, "counts", shadowCounts)
		return false
	}
	for _, b := range bindings {
		if b.index < 0 || b.index >= len(inputs) || inputs[b.index].ImageView == 0 || (sd.samplesScene && inputs[b.index].Sampler == 0) {
			slog.Error("skipping draw with missing input attachment", "material", material.Id, "input", b.index)
			return false
		}
	}
	shouldDraw := false
	var temporal *gpuTemporal
	transparent := material.renderPass.construction.Name == "transparent"
	if view.Options.TemporalAA && (transparent || material.renderPass == g.LogicalDevice.renderPassCache["opaque"]) {
		if uniforms := g.globalUniformsForView(view.Key()); uniforms != nil {
			if !transparent || uniforms.camera.accumulate {
				temporal = uniforms.temporal
			}
		}
	}
	for i := range groups {
		group := &groups[i]
		if !group.MatchesLayer(layerMask) {
			continue
		}
		if !group.IsReady() {
			// Capture can remove a destroyed template before UpdateDataForView
			// runs. Retire its potentially large streams even on this path.
			group.retireEmptyStatic(g.LogicalDevice.destroyGroupViewState)
			continue
		}
		state := group.viewStateForView(view.Key())
		if base := g.passes.base; base != nil && base.reuse && state.geometry.caster.base {
			// selectShadowBase already checked this rigid, non-streaming
			// group. Only live casters need buffers, cuts and descriptors.
			continue
		}
		if err := g.resizeBuffers(material, group, state); err != nil {
			slog.Error("failed to resize draw instance buffers", "error", err)
			state.visibleCount = 0
			g.passes.shadowFailed = true
			continue
		}
		group.UpdateDataForView(g, g.Painter.currentFrame, lights, view.Key())
		if state.visibleCount == 0 {
			if state.frameData.visibleCount > 0 {
				g.passes.shadowFailed = true
			}
			continue
		}
		depth := split.candidate(g, view, group, drawIndex, i)
		if group.gpuSprites {
			if err := g.vfx.prepare(g, state.vfx, group.Mesh.MeshId.indexCount, state.visibleCount, view); err != nil {
				slog.Error("failed to prepare GPU particles", "error", err)
				state.visibleCount = 0
				continue
			}
		} else if group.static != nil {
			if !g.prepareStatic(group, state, view, lights, material.Shader, depth, &shadows.static) {
				g.passes.shadowFailed = true
				state.visibleCount = 0
				continue
			}
			if state.geometry.culled {
				continue
			}
		} else {
			g.prepareGeometry(group, state, view, lights, false)
			// Virtual meshes already select against the light's frustum.
			// For ordinary rigid meshes reject entire captured groups before
			// binding descriptors, including on small shadow page repairs.
			if shadows.directional && group.Mesh.virtual == nil &&
				!state.directionalShadowVisible(group, &shadows.casters) {
				state.geometry.culled = true
				continue
			}
		}
		set := state.InstanceDriverData.descriptorSets[g.Painter.currentFrame]
		var globalBuffer gpu_types.Buffer
		if hasGlobal || sd.skyField || sd.probeField || sd.postField {
			var err error
			globalBuffer, err = g.globalUniformBuffer(view.Key(), frame, material.renderPass.construction.Name == "gizmo_overlay")
			if err != nil {
				slog.Error("failed to resolve global uniform buffer", "error", err)
				g.passes.shadowFailed = true
				continue
			}
		}
		if len(state.imageInfos) != texCount {
			state.imageInfos = make([]gpu_types.DescriptorImageInfo, texCount)
			state.descriptorCache.Invalidate()
		}
		seed := NewDescriptorWriteSignature()
		validTextures := true
		anisotropy := view.materialAnisotropy(material.renderPass, group)
		for j := range texCount {
			var tex *Texture
			if j < len(group.MaterialInstance.Textures) {
				tex = group.MaterialInstance.Textures[j]
			}
			t := tex
			if !textureDescriptorReady(t) {
				fallback := g.Painter.fallbackShadowMap
				for _, stage := range sd.LayoutGroups {
					for i := range stage.Layouts {
						l := &stage.Layouts[i]
						if l.Binding == 1 && l.Type == "samplerCube" {
							fallback = g.Painter.fallbackCubeShadowMap
						}
					}
				}
				t = descriptorTextureOrFallback(tex, fallback)
			}
			if t == nil {
				slog.Error("skipping draw group with no valid descriptor texture", "material", group.MaterialInstance.Id, "textureIndex", j)
				validTextures = false
				break
			}
			state.imageInfos[j] = imageInfo(vk.ImageView(t.View.Handle), vk.Sampler(g.materialSampler(t, anisotropy).Handle))
		}
		if !validTextures {
			g.passes.shadowFailed = true
			continue
		}
		if shadowCounts != [2]int{} {
			if !shadows.ready {
				shadows.prepare(&g.Painter.fallbackShadowMap.TextureId, &g.Painter.fallbackCubeShadowMap.TextureId)
			}
			seed = shadows.signature
		}
		for _, b := range bindings {
			seed.AddUint64(uint64(b.binding))
			seed.AddUint64(uint64(inputs[b.index].ImageView))
			if inputs[b.index].Sampler != 0 {
				seed.AddUint64(uint64(inputs[b.index].Sampler))
			}
			seed.AddInt(int(inputs[b.index].ImageLayout))
		}
		postBuffer, postSize := globalBuffer, 16
		if sd.postField {
			if uniforms := g.globalUniformsForView(view.Key()); uniforms != nil && uniforms.post != nil && uniforms.post.recorded {
				globalBuffer = uniforms.postUniforms().buffers[frame]
				b := uniforms.post.history[uniforms.post.dst]
				if c := uniforms.post.camera; c != nil && c.recorded {
					b = c.scratch
				}
				postBuffer, postSize = b.buffer, b.capacity
			}
			seed.AddHandle(postBuffer.GpuHandle)
		}
		skyBuffer, skySize := globalBuffer, 16
		if sd.skyField {
			if uniforms := g.globalUniformsForView(view.Key()); uniforms != nil && uniforms.sky != nil {
				if b := uniforms.sky.slots[frame].block; b != nil {
					skyBuffer, skySize = b.buffer, b.capacity
				}
			}
			seed.AddHandle(skyBuffer.GpuHandle)
		}
		probeBuffer, probeSize := globalBuffer, 16
		if sd.probeField {
			if uniforms := g.globalUniformsForView(view.Key()); uniforms != nil && uniforms.probes != nil {
				b := uniforms.probes.block
				probeBuffer, probeSize = b.buffer, b.capacity
			}
			seed.AddHandle(probeBuffer.GpuHandle)
		}
		var atlas *TextureId
		if sd.virtualFeedback && feedback == nil {
			// Fully culled batches don't need a storage buffer, barrier or
			// feedback scan. Retain one slot across all visible groups.
			feedback = g.feedbackBuffer(frame)
			if feedback == nil {
				slog.Error("virtual texture feedback storage unavailable")
				return false
			}
		}
		if feedback != nil {
			seed.AddHandle(feedback.buffer.GpuHandle)
		}
		if grid != nil {
			seed.AddHandle(grid.buffer.GpuHandle)
		}
		if hasAtlas {
			if group.MaterialInstance.ReceivesShadows {
				atlas = g.localAtlasTexture(view.Key())
			}
			if atlas == nil {
				atlas = &g.Painter.fallbackShadowMap.TextureId
			}
			addTextureIdToDescriptorSignature(&seed, atlas)
		}
		signature := descriptorSignatureForDrawGroup(material, group, state, frame,
			g.descriptorGeneration, set, globalBuffer, state.boundBuffers, seed)
		shouldDraw = true
		if temporal != nil && temporal.active && !temporal.recorded {
			if transparent {
				temporal.glass.capture(group, state)
			} else {
				temporal.rigid.capture(group, state, temporal.push.valid != 0)
			}
		}
		if !state.descriptorCache.ShouldWrite(frame, signature) {
			continue
		}
		ds := vk.DescriptorSet(set.Handle)
		if grid != nil {
			batch.addBuffer(ds, localLightBinding, vulkan_const.DescriptorTypeStorageBuffer, bufferInfo(vk.Buffer(grid.buffer.Handle), vk.DeviceSize(grid.capacity)))
		}
		if atlas != nil {
			batch.addImages(ds, localAtlasBinding, vulkan_const.DescriptorTypeCombinedImageSampler, 1)[0] =
				imageInfoVk(vk.ImageView(atlas.View.Handle), vk.Sampler(atlas.Sampler.Handle))
		}
		if sd.postField {
			batch.addBuffer(ds, postDataBinding, vulkan_const.DescriptorTypeStorageBuffer, bufferInfo(vk.Buffer(postBuffer.Handle), vk.DeviceSize(postSize)))
		}
		if sd.skyField {
			batch.addBuffer(ds, skyProbeBinding, vulkan_const.DescriptorTypeStorageBuffer, bufferInfo(vk.Buffer(skyBuffer.Handle), vk.DeviceSize(skySize)))
		}
		if sd.probeField {
			batch.addBuffer(ds, probeFieldBinding, vulkan_const.DescriptorTypeStorageBuffer, bufferInfo(vk.Buffer(probeBuffer.Handle), vk.DeviceSize(probeSize)))
		}
		if feedback != nil {
			batch.addBuffer(ds, virtualFeedbackBinding, vulkan_const.DescriptorTypeStorageBuffer, bufferInfo(vk.Buffer(feedback.buffer.Handle), vk.DeviceSize(feedback.capacity)))
		}
		if hasGlobal {
			size := globalUniformBytes
			if view.Options.viewportDisplay() != nil {
				size = viewportUniformBytes
			}
			batch.addBuffer(ds, 0, vulkan_const.DescriptorTypeUniformBuffer, bufferInfo(
				vk.Buffer(globalBuffer.Handle), vk.DeviceSize(size)))
		}
		for _, b := range bindings {
			kind := vulkan_const.DescriptorTypeInputAttachment
			if inputs[b.index].Sampler != 0 {
				kind = vulkan_const.DescriptorTypeCombinedImageSampler
			}
			batch.addImages(ds, b.binding, kind, 1)[0] = inputs[b.index]
		}
		batch.addDrawResources(ds, state, frame, shadows, shadowCounts, group.MaterialInstance.ReceivesShadows)
	}
	return shouldDraw
}

// Texture, shadow and joint payloads are independent. Optimization can leave
// any subset of those descriptors in the published module.
func (batch *descriptorBatch) addDrawResources(ds vk.DescriptorSet, state *DrawInstanceViewState, frame int, shadows *drawShadowBindings, shadowCounts [2]int, receivesShadows bool) {
	if n := len(state.imageInfos); n > 0 {
		infos := batch.addImages(ds, 1, vulkan_const.DescriptorTypeCombinedImageSampler, n)
		for j, t := range state.imageInfos {
			infos[j] = vk.DescriptorImageInfo{Sampler: vk.Sampler(t.Sampler.Handle), ImageView: vk.ImageView(t.ImageView.Handle), ImageLayout: vulkan_const.ImageLayout(t.ImageLayout)}
		}
	}
	for j, count := range shadowCounts {
		if count == 0 {
			continue
		}
		infos := batch.addImages(ds, uint32(j+2), vulkan_const.DescriptorTypeCombinedImageSampler, count)
		if receivesShadows {
			copy(infos, shadows.images[j][:count])
		} else {
			for i := range infos {
				infos[i] = shadows.fallback[j]
			}
		}
	}
	for k := range state.boundBuffers {
		buf := &state.boundBuffers[k]
		if buf.size > 0 {
			batch.addBuffer(ds, uint32(buf.bindingId), vulkan_const.DescriptorTypeStorageBuffer, bufferInfo(vk.Buffer(buf.buffers[frame].Handle), vk.DeviceSize(buf.size)))
		}
	}
}

func descriptorSignatureForDrawGroup(material *Material, group *DrawInstanceGroup, state *DrawInstanceViewState, frame int,
	descriptorGeneration uint64, set gpu_types.DescriptorSet, globalBuffer gpu_types.Buffer, boundBuffers []ShaderBuffer, signature DescriptorWriteSignature) DescriptorWriteSignature {
	signature.AddUint64(descriptorGeneration)
	signature.AddHandle(set.GpuHandle)
	signature.AddHandle(globalBuffer.GpuHandle)
	signature.AddPointer(unsafe.Pointer(material))
	if material != nil {
		signature.AddString(material.Id)
		signature.AddPointer(unsafe.Pointer(material.Shader))
		if material.Shader != nil {
			signature.AddHandle(material.Shader.RenderId.descriptorSetLayout.GpuHandle)
			signature.AddHandle(material.Shader.RenderId.pipelineLayout.GpuHandle)
			signature.AddHandle(material.Shader.RenderId.graphicsPipeline.GpuHandle)
		}
	}
	if group != nil && group.MaterialInstance != nil {
		signature.AddPointer(unsafe.Pointer(group.MaterialInstance))
		signature.AddString(group.MaterialInstance.Id)
		signature.AddInt(len(group.MaterialInstance.Textures))
		if group.MaterialInstance.ReceivesShadows {
			signature.AddInt(1)
		} else {
			signature.AddInt(0)
		}
	}
	signature.AddHandle(state.instanceBuffer.buffers[frame].GpuHandle)
	signature.AddUintptr(state.instanceBuffer.size)
	signature.AddInt(state.instanceCapacity.Capacity())
	for i := range boundBuffers {
		buffer := &boundBuffers[i]
		if buffer.size == 0 {
			continue
		}
		signature.AddInt(buffer.bindingId)
		signature.AddUintptr(buffer.size)
		signature.AddHandle(buffer.buffers[frame].GpuHandle)
	}
	for i := range state.imageInfos {
		signature.AddHandle(state.imageInfos[i].Sampler.GpuHandle)
		signature.AddHandle(state.imageInfos[i].ImageView.GpuHandle)
		signature.AddInt(int(state.imageInfos[i].ImageLayout))
	}
	return signature
}

func addTextureIdToDescriptorSignature(signature *DescriptorWriteSignature, id *TextureId) {
	if id == nil {
		signature.AddUint64(0)
		return
	}
	signature.AddHandle(id.View.GpuHandle)
	signature.AddHandle(id.Sampler.GpuHandle)
	signature.AddInt(int(id.Layout))
	signature.AddInt(int(id.Format))
	signature.AddInt(id.Width)
	signature.AddInt(id.Height)
	signature.AddInt(id.LayerCount)
}

func descriptorTextureOrFallback(texture, fallback *Texture) *Texture {
	if textureDescriptorReady(texture) {
		return texture
	}
	if textureDescriptorReady(fallback) {
		return fallback
	}
	return nil
}

func textureDescriptorReady(texture *Texture) bool {
	return texture != nil &&
		texture.TextureId.IsValid() &&
		texture.View.IsValid() &&
		texture.Sampler.IsValid()
}

func writePushConstants(s *Shader, cmd vk.CommandBuffer, layout vk.PipelineLayout, pushConstantData unsafe.Pointer) {
	if s.pipelineInfo.PushConstant.Size == 0 || pushConstantData == nil {
		return
	}
	vk.CmdPushConstants(cmd, layout,
		s.pipelineInfo.PushConstant.StageFlags.ToVulkan(), 0,
		s.pipelineInfo.PushConstant.Size, pushConstantData)
}

func (g *GPUDevice) renderInstanceRange(cmd vk.CommandBuffer, groups []DrawInstanceGroup, s *Shader, pushConstantData unsafe.Pointer, view RenderViewFrame, layerMask RenderLayerMask, first, count uint32) {
	g.recordInstanceRange(&g.Painter.drawScratch, &g.static.pages.stats.ShadowStreamDraws, cmd, groups, s, pushConstantData, view, layerMask, first, count)
}

func (g *GPUDevice) recordInstanceRange(scratch *vulkanDrawScratch, shadowDraws *int, cmd vk.CommandBuffer, groups []DrawInstanceGroup, s *Shader, pushConstantData unsafe.Pointer, view RenderViewFrame, layerMask RenderLayerMask, first, count uint32) {
	defer tracing.NewRegion("Vulkan.renderEach").End()
	pipeline, layout := s.RenderId.graphicsPipeline, s.RenderId.pipelineLayout
	writePushConstants(s, cmd, vk.PipelineLayout(layout.Handle), pushConstantData)
	frame := g.Painter.currentFrame
	var boundPipeline vk.Pipeline
	var shadowBindings shadowDrawBindings
	positionOnly := s.positionOnlyShadow()
	singleSun := s.RenderId.sunPipeline.IsValid() && g.singleSunView(view.Key())
	if singleSun && !s.RenderId.rigidPipeline.IsValid() {
		// Transparent materials specialize the ordinary vertex stream.
		pipeline = s.RenderId.sunPipeline
	}
	for i := range groups {
		group := &groups[i]
		if !group.MatchesLayer(layerMask) {
			continue
		}
		if !group.IsReady() {
			continue
		}
		state := group.viewStateForView(view.Key())
		if scratch.subset != allCasters && state.geometry.caster.base != (scratch.subset == baseCasters) {
			continue
		}
		if state.visibleCount == 0 {
			continue
		}
		if state.geometry.culled && count == 0 {
			continue
		}
		split := state.static != nil && state.static.split
		compact := split && state.static.paged && state.static.chunks[0].pages.compact
		active := vk.Pipeline(pipeline.Handle)
		if split {
			active = vk.Pipeline(s.RenderId.staticPipeline.Handle)
		}
		groupLayout := layout
		var vertexOffset vk.DeviceSize
		if state.geometry.usingRoots && group.Mesh.MeshId.compactOffset != 0 && s.RenderId.rigidPipeline.IsValid() && count == 0 && state.static == nil {
			active = vk.Pipeline(s.RenderId.rigidPipeline.Handle)
			if singleSun {
				active = vk.Pipeline(s.RenderId.sunPipeline.Handle)
			}
			vertexOffset = vk.DeviceSize(group.Mesh.MeshId.compactOffset)
		}
		if compact {
			groupLayout = s.RenderId.pagedLayout
			// The welded shadow stream can reorder triangles. Only a whole
			// mesh (including the explicit unsplit caster) can use it.
			if group.static.indexCount == 0 && group.Mesh.MeshId.shadow.offset != 0 && s.RenderId.pagedShadowPipeline.IsValid() {
				active = vk.Pipeline(s.RenderId.pagedShadowPipeline.Handle)
				vertexOffset = vk.DeviceSize(group.Mesh.MeshId.shadow.offset)
			} else {
				active = vk.Pipeline(s.RenderId.pagedPipeline.Handle)
			}
		}
		if boundPipeline != active {
			vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointGraphics, active)
			boundPipeline = active
		}
		debug := state.geometry.debug && count == 0 && !split
		if debug {
			if special := g.geometryDebugShader(s); special != nil {
				groupLayout = special.RenderId.pipelineLayout
				vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointGraphics, vk.Pipeline(special.RenderId.graphicsPipeline.Handle))
				// The shared raster attachment can be larger than the editor pane.
				extent := s.renderPass.Value().beginInfo.RenderArea.Extent
				u := (*GlobalShaderData)(g.globalUniformsForView(view.Key()).mapped[frame])
				toWorld := packMat4(geometryRasterToWorld(u.View, u.Projection, matrix.Float(extent.Width), matrix.Float(extent.Height)))
				vk.CmdPushConstants(cmd, vk.PipelineLayout(groupLayout.Handle), vk.ShaderStageFlags(vulkan_const.ShaderStageFragmentBit),
					geometryColorBytes, geometryMatrixBytes, unsafe.Pointer(&toWorld))
			} else {
				debug = false
			}
		}
		materialSet := vk.DescriptorSet(state.InstanceDriverData.descriptorSets[frame].Handle)
		if vertexOffset == 0 {
			shadowBindings.source = 0
		}
		if !compact {
			scratch.bindSet(cmd, vk.PipelineLayout(groupLayout.Handle), materialSet)
		}
		if group.spriteSurface != nil {
			surface := group.spriteSurface
			if state.litSurface != nil {
				surface = state.litSurface
			}
			if s.data.Fragment == reducedFragment {
				r := &group.MaterialInstance.renderPass.reduction
				r.surface = *surface
				r.surface.Controls[3] = r.push[0]
				surface = &r.surface
			}
			data := unsafe.Pointer(surface)
			pushLayout := &vfxSurfaceLayout
			t := g.globalUniformsForView(view.Key()).temporal
			if s.data.Vertex == "vfx_motion.vert.spv" {
				t.motion.push.VFXSurface = *surface
				data = unsafe.Pointer(&t.motion.push)
				pushLayout = &vfxMotionLayout
			} else if group.spriteMotion != nil && t != nil && t.active && !t.recorded && t.push.valid != 0 {
				t.motion.groups = append(t.motion.groups, groups[i:i+1])
			}
			writePushConstants(s, cmd, vk.PipelineLayout(groupLayout.Handle), (&pushWords{}).data(pushLayout, data))
		}
		if group.gpuSprites {
			mesh := &group.Mesh.MeshId
			output := vk.Buffer(state.vfx.output.block.buffer.Handle)
			offset := state.vfx.output.offset
			scratch.buffers[0], scratch.buffers[1] = vk.Buffer(mesh.vertexBuffer.Handle), output
			scratch.offsets[0], scratch.offsets[1] = 0, offset+vfxSpriteOffset
			vk.CmdBindVertexBuffers(cmd, 0, 2, &scratch.buffers[0], &scratch.offsets[0])
			vk.CmdBindIndexBuffer(cmd, vk.Buffer(mesh.indexBuffer.Handle), 0, vulkan_const.IndexTypeUint32)
			vk.CmdDrawIndexedIndirect(cmd, output, offset, 1, 20)
			continue
		}
		if state.static != nil {
			mesh := &group.Mesh.MeshId
			indexBound := false
			for j := range state.static.chunks {
				if state.static.chunks[j].inactive {
					continue
				}
				f := &state.static.chunks[j].frames[frame]
				command := f.commandFrame()
				at := command.chunk.template.CommandOffset(0)
				// A shadow repair can reuse the exact same visibility cut.
				// Its count is already known from this slot's completed fence.
				// Avoid another indirect fetch, especially for empty chunks.
				if f.cachedCaster && command.batch.Words[at+1] == 0 {
					continue
				}
				if f.key.ranged && len(f.draws) == 0 {
					continue
				}
				if !indexBound {
					if vertexOffset != 0 && mesh.shadow.index != 0 {
						vk.CmdBindIndexBuffer(cmd, vk.Buffer(mesh.vertexBuffer.Handle), vk.DeviceSize(mesh.shadow.index), mesh.shadow.indexType())
					} else {
						// Visibility followers can share a complete indirect command.
						// Select each interval at bind time, keeping firstIndex zero.
						offset := vk.DeviceSize(group.static.firstIndex) * 4
						vk.CmdBindIndexBuffer(cmd, vk.Buffer(mesh.indexBuffer.Handle), offset, vulkan_const.IndexTypeUint32)
					}
					indexBound = true
				}
				if compact {
					source := vk.DescriptorSet(f.chunk.pages.src.sets[0].Handle)
					var firstSet uint32
					if vertexOffset != 0 {
						firstSet = shadowBindings.first(source, state, group.MaterialInstance.ReceivesShadows)
					}
					if firstSet < 2 {
						scratch.pagedSets = [2]vk.DescriptorSet{materialSet, source}
						vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointGraphics, vk.PipelineLayout(groupLayout.Handle), firstSet, 2-firstSet, &scratch.pagedSets[firstSet], 0, nil)
					}
				}
				n := scratch.staticBindings(vk.Buffer(mesh.vertexBuffer.Handle), f, split)
				scratch.offsets[0] = vertexOffset
				vk.CmdBindVertexBuffers(cmd, 0, n, &scratch.buffers[0], &scratch.offsets[0])
				buffer := scratch.buffers[1]
				if f.cachedCaster {
					vk.CmdDrawIndexed(cmd, f.key.indexCount, command.batch.Words[at+1], 0, 0, 0)
				} else if command.leader != nil {
					// A command with a different mesh size from the leader
					// lives in one follower's fenced header.
					vk.CmdDrawIndexedIndirect(cmd, vk.Buffer(command.block.buffer.Handle), command.header.offset+vk.DeviceSize(at)*4, 1, 20)
				} else if f.key.ranged {
					vk.CmdDrawIndexedIndirect(cmd, buffer, vk.DeviceSize(f.chunk.template.InstanceOffset(1))*4, uint32(len(f.draws)), 20)
				} else if !f.key.direct {
					vk.CmdDrawIndexedIndirect(cmd, buffer, command.chunk.output.offset+vk.DeviceSize(at)*4, 1, 20)
				} else if n := f.batch.Words[at+1]; n > 0 {
					vk.CmdDrawIndexed(cmd, f.key.indexCount, n, 0, 0, 0)
				} else {
					continue
				}
				if vertexOffset != 0 {
					*shadowDraws++
				}
			}
			continue
		}
		// Bind contiguous mesh and instance streams together on the first
		// page. Later page changes only replace the mesh binding.
		instances := vk.Buffer(state.instanceBuffer.buffers[frame].Handle)
		offset := state.instanceOffset(frame)
		pair := state.instanceBuffer.bindingId == 1
		if !pair {
			scratch.bindVertex(cmd, uint32(state.instanceBuffer.bindingId), instances, offset)
		}
		bindMesh := func(vertices, indices vk.Buffer, indexOffset vk.DeviceSize) {
			if pair {
				scratch.buffers[0], scratch.buffers[1] = vertices, instances
				scratch.offsets[0], scratch.offsets[1] = vertexOffset, offset
				vk.CmdBindVertexBuffers(cmd, 0, 2, &scratch.buffers[0], &scratch.offsets[0])
				pair = false
			} else {
				scratch.bindVertex(cmd, 0, vertices, vertexOffset)
			}
			vk.CmdBindIndexBuffer(cmd, indices, indexOffset, vulkan_const.IndexTypeUint32)
		}
		if count > 0 || (len(state.geometry.ranges) == 0 && len(state.geometry.indirect) == 0) {
			meshId := group.Mesh.MeshId
			if state.geometry.original != nil {
				meshId = state.geometry.original.MeshId
			}
			bindMesh(vk.Buffer(meshId.vertexBuffer.Handle), vk.Buffer(meshId.indexBuffer.Handle), 0)
			n := count
			if n == 0 {
				n = uint32(state.visibleCount)
			}
			vk.CmdDrawIndexed(cmd, meshId.indexCount, n, 0, 0, first)
			continue
		}
		var bound *geometryPage
		bindPage := func(page *geometryPage) {
			if bound == nil || bound.block != page.block {
				bound = page
				vertex, index := group.Mesh.MeshId.vertexBuffer, group.Mesh.MeshId.indexBuffer
				var indexOffset vk.DeviceSize
				if bound.block != nil {
					vertex = bound.block.buffer
					index = vertex
				} else if positionOnly && !debug && group.Mesh.MeshId.depthIndices {
					indexOffset = vk.DeviceSize(group.Mesh.MeshId.indexCount) * 4
				}
				bindMesh(vk.Buffer(vertex.Handle), vk.Buffer(index.Handle), indexOffset)
			}
		}
		if len(state.geometry.indirect) > 0 {
			buffer := vk.Buffer(g.geometry.compute.frames[g.Painter.currentFrame].block.buffer.Handle)
			for _, r := range state.geometry.indirect {
				bindPage(r.page)
				if r.countAt != 0 {
					vk.CmdDrawIndexedIndirectCountKHR(cmd, buffer, vk.DeviceSize(r.offset)*4, buffer, vk.DeviceSize(r.countAt)*4, r.runs, 20)
				} else {
					vk.CmdDrawIndexedIndirect(cmd, buffer, vk.DeviceSize(r.offset)*4, r.runs, 20)
				}
			}
			continue
		}
		for j := range state.geometry.ranges {
			r := &state.geometry.ranges[j]
			bindPage(r.page)
			if debug {
				vk.CmdPushConstants(cmd, vk.PipelineLayout(groupLayout.Handle), vk.ShaderStageFlags(vulkan_const.ShaderStageFragmentBit), 0, geometryColorBytes, unsafe.Pointer(&r.color[0]))
			}
			vk.CmdDrawIndexed(cmd, r.count, r.instances, r.first, 0, r.instance)
		}
		if debug {
			vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointGraphics, vk.Pipeline(pipeline.Handle))
			writePushConstants(s, cmd, vk.PipelineLayout(layout.Handle), pushConstantData)
		}
	}
}

type combinedTargetSpec struct {
	premultiplied bool
	scene         bool
	sort          int
	color         *Texture
	position      *Texture
	normal        *Texture
	distortion    *Texture
}

const distortionPass = "vfx_distortion"
const distortionSignatureBytes = 2 * 8 // texture pointer and image view as uint64

// Look only at this view's submitted passes. A cached image may belong to
// another viewport, or to a previous frame in which the effect was visible.
func distortionOffsets(passes []*RenderPass) *Texture {
	for _, p := range passes {
		if p.construction.Name == distortionPass {
			image, _ := p.SelectOutputAttachmentWithSuffix(".offset")
			return image
		}
	}
	return nil
}

func (g *GPUDevice) combinedTargetSpecs(passes []*RenderPass) []combinedTargetSpec {
	defer tracing.NewRegion("Vulkan.combinedTargetSpecs").End()
	blankTex, err := g.Painter.caches.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		slog.Error("failed to load fallback combine texture", "error", err)
		return nil
	}
	specs := g.Painter.drawScratch.specs[:0]
	offsets := distortionOffsets(passes)
	for i, p := range passes {
		if p.construction.SkipCombine {
			continue
		}
		tex := p.SelectOutputAttachment(g)
		if tex == nil {
			continue
		}
		pTex, ok := p.SelectOutputAttachmentWithSuffix(".position")
		if !ok {
			pTex = blankTex
		}
		nTex, ok := p.SelectOutputAttachmentWithSuffix(".normal")
		if !ok {
			nTex = blankTex
		}
		specs = append(specs, combinedTargetSpec{
			premultiplied: p.construction.premultiplied,
			scene:         p.construction.Name == "opaque",
			sort:          passes[i].construction.Sort,
			color:         tex,
			position:      pTex,
			normal:        nTex,
			distortion:    offsets,
		})
	}
	return specs
}

func combinedTargetSignature(specs []combinedTargetSpec) string {
	return string(appendCombinedTargetSignature(nil, specs))
}

// Encode texture identity and current image view separately: an object can
// acquire a new VkImageView without changing its address or asset key.
func appendCombinedTargetSignature(dst []byte, specs []combinedTargetSpec) []byte {
	for _, spec := range specs {
		dst = binary.LittleEndian.AppendUint64(dst, uint64(spec.sort))
		if spec.premultiplied {
			dst = append(dst, 1)
		} else if spec.scene {
			dst = append(dst, 2)
		} else {
			dst = append(dst, 0)
		}
		for _, t := range [3]*Texture{spec.color, spec.position, spec.normal} {
			dst = binary.LittleEndian.AppendUint64(dst, uint64(uintptr(unsafe.Pointer(t))))
			if t != nil {
				dst = binary.LittleEndian.AppendUint64(dst, uint64(uintptr(t.TextureId.View.Handle)))
				dst = binary.LittleEndian.AppendUint64(dst, uint64(len(t.Key)))
				dst = append(dst, t.Key...)
			}
		}
	}
	// A single offset field is shared by the whole view. Leave the original
	// scene key as a prefix so the cache can pair the two pipeline variants.
	if len(specs) != 0 && specs[0].distortion != nil {
		t := specs[0].distortion
		dst = binary.LittleEndian.AppendUint64(dst, uint64(uintptr(unsafe.Pointer(t))))
		dst = binary.LittleEndian.AppendUint64(dst, uint64(uintptr(t.TextureId.View.Handle)))
	}
	return dst
}

func (g *GPUDevice) prepCombinedTargets(passes []*RenderPass, view RenderViewFrame) *combinedTargetDrawEntry {
	defer tracing.NewRegion("Vulkan.prepCombinedTargets").End()
	scratch := &g.Painter.drawScratch
	specs := g.combinedTargetSpecs(passes)
	if len(specs) == 0 {
		return nil
	}
	scratch.specs = specs
	defer clear(specs)
	scratch.signature = scratch.signature[:0]
	id := assets.MaterialDefinitionCombine
	if specs[0].distortion != nil {
		id = assets.MaterialDefinitionCombineDistortion
	}
	if view.Options.viewportDisplay() != nil {
		// Targets are reused by editor and production views. Keep the
		// distortion suffix intact for the alternate pipeline cache.
		scratch.signature = append(scratch.signature, "viewport/"...)
		id = "viewport_" + assets.MaterialDefinitionCombine
		if specs[0].distortion != nil {
			id = "viewport_" + assets.MaterialDefinitionCombineDistortion
		}
	}
	scratch.signature = appendCombinedTargetSignature(scratch.signature, specs)
	combineMat, err := g.Painter.caches.MaterialCache().Material(id)
	if err != nil {
		slog.Error("failed to load the combine material", "error", err)
		return nil
	}
	g.Painter.caches.ShaderCache().CreatePending()
	entry, err := g.Painter.combinedTargets.prepareBytes(g, scratch.signature, specs, combineMat,
		&g.Painter.combinedDrawingCuller)
	if err != nil {
		slog.Error("failed to prepare combined target drawings", "error", err)
		return nil
	}
	return entry
}

// Glass reads the opaque color and then blends over it. Complete the opaque
// lighting first so revealage attenuates indirect and direct light equally.
// Views without a transparent pass keep the fused transition in combineTargets.
func (g *GPUDevice) lightOpaqueBeforeGlass(view RenderViewFrame, drawn []*RenderPass) {
	r := g.rays
	pass := g.LogicalDevice.renderPassCache["opaque"]
	if r.view != view.Key() || view.Target() != r.target || pass == nil ||
		len(pass.textures) < 3 || !slices.Contains(drawn, pass) {
		return
	}
	inputs := []*Texture{&pass.textures[0], &pass.textures[1], &pass.textures[2]}
	if !rayEffectsCompatible(pass, inputs) {
		return
	}
	state := g.globalUniformsForView(view.Key())
	if t := state.temporal; t != nil && t.active && !t.recorded {
		t.drawRigidMotion(g, view, (*GlobalShaderData)(state.mapped[g.Painter.currentFrame]))
		t.rigidPrepared = true
	}
	cmd, err := g.Painter.nextTargetCombineCommand(g)
	if err != nil {
		slog.Warn("unable to light opaque pass before transparency", "error", err)
		return
	}
	defer cmd.End()
	g.Painter.forceQueueCommand(*cmd, false)
	for _, tex := range inputs {
		g.TransitionImageLayout(&tex.TextureId, gpu_types.ImageLayoutShaderReadOnlyOptimal,
			gpu_types.ImageAspectColorBit, gpu_types.AccessShaderReadBit, cmd)
	}
	r.record(g, cmd.buffer, view.Key(), inputs)
	for _, tex := range inputs {
		g.TransitionImageLayout(&tex.TextureId, gpu_types.ImageLayoutColorAttachmentOptimal,
			gpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)
	}
}

func (g *GPUDevice) combineTargets(entry *combinedTargetDrawEntry, view RenderViewFrame) *TextureId {
	defer tracing.NewRegion("Vulkan.combineTargets").End()
	draws, combinePass, ok := entry.DrawsAndPass()
	if !ok {
		return nil
	}
	state := g.globalUniformsForView(view.Key())
	temporal := state.temporal
	if temporal != nil && temporal.active && !temporal.recorded {
		if !temporal.rigidPrepared {
			temporal.drawRigidMotion(g, view, (*GlobalShaderData)(state.mapped[g.Painter.currentFrame]))
		}
		temporal.drawParticleMotion(g, view)
	}
	cmd := &g.Painter.combineCmds[g.Painter.currentFrame]
	if view.Target() != nil {
		var err error
		cmd, err = g.Painter.nextTargetCombineCommand(g)
		if err != nil {
			slog.Error("failed to create render target combine command", "error", err)
			return nil
		}
	} else {
		cmd.Begin()
	}
	defer cmd.End()
	g.Painter.forceQueueCommand(*cmd, false)
	for i := range draws[0].instanceGroups {
		mi := draws[0].instanceGroups[i].MaterialInstance
		for j := range mi.Textures {
			g.TransitionImageLayout(&mi.Textures[j].TextureId, gpu_types.ImageLayoutShaderReadOnlyOptimal,
				gpu_types.ImageAspectColorBit, gpu_types.AccessShaderReadBit, cmd)
		}
		if g.rays != nil && view.Target() == g.rays.target && len(mi.Textures) >= 3 && mi.Textures[0].Key == "opaque.color" {
			g.rays.record(g, cmd.buffer, view.Key(), mi.Textures)
		}
		if len(mi.Textures) >= 2 {
			// Native stationary views resolve raw samples before updating HDR
			// history. Reduced rasters must be reconstructed before display.
			raw := state.camera.accumulate && !temporal.upscaling() && temporal.stationary()
			if temporal != nil && !raw {
				temporal.record(g, cmd.buffer, mi.Textures[0], mi.Textures[1], state.camera.accumulate && temporal.mixedMotion())
			}
			g.recordPost(cmd.buffer, view.Key(), mi.Textures)
			if raw {
				p := state.post
				resolved := p != nil && p.recorded && p.camera != nil && p.camera.recorded
				temporal.record(g, cmd.buffer, mi.Textures[0], mi.Textures[1], resolved)
			}
		}
	}
	// View overrides apply to the scene, never the full-screen composite quad.
	view.Options.ViewMode = RenderViewModeNormal
	g.DrawView(combinePass, draws, LightsForRender{}, []TextureId{}, view, RenderLayerAll)
	return &combinePass.textures[0].TextureId
}

func (g *GPUDevice) cleanupCombined(cmd *CommandRecorder, entry *combinedTargetDrawEntry) {
	defer tracing.NewRegion("Vulkan.cleanupCombined").End()
	if entry == nil {
		return
	}
	groups := entry.InstanceGroups()
	for i := range groups {
		mi := groups[i].MaterialInstance
		for j := range mi.Textures {
			// The shared fallback for missing attachments is sampled only.
			if mi.Textures[j].Key != assets.TextureSquare {
				g.TransitionImageLayout(&mi.Textures[j].TextureId, gpu_types.ImageLayoutColorAttachmentOptimal,
					gpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)
			}
		}
	}
}
