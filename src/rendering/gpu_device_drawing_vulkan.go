/******************************************************************************/
/* gpu_device_drawing_vulkan.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"cmp"
	"encoding/binary"
	"log/slog"
	"math"
	"slices"
	"unsafe"

	"kaijuengine.com/engine/assets"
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
	if renderPass.continuation != nil {
		split.pass = renderPass
	}
	shared := drawShadowBindings{shadows: shadows}
	// prepareStatic enables ordering only for passes containing marked fields.
	g.static.orderEnabled = false
	for i := range drawings {
		d := &drawings[i]
		viewMaterials[i] = g.materialForRenderView(view, d.material)
		doDrawings[i] = g.writeDrawingDescriptors(viewMaterials[i], d.instanceGroups, lights, &shared, view, layerMask, &split, i)
	}
	if len(g.static.late) == 0 {
		split.draw = len(drawings)
	} else if g.geometry.depthPyramid.adaptive {
		// A later bypass can move every late chunk into the early queue.
		// Reserve the combined capacity during scene warmup.
		g.static.jobs = slices.Grow(g.static.jobs, len(g.static.late))
	}
	scratch.descriptors.submit(vk.Device(g.LogicalDevice.Handle))
	w := g.LogicalDevice.SwapChain.Extent.Width()
	h := g.LogicalDevice.SwapChain.Extent.Height()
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
	clears := scratch.clears
	for i := range renderPass.construction.ImageClears {
		c := &renderPass.construction.ImageClears[i]
		if c.IsDepth {
			clears[i].SetDepthStencil(c.Depth, c.Stencil)
		} else if i == 0 && renderPass.construction.Name == "opaque" && view.hasSky() {
			// Uncovered HDR pixels must contribute no light before OIT
			// resolves against them and the compositor supplies the sky.
			clears[i] = vk.ClearValue{}
		} else {
			clears[i].SetColor([]float32{c.R, c.G, c.B, c.A})
		}
	}
	renderPass.beginNextSubpass(g, ext, clears, &g.geometry.compute)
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
				// Replay only this phase's selected fields. Positive depth bias
				// lets all color draws retain their original order and strict
				// depth test, even with unselected draws between them.
				if !shadow && viewMaterials[i].maskedDepthEnabled(view) {
					if renderPass.queries.slot != nil {
						renderPass.queries.selectClass(cmd, maskedDepth)
					}
					g.passes.geometry.Static.MaskedDepthDraws += g.renderInstanceRange(cmd, true, groups, nil, shader, push, view, layerMask, 0, 0)
				}
				if renderPass.queries.slot != nil {
					renderPass.queries.selectClass(cmd, classifyDraw(shader.data.Fragment, shadow, late))
				}
				var order []maskedFieldKey
				if !shadow && g.static.orderEnabled && viewMaterials[i].maskedCameraPass(view) {
					order = g.static.maskedOrder(groups, len(d.instanceGroups), view.Key())
				}
				g.renderInstanceRange(cmd, false, groups, order, shader, push, view, layerMask, 0, 0)
			}
			renderPass.queries.selectClass(cmd, noDrawClass)
		}
		record(renderPass.activeSecondaryCommand().buffer, false)
		renderPass.ExecuteSecondaryCommands()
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
			infos := scratch.descriptors.addImages(set, uint32(j), vulkan_const.DescriptorTypeInputAttachment, 1)
			infos[0] = imageInfoVk(vk.ImageView(t.View.Handle), vk.Sampler(t.Sampler.Handle))
		}
		scratch.descriptors.submit(vk.Device(g.LogicalDevice.Handle))
		scratch.bindSet(cmd.buffer, vk.PipelineLayout(s.shader.RenderId.pipelineLayout.Handle), set)
		mid := &s.renderQuad.MeshId
		scratch.bindVertex(cmd.buffer, 0, vk.Buffer(mid.vertexBuffer.Handle), 0)
		vk.CmdBindIndexBuffer(cmd.buffer, vk.Buffer(mid.indexBuffer.Handle), 0, vulkan_const.IndexTypeUint32)
		vk.CmdDrawIndexed(cmd.buffer, mid.indexCount, 1, 0, 0, 0)
		renderPass.ExecuteSecondaryCommands()
	}
	renderPass.endSubpasses(g, view)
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

func (g *GPUDevice) blitTargetsImpl(passes []*RenderPass) {
	defer tracing.NewRegion("GPUDevice.blitTargetsImpl").End()
	frame := g.Painter.currentFrame
	idxSF := g.Painter.imageIndex[frame]
	swapChain := &g.LogicalDevice.SwapChain
	if !swapChain.IsValid() || idxSF >= uint32(len(swapChain.Images)) || !swapChain.Images[idxSF].IsValid() {
		return
	}
	combined := g.prepCombinedTargets(passes)
	img := g.combineTargets(combined, RenderViewFrame{})
	if img == nil {
		return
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
	g.Painter.drawScratch.blit = region
	vk.CmdBlitImage(cmd.buffer, vk.Image(img.Image.Handle), img.Layout.ToVulkan(),
		vk.Image(swapChain.Images[idxSF].Image.Handle), vulkan_const.ImageLayoutTransferDstOptimal,
		1, &g.Painter.drawScratch.blit, vulkan_const.FilterLinear)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutColorAttachmentOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)
	g.TransitionImageLayout(&swapChain.Images[idxSF], gpu_types.ImageLayoutPresentSrc,
		gpu_types.ImageAspectColorBit, gpu_types.AccessTransferWriteBit, cmd)
}

func (g *GPUDevice) blitTargetsToRenderTargetImpl(passes []*RenderPass, target *RenderTarget, view RenderViewFrame) {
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
		combined = g.prepCombinedTargets(passes)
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
	g.TransitionImageLayout(&targetTexture.TextureId,
		gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit,
		gpu_types.AccessTransferWriteBit, cmd)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutTransferSrcOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessTransferReadBit, cmd)
	g.Painter.drawScratch.blit = region
	vk.CmdBlitImage(cmd.buffer, vk.Image(img.Image.Handle), img.Layout.ToVulkan(),
		vk.Image(targetTexture.Image.Handle), vulkan_const.ImageLayoutTransferDstOptimal,
		1, &g.Painter.drawScratch.blit, vulkan_const.FilterLinear)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutColorAttachmentOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)
	g.TransitionImageLayout(&targetTexture.TextureId, gpu_types.ImageLayoutShaderReadOnlyOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessShaderReadBit, cmd)
}

func (group *DrawInstanceGroup) retireEmptyStatic(retire func(*DrawInstanceViewState)) {
	if group.static != nil && group.IsEmpty() {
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
	shadows   []TextureId
	images    [2][MaxLocalLights]vk.DescriptorImageInfo
	signature DescriptorWriteSignature
	ready     bool
}

func (b *drawShadowBindings) prepare(fallback, cube *TextureId) {
	b.signature = NewDescriptorWriteSignature()
	for j := range b.images {
		for i := range b.images[j] {
			t := fallback
			if j == 1 {
				t = cube
			} else if i < len(b.shadows) && b.shadows[i].IsValid() {
				t = &b.shadows[i]
			}
			addTextureIdToDescriptorSignature(&b.signature, t)
			b.images[j][i] = imageInfoVk(vk.ImageView(t.View.Handle), vk.Sampler(t.Sampler.Handle))
		}
	}
	b.ready = true
}

func (g *GPUDevice) writeDrawingDescriptors(material *Material, groups []DrawInstanceGroup, lights LightsForRender, shadows *drawShadowBindings, view RenderViewFrame, layerMask RenderLayerMask, split *opaqueSplit, drawIndex int) bool {
	defer tracing.NewRegion("Vulkan.writeDrawingDescriptors").End()
	batch := &g.Painter.drawScratch.descriptors
	frame := g.Painter.currentFrame
	shouldDraw := false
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
		if err := g.resizeBuffers(material, group, state); err != nil {
			slog.Error("failed to resize draw instance buffers", "error", err)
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
		if group.static != nil {
			if !g.prepareStatic(group, state, view, lights, material.Shader, depth) {
				g.passes.shadowFailed = true
				state.visibleCount = 0
				continue
			}
		} else {
			g.prepareGeometry(group, state, view, lights, false)
		}
		set := state.InstanceDriverData.descriptorSets[g.Painter.currentFrame]
		globalBuffer, err := g.globalUniformBuffer(view.Key(), g.Painter.currentFrame)
		if err != nil {
			slog.Error("failed to resolve global uniform buffer", "error", err)
			g.passes.shadowFailed = true
			continue
		}
		texCount := len(group.MaterialInstance.Textures)
		if len(state.imageInfos) != texCount {
			state.imageInfos = make([]gpu_types.DescriptorImageInfo, texCount)
			state.descriptorCache.Invalidate()
		}
		seed := NewDescriptorWriteSignature()
		validTextures := true
		if texCount > 0 {
			for j := range texCount {
				t := descriptorTextureOrFallback(group.MaterialInstance.Textures[j],
					g.Painter.fallbackShadowMap)
				if t == nil {
					slog.Error("skipping draw group with no valid descriptor texture",
						"material", group.MaterialInstance.Id, "textureIndex", j)
					validTextures = false
					break
				}
				state.imageInfos[j] = imageInfo(vk.ImageView(t.View.Handle),
					vk.Sampler(t.Sampler.Handle))
			}
			if !validTextures {
				g.passes.shadowFailed = true
				continue
			}
			if group.MaterialInstance.ReceivesShadows {
				if !shadows.ready {
					shadows.prepare(&g.Painter.fallbackShadowMap.TextureId, &g.Painter.fallbackCubeShadowMap.TextureId)
				}
				seed = shadows.signature
			}
		}
		signature := descriptorSignatureForDrawGroup(material, group, state, frame,
			g.descriptorGeneration, set, globalBuffer, state.boundBuffers, seed)
		shouldDraw = true
		if !state.descriptorCache.ShouldWrite(frame, signature) {
			continue
		}
		ds := vk.DescriptorSet(set.Handle)
		batch.addBuffer(ds, 0, vulkan_const.DescriptorTypeUniformBuffer, bufferInfo(
			vk.Buffer(globalBuffer.Handle), vk.DeviceSize(unsafe.Sizeof(GlobalShaderData{}))))
		if texCount > 0 {
			infos := batch.addImages(ds, 1, vulkan_const.DescriptorTypeCombinedImageSampler, texCount)
			for j, t := range state.imageInfos {
				infos[j] = vk.DescriptorImageInfo{Sampler: vk.Sampler(t.Sampler.Handle), ImageView: vk.ImageView(t.ImageView.Handle), ImageLayout: vulkan_const.ImageLayout(t.ImageLayout)}
			}
			if group.MaterialInstance.ReceivesShadows {
				for j := range shadows.images {
					infos := batch.addImages(ds, uint32(j+2), vulkan_const.DescriptorTypeCombinedImageSampler, MaxLocalLights)
					copy(infos, shadows.images[j][:])
				}
			}
			for k := range state.boundBuffers {
				buf := &state.boundBuffers[k]
				if buf.size > 0 {
					batch.addBuffer(ds, uint32(buf.bindingId), vulkan_const.DescriptorTypeStorageBuffer,
						bufferInfo(vk.Buffer(buf.buffers[frame].Handle), vk.DeviceSize(buf.size)))
				}
			}
		}
	}
	return shouldDraw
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

func (m *Material) maskedDepthEnabled(view RenderViewFrame) bool {
	s := &m.Shader.RenderId
	return s.maskedDepthPipeline.IsValid() && s.staticPipeline.IsValid() && m.maskedCameraPass(view)
}

func (m *Material) maskedCameraPass(view RenderViewFrame) bool {
	return m.Shader.data.Fragment == "pbr_masked.frag.spv" && m.depthWritingPBR() && view.maskedShadedView()
}

// Keep geometry reference and inspection views on the stock path.
func (view RenderViewFrame) maskedShadedView() bool {
	v := view.Key()
	return view.ViewMode() == RenderViewModeNormal && (v == nil || (v.GeometryView() == GeometryShaded && !v.GeometryFrozen()))
}

func (g *DrawInstanceGroup) maskedDepthSelected() bool {
	return g.static != nil && g.static.maskedDepth && !g.shadowCaster &&
		g.EffectiveLayer() == RenderLayerWorld && g.Mesh != nil && !g.Mesh.dynamic
}

func (g *GPUDevice) renderInstanceRange(cmd vk.CommandBuffer, depthOnly bool, groups []DrawInstanceGroup, order []maskedFieldKey, s *Shader, pushConstantData unsafe.Pointer, view RenderViewFrame, layerMask RenderLayerMask, first, count uint32) int {
	defer tracing.NewRegion("Vulkan.renderEach").End()
	pipeline, layout := s.RenderId.graphicsPipeline, s.RenderId.pipelineLayout
	writePushConstants(s, cmd, vk.PipelineLayout(layout.Handle), pushConstantData)
	scratch := &g.Painter.drawScratch
	frame := g.Painter.currentFrame
	var boundPipeline vk.Pipeline
	staticDraws := 0
	specialize := !depthOnly && g.maskedShadingEnabled(view, s)
	for i := range groups {
		index := i
		if order != nil {
			index = order[i].index
		}
		group := &groups[index]
		if !group.MatchesLayer(layerMask) {
			continue
		}
		if !group.IsReady() {
			continue
		}
		state := group.viewStateForView(view.Key())
		if state.visibleCount == 0 {
			continue
		}
		if state.geometry.culled && count == 0 {
			continue
		}
		split := state.static != nil && state.static.split
		compact := split && state.static.paged && state.static.chunks[0].pages.compact
		specialized := specialize && split && !group.shadowCaster && group.EffectiveLayer() == RenderLayerWorld
		active := vk.Pipeline(pipeline.Handle)
		if depthOnly {
			if !split || !group.maskedDepthSelected() {
				continue
			}
			active = vk.Pipeline(s.RenderId.maskedDepthPipeline.Handle)
		} else if specialized {
			active = vk.Pipeline(s.RenderId.maskedShadingPipeline.Handle)
		} else if split {
			active = vk.Pipeline(s.RenderId.staticPipeline.Handle)
		}
		groupLayout := layout
		if compact {
			groupLayout = s.RenderId.pagedLayout
			switch {
			case depthOnly:
				active = vk.Pipeline(s.RenderId.pagedDepthPipeline.Handle)
			case specialized:
				active = vk.Pipeline(s.RenderId.pagedShadingPipeline.Handle)
			default:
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
			} else {
				debug = false
			}
		}
		materialSet := vk.DescriptorSet(state.InstanceDriverData.descriptorSets[frame].Handle)
		if !compact {
			scratch.bindSet(cmd, vk.PipelineLayout(groupLayout.Handle), materialSet)
		}
		if state.static != nil {
			mesh := &group.Mesh.MeshId
			vk.CmdBindIndexBuffer(cmd, vk.Buffer(mesh.indexBuffer.Handle), 0, vulkan_const.IndexTypeUint32)
			for j := range state.static.chunks {
				if state.static.chunks[j].inactive {
					continue
				}
				f := &state.static.chunks[j].frames[frame]
				at := f.chunk.template.CommandOffset(0)
				// A shadow repair can reuse the exact same visibility cut.
				// Its count is already known from this slot's completed fence.
				// Avoid another indirect fetch, especially for empty chunks.
				if f.cachedCaster && f.batch.Words[at+1] == 0 {
					continue
				}
				if compact {
					scratch.pagedSets = [2]vk.DescriptorSet{materialSet, vk.DescriptorSet(f.chunk.pages.src.sets[0].Handle)}
					vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointGraphics, vk.PipelineLayout(groupLayout.Handle), 0, 2, &scratch.pagedSets[0], 0, nil)
				}
				if f.key.ranged && len(f.draws) == 0 {
					continue
				}
				n := scratch.staticBindings(vk.Buffer(mesh.vertexBuffer.Handle), f, split)
				vk.CmdBindVertexBuffers(cmd, 0, n, &scratch.buffers[0], &scratch.offsets[0])
				buffer := scratch.buffers[1]
				if f.cachedCaster {
					vk.CmdDrawIndexed(cmd, mesh.indexCount, f.batch.Words[at+1], 0, 0, 0)
				} else if f.leader != nil {
					// The material owns its mesh command and fenced tail, but
					// consumes the leader's visibility stream.
					vk.CmdDrawIndexedIndirect(cmd, vk.Buffer(f.block.buffer.Handle), f.header.offset+vk.DeviceSize(at)*4, 1, 20)
				} else if f.key.ranged {
					vk.CmdDrawIndexedIndirect(cmd, buffer, vk.DeviceSize(f.chunk.template.InstanceOffset(1))*4, uint32(len(f.draws)), 20)
				} else if !f.key.direct {
					vk.CmdDrawIndexedIndirect(cmd, buffer, f.chunk.output.offset+vk.DeviceSize(at)*4, 1, 20)
				} else if n := f.batch.Words[at+1]; n > 0 {
					vk.CmdDrawIndexed(cmd, mesh.indexCount, n, 0, 0, 0)
				} else {
					continue
				}
				staticDraws++
				if order != nil && order[i].ordered {
					g.passes.geometry.Static.MaskedOrderedDraws++
					if index != i {
						g.passes.geometry.Static.MaskedReorderedDraws++
					}
				}
				if specialized {
					g.passes.geometry.Static.MaskedSpecializedDraws++
				}
			}
			continue
		}
		// Bind contiguous mesh and instance streams together on the first
		// page. Later page changes only replace the mesh binding.
		instances := vk.Buffer(state.instanceBuffer.buffers[frame].Handle)
		pair := state.instanceBuffer.bindingId == 1 && len(state.boundBuffers) == 0
		if !pair {
			scratch.bindVertex(cmd, uint32(state.instanceBuffer.bindingId), instances, 0)
		}
		bindMesh := func(vertices, indices vk.Buffer) {
			if pair {
				scratch.buffers[0], scratch.buffers[1] = vertices, instances
				scratch.offsets[0], scratch.offsets[1] = 0, 0
				vk.CmdBindVertexBuffers(cmd, 0, 2, &scratch.buffers[0], &scratch.offsets[0])
				pair = false
			} else {
				scratch.bindVertex(cmd, 0, vertices, 0)
			}
			vk.CmdBindIndexBuffer(cmd, indices, 0, vulkan_const.IndexTypeUint32)
		}
		for k := range state.boundBuffers {
			b := &state.boundBuffers[k]
			if b.size > 0 {
				scratch.bindVertex(cmd, uint32(b.bindingId), vk.Buffer(b.buffers[frame].Handle), 0)
			}
		}
		if count > 0 || (len(state.geometry.ranges) == 0 && len(state.geometry.indirect) == 0) {
			meshId := group.Mesh.MeshId
			if state.geometry.original != nil {
				meshId = state.geometry.original.MeshId
			}
			bindMesh(vk.Buffer(meshId.vertexBuffer.Handle), vk.Buffer(meshId.indexBuffer.Handle))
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
				if bound.block != nil {
					vertex = bound.block.buffer
					index = vertex
				}
				bindMesh(vk.Buffer(vertex.Handle), vk.Buffer(index.Handle))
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
				vk.CmdPushConstants(cmd, vk.PipelineLayout(groupLayout.Handle), vk.ShaderStageFlags(vulkan_const.ShaderStageFragmentBit), 0, 16, unsafe.Pointer(&r.color[0]))
			}
			vk.CmdDrawIndexed(cmd, r.count, r.instances, r.first, 0, r.instance)
		}
		if debug {
			vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointGraphics, vk.Pipeline(pipeline.Handle))
			writePushConstants(s, cmd, vk.PipelineLayout(layout.Handle), pushConstantData)
		}
	}
	return staticDraws
}

type combinedTargetSpec struct {
	premultiplied bool
	scene         bool
	sort          int
	color         *Texture
	position      *Texture
	normal        *Texture
}

func (g *GPUDevice) combinedTargetSpecs(passes []*RenderPass) []combinedTargetSpec {
	defer tracing.NewRegion("Vulkan.combinedTargetSpecs").End()
	blankTex, err := g.Painter.caches.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		slog.Error("failed to load fallback combine texture", "error", err)
		return nil
	}
	specs := g.Painter.drawScratch.specs[:0]
	for i, p := range passes {
		tex := p.SelectOutputAttachment(g)
		if tex == nil || p.construction.SkipCombine {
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
			premultiplied: p.construction.Name == "ui_css",
			scene:         p.construction.Name == "opaque",
			sort:          passes[i].construction.Sort,
			color:         tex,
			position:      pTex,
			normal:        nTex,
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
	return dst
}

func (g *GPUDevice) prepCombinedTargets(passes []*RenderPass) *combinedTargetDrawEntry {
	defer tracing.NewRegion("Vulkan.prepCombinedTargets").End()
	scratch := &g.Painter.drawScratch
	specs := g.combinedTargetSpecs(passes)
	if len(specs) == 0 {
		return nil
	}
	scratch.specs = specs
	defer clear(specs)
	scratch.signature = appendCombinedTargetSignature(scratch.signature[:0], specs)
	combineMat, err := g.Painter.caches.MaterialCache().Material(assets.MaterialDefinitionCombine)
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

func (g *GPUDevice) combineTargets(entry *combinedTargetDrawEntry, view RenderViewFrame) *TextureId {
	defer tracing.NewRegion("Vulkan.combineTargets").End()
	draws, combinePass, ok := entry.DrawsAndPass()
	if !ok {
		return nil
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
		if view.Target() == nil && len(mi.Textures) >= 2 {
			g.temporal.record(g, cmd.buffer, mi.Textures[0], mi.Textures[1])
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

type uiDrawRange struct {
	draw, group int
	first       uint32
	placement   UIPaintPlacement
}

// Sort captured instances, then batch adjacent compatible ranges only. Reusing
// vertex buffers and descriptors must not change A/B/A painter order.
func (g *GPUDevice) renderOrderedUI(cmd vk.CommandBuffer, draws []ShaderDraw, materials []*Material, active []bool, view RenderViewFrame, mask RenderLayerMask, extent vk.Extent2D) {
	scratch := &g.Painter.drawScratch
	entries := scratch.ui[:0]
	for i := range draws {
		if !active[i] {
			continue
		}
		for j := range draws[i].instanceGroups {
			group := &draws[i].instanceGroups[j]
			if !group.IsReady() || !group.MatchesLayer(mask) {
				continue
			}
			state := group.viewStateForView(view.Key())
			for k, p := range state.frameData.uiOrder {
				entries = append(entries, uiDrawRange{i, j, uint32(k), p})
			}
		}
	}
	scratch.ui = entries
	defer clear(entries)
	slices.SortStableFunc(entries, func(a, b uiDrawRange) int {
		if c := cmp.Compare(a.placement.RootZ, b.placement.RootZ); c != 0 {
			return c
		}
		if c := cmp.Compare(a.placement.Manager, b.placement.Manager); c != 0 {
			return c
		}
		return cmp.Compare(a.placement.Order, b.placement.Order)
	})
	for i := 0; i < len(entries); {
		e := &entries[i]
		end := i + 1
		for end < len(entries) {
			n := &entries[end]
			if n.draw != e.draw || n.group != e.group || n.first != e.first+uint32(end-i) || n.placement.Axes != e.placement.Axes || !slices.Equal(n.placement.ExtraAxes, e.placement.ExtraAxes) {
				break
			}
			end++
		}
		shader := materials[e.draw].Shader
		groups := draws[e.draw].instanceGroups[e.group : e.group+1]
		draw := func() {
			g.renderInstanceRange(cmd, false, groups, nil, shader, unsafe.Pointer(&e.placement.Axes), view, mask, e.first, uint32(end-i))
		}
		if len(e.placement.ExtraAxes) == 0 {
			draw()
		} else {
			for rect := range uiClipScissors(extent, e.placement.ExtraAxes) {
				scratch.scissor = rect
				vk.CmdSetScissor(cmd, 0, 1, &scratch.scissor)
				draw()
			}
			scratch.scissor = vk.Rect2D{Extent: extent}
			vk.CmdSetScissor(cmd, 0, 1, &scratch.scissor)
		}
		i = end
	}
}

// Custom shaders and deeply nested transformed boxes can exceed the available
// fragment push constants. Intersect their remaining slabs at pixel centers,
// combining identical adjacent scanlines into one native scissor rectangle.
func uiClipScissors(extent vk.Extent2D, axes []matrix.Vec4) func(func(vk.Rect2D) bool) {
	return func(yield func(vk.Rect2D) bool) {
		var run vk.Rect2D
		w, h := float64(extent.Width), float64(extent.Height)
		for row := uint32(0); row < extent.Height; row++ {
			y := h/2 - float64(row) - 0.5
			left, right := 0.0, w-1
			for _, a := range axes {
				ax := float64(a[0])
				bias := ax*(0.5-w/2) + float64(a[1])*y + float64(a[2])
				half := float64(a[3])
				if ax == 0 {
					if math.Abs(bias) > half {
						right = -1
						break
					}
					continue
				}
				x0, x1 := (-half-bias)/ax, (half-bias)/ax
				left = max(left, math.Ceil(min(x0, x1)))
				right = min(right, math.Floor(max(x0, x1)))
				if left > right {
					break
				}
			}
			visible := left <= right
			if visible && run.Extent.Height != 0 && int32(left) == run.Offset.X && uint32(right-left+1) == run.Extent.Width {
				run.Extent.Height++
				continue
			}
			if run.Extent.Height != 0 && !yield(run) {
				return
			}
			run = vk.Rect2D{}
			if visible {
				run.Offset = vk.Offset2D{X: int32(left), Y: int32(row)}
				run.Extent = vk.Extent2D{Width: uint32(right - left + 1), Height: 1}
			}
		}
		if run.Extent.Height != 0 {
			yield(run)
		}
	}
}
