/******************************************************************************/
/* gpu_device_drawing_vulkan.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"log/slog"
	"runtime"
	"slices"
	"strconv"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

type boundBufferInfo struct {
	info        vk.DescriptorBufferInfo
	boundBuffer *ShaderBuffer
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
	// Passes are recorded one at a time, so they share the device's lists.
	scratch := &g.drawScratch
	doDrawings := slices.Grow(scratch.active[:0], len(drawings))[:len(drawings)]
	viewMaterials := slices.Grow(scratch.materials[:0], len(drawings))[:len(drawings)]
	scratch.active, scratch.materials = doDrawings, viewMaterials
	defer clear(viewMaterials)
	{
		var p runtime.Pinner
		allWrites := scratch.writes[:0]
		for i := range drawings {
			d := &drawings[i]
			viewMaterials[i] = g.materialForRenderView(view, d.material)
			allWrites, doDrawings[i] = g.writeDrawingDescriptors(allWrites, viewMaterials[i], d.instanceGroups, lights, shadows, view, layerMask, &p)
		}
		if len(allWrites) > 0 {
			t := tracing.NewRegion("Vulkan.Draw.UpdateDescriptorSets")
			vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), uint32(len(allWrites)), &allWrites[0], 0, nil)
			runtime.KeepAlive(allWrites)
			t.End()
		}
		p.Unpin()
		// Drop the written infos' pointers before the list is reused.
		clear(allWrites)
		scratch.writes = allWrites[:0]
	}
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
	clears := slices.Grow(scratch.clears[:0], len(renderPass.construction.ImageClears))[:len(renderPass.construction.ImageClears)]
	scratch.clears = clears
	for i := range renderPass.construction.ImageClears {
		c := &renderPass.construction.ImageClears[i]
		clears[i] = vk.ClearValue{}
		if c.IsDepth {
			clears[i].SetDepthStencil(c.Depth, c.Stencil)
		} else {
			clears[i].SetColor([]float32{c.R, c.G, c.B, c.A})
		}
	}
	renderPass.beginNextSubpass(g.Painter.currentFrame, ext, clears, &g.geometry.compute)
	if renderPass.construction.Name == "ui_css" {
		g.renderOrderedUI(renderPass.activeSecondaryCommand().buffer, drawings, viewMaterials, doDrawings, view, layerMask, ext)
	} else {
		for i := range drawings {
			d := &drawings[i]
			if doDrawings[i] {
				shader := viewMaterials[i].Shader
				s := &shader.RenderId
				g.renderEach(renderPass.activeSecondaryCommand().buffer,
					s.graphicsPipeline, s.pipelineLayout, d.instanceGroups, shader, d.pushConstantData, view, layerMask)
			}
		}
	}
	renderPass.ExecuteSecondaryCommands()
	for i := range renderPass.subpasses {
		renderPass.beginNextSubpass(g.Painter.currentFrame, ext, clears, nil)
		g.recordSubpass(renderPass, i)
		renderPass.ExecuteSecondaryCommands()
	}
	renderPass.endSubpasses()
	// TODO:  Make this more generic so that there can be a sequence of stages
	// that require other stages to be done. For now I'm just adding the pre and
	// post stages to make sure shadows go first
	g.Painter.forceQueueCommand(*renderPass.activePrimaryCommand(), renderPass.IsShadowPass())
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
	g.Painter.forceQueueCommand(*cmd, false)
	defer g.cleanupCombined(cmd, combined)

	region, ok := colorBlitRegion(img, swapChain.Extent.Width(), swapChain.Extent.Height())
	if !ok || !img.IsValid() {
		return
	}
	// Kept on the device: a local passed to Vulkan would escape to the heap.
	g.drawScratch.blit = region

	g.TransitionImageLayout(&swapChain.Images[idxSF],
		gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit,
		gpu_types.AccessTransferWriteBit, cmd)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutTransferSrcOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessTransferReadBit, cmd)
	vk.CmdBlitImage(cmd.buffer, vk.Image(img.Image.Handle), img.Layout.ToVulkan(),
		vk.Image(swapChain.Images[idxSF].Image.Handle), vulkan_const.ImageLayoutTransferDstOptimal,
		1, &g.drawScratch.blit, vulkan_const.FilterLinear)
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
	g.Painter.forceQueueCommand(*cmd, false)
	defer g.cleanupCombined(cmd, combined)
	region, ok := colorBlitRegion(img, int32(targetTexture.Width), int32(targetTexture.Height))
	if !ok || !img.IsValid() || !targetTexture.TextureId.IsValid() {
		return
	}
	g.drawScratch.blit = region
	g.TransitionImageLayout(&targetTexture.TextureId,
		gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit,
		gpu_types.AccessTransferWriteBit, cmd)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutTransferSrcOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessTransferReadBit, cmd)
	vk.CmdBlitImage(cmd.buffer, vk.Image(img.Image.Handle), img.Layout.ToVulkan(),
		vk.Image(targetTexture.Image.Handle), vulkan_const.ImageLayoutTransferDstOptimal,
		1, &g.drawScratch.blit, vulkan_const.FilterLinear)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutColorAttachmentOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)
	g.TransitionImageLayout(&targetTexture.TextureId, gpu_types.ImageLayoutShaderReadOnlyOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessShaderReadBit, cmd)
}

// writeDrawingDescriptors uploads each group's instance data and appends to
// allWrites the descriptor writes the groups need. It reports whether any
// group has something to draw.
func (g *GPUDevice) writeDrawingDescriptors(allWrites []vk.WriteDescriptorSet, material *Material, groups []DrawInstanceGroup, lights LightsForRender, shadows []TextureId, view RenderViewFrame, layerMask RenderLayerMask, p *runtime.Pinner) ([]vk.WriteDescriptorSet, bool) {
	defer tracing.NewRegion("Vulkan.writeDrawingDescriptors").End()
	var boundBufferInfos []boundBufferInfo
	shouldDraw := false
	addWrite := func(write vk.WriteDescriptorSet) {
		p.Pin(write.PImageInfo)
		p.Pin(write.PBufferInfo)
		p.Pin(write.PTexelBufferView)
		allWrites = append(allWrites, write)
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
		if err := g.resizeBuffers(material, group, state); err != nil {
			slog.Error("failed to resize draw instance buffers", "error", err)
			continue
		}
		group.UpdateDataForView(g, g.Painter.currentFrame, lights, view.Key())
		if !group.AnyVisibleForView(view.Key()) {
			continue
		}
		g.prepareGeometry(group, state, view, lights)
		set := state.InstanceDriverData.descriptorSets[g.Painter.currentFrame]
		globalBuffer, err := g.globalUniformBuffer(view.Key(), g.Painter.currentFrame)
		if err != nil {
			slog.Error("failed to resolve global uniform buffer", "error", err)
			continue
		}
		boundBufferInfos = boundBufferInfos[:0]
		for k := range state.boundBuffers {
			if state.boundBuffers[k].size > 0 {
				boundBufferInfos = append(boundBufferInfos, boundBufferInfo{
					info: bufferInfo(vk.Buffer(state.boundBuffers[k].buffers[g.Painter.currentFrame].Handle),
						vk.DeviceSize(state.boundBuffers[k].size)),
					boundBuffer: &state.boundBuffers[k],
				})
			}
		}
		texCount := len(group.MaterialInstance.Textures)
		if len(state.imageInfos) != texCount {
			state.imageInfos = make([]gpu_types.DescriptorImageInfo, texCount)
			state.descriptorCache.Invalidate()
		}
		var shadowMaps [MaxLocalLights]*TextureId
		var shadowCubeMaps [MaxLocalLights]*TextureId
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
				continue
			}
			if group.MaterialInstance.ReceivesShadows {
				for j := range MaxLocalLights {
					sm := &g.Painter.fallbackShadowMap.TextureId
					smCube := &g.Painter.fallbackCubeShadowMap.TextureId
					if len(shadows) > j {
						if shadows[j].IsValid() {
							sm = &shadows[j]
						}
					}
					shadowMaps[j] = sm
					shadowCubeMaps[j] = smCube
				}
			}
		}
		signature := descriptorSignatureForDrawGroup(material, group, state, g.Painter.currentFrame,
			g.descriptorGeneration, set, globalBuffer, boundBufferInfos, shadowMaps[:], shadowCubeMaps[:])
		shouldDraw = true
		if !state.descriptorCache.ShouldWrite(g.Painter.currentFrame, signature) {
			continue
		}
		// The infos below must live until the writes are submitted, so they
		// are allocated, but only on the rare frames that write descriptors.
		globalInfo := []vk.DescriptorBufferInfo{
			bufferInfo(vk.Buffer(globalBuffer.Handle),
				vk.DeviceSize(unsafe.Sizeof(*(*GlobalShaderData)(nil)))),
		}
		addWrite(prepareSetWriteBuffer(vk.DescriptorSet(set.Handle), globalInfo,
			0, vulkan_const.DescriptorTypeUniformBuffer))
		if texCount > 0 {
			vkImageInfos := make([]vk.DescriptorImageInfo, len(state.imageInfos))
			for j := range state.imageInfos {
				vkImageInfos[j].Sampler = vk.Sampler(state.imageInfos[j].Sampler.Handle)
				vkImageInfos[j].ImageView = vk.ImageView(state.imageInfos[j].ImageView.Handle)
				vkImageInfos[j].ImageLayout = vulkan_const.ImageLayout(state.imageInfos[j].ImageLayout)
			}
			addWrite(prepareSetWriteImage(vk.DescriptorSet(set.Handle), vkImageInfos, 1, false))
			if group.MaterialInstance.ReceivesShadows {
				addWrite(prepareSetWriteImage(vk.DescriptorSet(set.Handle), shadowImageInfos(&shadowMaps), 2, false))
				addWrite(prepareSetWriteImage(vk.DescriptorSet(set.Handle), shadowImageInfos(&shadowCubeMaps), 3, false))
			}
			for k := range boundBufferInfos {
				addWrite(prepareSetWriteBuffer(vk.DescriptorSet(set.Handle),
					[]vk.DescriptorBufferInfo{boundBufferInfos[k].info},
					uint32(boundBufferInfos[k].boundBuffer.bindingId),
					vulkan_const.DescriptorTypeStorageBuffer))
			}
		}
	}
	return allWrites, shouldDraw
}

// shadowImageInfos describes shadow maps for a descriptor write.
func shadowImageInfos(maps *[MaxLocalLights]*TextureId) []vk.DescriptorImageInfo {
	infos := make([]vk.DescriptorImageInfo, len(maps))
	for i, m := range maps {
		infos[i] = imageInfoVk(vk.ImageView(m.View.Handle), vk.Sampler(m.Sampler.Handle))
	}
	return infos
}

func descriptorSignatureForDrawGroup(material *Material, group *DrawInstanceGroup, state *DrawInstanceViewState, frame int,
	descriptorGeneration uint64, set gpu_types.DescriptorSet, globalBuffer gpu_types.Buffer, boundBufferInfos []boundBufferInfo, shadowMaps []*TextureId, shadowCubeMaps []*TextureId) DescriptorWriteSignature {
	signature := NewDescriptorWriteSignature()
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
	for i := range boundBufferInfos {
		buffer := boundBufferInfos[i].boundBuffer
		signature.AddInt(buffer.bindingId)
		signature.AddUintptr(buffer.size)
		signature.AddHandle(buffer.buffers[frame].GpuHandle)
	}
	for i := range state.imageInfos {
		signature.AddHandle(state.imageInfos[i].Sampler.GpuHandle)
		signature.AddHandle(state.imageInfos[i].ImageView.GpuHandle)
		signature.AddInt(int(state.imageInfos[i].ImageLayout))
	}
	for i := range shadowMaps {
		addTextureIdToDescriptorSignature(&signature, shadowMaps[i])
	}
	for i := range shadowCubeMaps {
		addTextureIdToDescriptorSignature(&signature, shadowCubeMaps[i])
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

func (g *GPUDevice) renderEach(cmd vk.CommandBuffer, pipeline gpu_types.Pipeline, layout gpu_types.PipelineLayout, groups []DrawInstanceGroup, s *Shader, pushConstantData unsafe.Pointer, view RenderViewFrame, layerMask RenderLayerMask) {
	g.renderInstanceRange(cmd, pipeline, layout, groups, s, pushConstantData, view, layerMask, 0, 0)
}

func (g *GPUDevice) renderInstanceRange(cmd vk.CommandBuffer, pipeline gpu_types.Pipeline, layout gpu_types.PipelineLayout, groups []DrawInstanceGroup, s *Shader, pushConstantData unsafe.Pointer, view RenderViewFrame, layerMask RenderLayerMask, first, count uint32) {
	defer tracing.NewRegion("Vulkan.renderEach").End()
	vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointGraphics, vk.Pipeline(pipeline.Handle))
	writePushConstants(s, cmd, vk.PipelineLayout(layout.Handle), pushConstantData)
	frame := g.Painter.currentFrame
	for i := range groups {
		group := &groups[i]
		if !group.MatchesLayer(layerMask) {
			continue
		}
		state := group.viewStateForView(view.Key())
		if !group.IsReady() || state.visibleCount == 0 {
			continue
		}
		if state.geometry.culled && count == 0 {
			continue
		}
		groupLayout := layout
		debug := state.geometry.debug && count == 0
		if debug {
			if special := g.geometryDebugShader(s); special != nil {
				groupLayout = special.RenderId.pipelineLayout
				vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointGraphics, vk.Pipeline(special.RenderId.graphicsPipeline.Handle))
			} else {
				debug = false
			}
		}
		g.bindDescriptorSet(cmd, vk.PipelineLayout(groupLayout.Handle),
			vk.DescriptorSet(state.InstanceDriverData.descriptorSets[frame].Handle))
		g.bindInstanceBuffers(cmd, state)
		if count > 0 || len(state.geometry.ranges) == 0 {
			meshId := group.Mesh.MeshId
			if state.geometry.original != nil {
				meshId = state.geometry.original.MeshId
			}
			g.bindVertexBuffer(cmd, 0, vk.Buffer(meshId.vertexBuffer.Handle), 0)
			vk.CmdBindIndexBuffer(cmd, vk.Buffer(meshId.indexBuffer.Handle), 0, vulkan_const.IndexTypeUint32)
			n := count
			if n == 0 {
				n = uint32(state.visibleCount)
			}
			vk.CmdDrawIndexed(cmd, meshId.indexCount, n, 0, 0, first)
			continue
		}
		var bound *geometryPage
		if len(state.geometry.indirect) > 0 {
			buffer := g.geometry.compute.frames[frame].block.buffer
			for _, r := range state.geometry.indirect {
				bound = g.bindGeometryPage(cmd, group, bound, r.page)
				vk.CmdDrawIndexedIndirect(cmd, vk.Buffer(buffer.Handle), vk.DeviceSize(r.offset)*4, r.runs, 20)
			}
			continue
		}
		for j := range state.geometry.ranges {
			r := &state.geometry.ranges[j]
			bound = g.bindGeometryPage(cmd, group, bound, r.page)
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
}

// drawScratch holds what recording a pass rebuilds every time, so drawing
// does not allocate. The render thread records one pass at a time, so a
// single set serves every pass.
type drawScratch struct {
	active    []bool
	materials []*Material
	writes    []vk.WriteDescriptorSet
	clears    []vk.ClearValue
	// Native calls take these through pointers, which would make arrays
	// declared in each call escape to the heap; Vulkan reads them during the
	// call, so they can be reused.
	descriptorSets [1]vk.DescriptorSet
	dynamicOffsets [1]uint32
	buffers        [1]vk.Buffer
	offsets        [1]vk.DeviceSize
	scissor        vk.Rect2D
	uiConstants    uiPaintConstants // what the ordered UI pass last pushed
	blit           vk.ImageBlit
	subpassImages  []vk.DescriptorImageInfo
	// The swapchain composite is described by the same specs every frame;
	// keeping its signature avoids building a new string each frame.
	combineSpecs    []combinedTargetSpec
	signature       []byte
	signatureString string
}

func (g *GPUDevice) bindDescriptorSet(cmd vk.CommandBuffer, layout vk.PipelineLayout, set vk.DescriptorSet) {
	s := &g.drawScratch
	s.descriptorSets[0], s.dynamicOffsets[0] = set, 0
	vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointGraphics,
		layout, 0, 1, &s.descriptorSets[0], 0, &s.dynamicOffsets[0])
}

func (g *GPUDevice) bindVertexBuffer(cmd vk.CommandBuffer, binding uint32, buffer vk.Buffer, offset vk.DeviceSize) {
	s := &g.drawScratch
	s.buffers[0], s.offsets[0] = buffer, offset
	vk.CmdBindVertexBuffers(cmd, binding, 1, &s.buffers[0], &s.offsets[0])
}

// bindInstanceBuffers binds the view state's per-instance vertex buffers.
func (g *GPUDevice) bindInstanceBuffers(cmd vk.CommandBuffer, state *DrawInstanceViewState) {
	frame := g.Painter.currentFrame
	g.bindVertexBuffer(cmd, uint32(state.instanceBuffer.bindingId),
		vk.Buffer(state.instanceBuffer.buffers[frame].Handle), 0)
	g.bindBoundBuffers(cmd, state)
}

// bindBoundBuffers binds the view state's named instance buffers.
func (g *GPUDevice) bindBoundBuffers(cmd vk.CommandBuffer, state *DrawInstanceViewState) {
	frame := g.Painter.currentFrame
	for k := range state.boundBuffers {
		if state.boundBuffers[k].size > 0 {
			g.bindVertexBuffer(cmd, uint32(state.boundBuffers[k].bindingId),
				vk.Buffer(state.boundBuffers[k].buffers[frame].Handle), 0)
		}
	}
}

// bindGeometryPage binds page's vertex and index data unless bound, the
// page bound last, is the same page. It returns the page now bound.
func (g *GPUDevice) bindGeometryPage(cmd vk.CommandBuffer, group *DrawInstanceGroup, bound, page *geometryPage) *geometryPage {
	if bound == page {
		return bound
	}
	vertex, index := group.Mesh.MeshId.vertexBuffer, group.Mesh.MeshId.indexBuffer
	if page.block != nil {
		vertex = page.block.buffer
		index = vertex
	}
	g.bindVertexBuffer(cmd, 0, vk.Buffer(vertex.Handle), vk.DeviceSize(page.offset))
	vk.CmdBindIndexBuffer(cmd, vk.Buffer(index.Handle), vk.DeviceSize(page.indexOffset), vulkan_const.IndexTypeUint32)
	return page
}

// maxSubpassImages is how many earlier attachments a subpass can read.
const maxSubpassImages = 10

// recordSubpass draws subpass index of renderPass: one quad that reads the
// attachments written by the passes before it.
func (g *GPUDevice) recordSubpass(renderPass *RenderPass, index int) {
	s := &renderPass.subpasses[index]
	cmd := renderPass.activeSubpassCommand(index).buffer
	vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointGraphics,
		vk.Pipeline(s.shader.RenderId.graphicsPipeline.Handle))
	set := vk.DescriptorSet(renderPass.activeSubpassDescriptorSet(index, g.Painter.currentFrame).Handle)
	g.writeSubpassImages(renderPass, s, set)
	g.bindDescriptorSet(cmd, vk.PipelineLayout(s.shader.RenderId.pipelineLayout.Handle), set)
	mid := &s.renderQuad.MeshId
	g.bindVertexBuffer(cmd, 0, vk.Buffer(mid.vertexBuffer.Handle), 0)
	vk.CmdBindIndexBuffer(cmd, vk.Buffer(mid.indexBuffer.Handle), 0, vulkan_const.IndexTypeUint32)
	vk.CmdDrawIndexed(cmd, mid.indexCount, 1, 0, 0, 0)
}

// writeSubpassImages points the subpass's input attachments at this frame's
// images.
func (g *GPUDevice) writeSubpassImages(renderPass *RenderPass, s *RenderPassSubpass, set vk.DescriptorSet) {
	count := len(s.sampledImages)
	if count > maxSubpassImages {
		slog.Error("not enough descriptor writes for this action")
		count = maxSubpassImages
	}
	if count == 0 {
		return
	}
	scratch := &g.drawScratch
	infos := slices.Grow(scratch.subpassImages[:0], count)[:count]
	writes := slices.Grow(scratch.writes[:0], count)[:count]
	for j := range count {
		t := &renderPass.textures[s.sampledImages[j]].TextureId
		infos[j] = imageInfoVk(vk.ImageView(t.View.Handle), vk.Sampler(t.Sampler.Handle))
		writes[j] = prepareSetWriteImage(set, infos[j:j+1], uint32(j), true)
	}
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), uint32(count), &writes[0], 0, nil)
	clear(writes)
	scratch.subpassImages, scratch.writes = infos[:0], writes[:0]
}

type combinedTargetSpec struct {
	premultiplied bool
	sort          int
	color         *Texture
	position      *Texture
	normal        *Texture
}

// appendCombinedTargetSpecs appends to specs what combining passes' outputs
// draws.
func (g *GPUDevice) appendCombinedTargetSpecs(specs []combinedTargetSpec, passes []*RenderPass) []combinedTargetSpec {
	defer tracing.NewRegion("Vulkan.combinedTargetSpecs").End()
	blankTex, err := g.Painter.caches.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		slog.Error("failed to load fallback combine texture", "error", err)
		return specs
	}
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

// appendCombinedTargetSignature appends to dst the key that identifies the
// combine drawings for specs.
func appendCombinedTargetSignature(dst []byte, specs []combinedTargetSpec) []byte {
	defer tracing.NewRegion("Vulkan.combinedTargetSignature").End()
	for i := range specs {
		dst = strconv.AppendInt(dst, int64(specs[i].sort), 10)
		dst = append(dst, ':')
		dst = appendCombinedTextureSignature(dst, specs[i].color)
		dst = append(dst, ',')
		dst = appendCombinedTextureSignature(dst, specs[i].position)
		dst = append(dst, ',')
		dst = appendCombinedTextureSignature(dst, specs[i].normal)
		dst = append(dst, ';')
	}
	return dst
}

func appendCombinedTextureSignature(dst []byte, texture *Texture) []byte {
	if texture == nil {
		return dst
	}
	dst = append(dst, texture.Key...)
	dst = append(dst, '@')
	dst = strconv.AppendUint(dst, uint64(uintptr(unsafe.Pointer(texture))), 16)
	dst = append(dst, ':')
	return strconv.AppendUint(dst, uint64(uintptr(texture.TextureId.View.Handle)), 16)
}

// combinedTargetsKey returns the specs and signature for combining passes,
// built into reused memory. The signature string is only rebuilt when it
// differs from the last one.
func (g *GPUDevice) combinedTargetsKey(passes []*RenderPass) ([]combinedTargetSpec, string) {
	s := &g.drawScratch
	clear(s.combineSpecs)
	s.combineSpecs = g.appendCombinedTargetSpecs(s.combineSpecs[:0], passes)
	s.signature = appendCombinedTargetSignature(s.signature[:0], s.combineSpecs)
	if string(s.signature) != s.signatureString {
		s.signatureString = string(s.signature)
	}
	return s.combineSpecs, s.signatureString
}

func (g *GPUDevice) prepCombinedTargets(passes []*RenderPass) *combinedTargetDrawEntry {
	defer tracing.NewRegion("Vulkan.prepCombinedTargets").End()
	specs, signature := g.combinedTargetsKey(passes)
	if signature == "" {
		return nil
	}
	combineMat, err := g.Painter.caches.MaterialCache().Material(assets.MaterialDefinitionCombine)
	if err != nil {
		slog.Error("failed to load the combine material", "error", err)
		return nil
	}
	g.Painter.caches.ShaderCache().CreatePending()
	entry, err := g.Painter.combinedTargets.Prepare(g, signature, specs, combineMat,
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
