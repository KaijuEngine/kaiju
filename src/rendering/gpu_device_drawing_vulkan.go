/******************************************************************************/
/* gpu_device_drawing_vulkan.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"cmp"
	"log/slog"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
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
	drawingAnything := false
	doDrawings := make([]bool, len(drawings))
	viewMaterials := make([]*Material, len(drawings))
	{
		var p runtime.Pinner
		allWrites := []vk.WriteDescriptorSet{}
		for i := range drawings {
			d := &drawings[i]
			viewMaterials[i] = g.materialForRenderView(view, d.material)
			writes, shouldDraw := g.writeDrawingDescriptors(viewMaterials[i], d.instanceGroups, lights, shadows, view, layerMask, &p)
			allWrites = append(allWrites, writes...)
			doDrawings[i] = shouldDraw
			drawingAnything = drawingAnything || doDrawings[i]
		}
		if len(allWrites) > 0 {
			t := tracing.NewRegion("Vulkan.Draw.UpdateDescriptorSets")
			vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), uint32(len(allWrites)), &allWrites[0], 0, nil)
			runtime.KeepAlive(allWrites)
			t.End()
		}
		p.Unpin()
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
	clears := make([]vk.ClearValue, len(renderPass.construction.ImageClears))
	for i := range renderPass.construction.ImageClears {
		c := &renderPass.construction.ImageClears[i]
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
		s := &renderPass.subpasses[i]
		renderPass.beginNextSubpass(g.Painter.currentFrame, ext, clears, nil)
		cmd := renderPass.activeSubpassCommand(i)
		vk.CmdBindPipeline(cmd.buffer, vulkan_const.PipelineBindPointGraphics,
			vk.Pipeline(s.shader.RenderId.graphicsPipeline.Handle))
		imageInfos := make([]vk.DescriptorImageInfo, len(s.sampledImages))
		descriptorWrites := [10]vk.WriteDescriptorSet{}
		//descriptorWrites := make([]vk.WriteDescriptorSet, len(s.sampledImages))
		set := renderPass.activeSubpassDescriptorSet(i, g.Painter.currentFrame)
		for j := range s.sampledImages {
			if j >= len(descriptorWrites) {
				slog.Error("not enough descriptor writes for this action")
				break
			}
			t := &renderPass.textures[s.sampledImages[j]].TextureId
			imageInfos[j] = imageInfoVk(vk.ImageView(t.View.Handle), vk.Sampler(t.Sampler.Handle))
			descriptorWrites[j] = prepareSetWriteImage(vk.DescriptorSet(set.Handle), imageInfos[j:j+1], uint32(j), true)
		}
		vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), uint32(len(imageInfos)), &descriptorWrites[0], 0, nil)
		ds := [...]vk.DescriptorSet{vk.DescriptorSet(set.Handle)}
		dsOffsets := [...]uint32{0}
		vk.CmdBindDescriptorSets(cmd.buffer, vulkan_const.PipelineBindPointGraphics,
			vk.PipelineLayout(s.shader.RenderId.pipelineLayout.Handle), 0, uint32(len(ds)), &ds[0], 0, &dsOffsets[0])
		mid := &s.renderQuad.MeshId
		vb := [...]vk.Buffer{vk.Buffer(mid.vertexBuffer.Handle)}
		vbOffsets := [...]vk.DeviceSize{0}
		vk.CmdBindVertexBuffers(cmd.buffer, 0, 1, &vb[0], &vbOffsets[0])
		vk.CmdBindIndexBuffer(cmd.buffer, vk.Buffer(mid.indexBuffer.Handle), 0, vulkan_const.IndexTypeUint32)
		vk.CmdDrawIndexed(cmd.buffer, mid.indexCount, 1, 0, 0, 0)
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

	g.TransitionImageLayout(&swapChain.Images[idxSF],
		gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit,
		gpu_types.AccessTransferWriteBit, cmd)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutTransferSrcOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessTransferReadBit, cmd)
	vk.CmdBlitImage(cmd.buffer, vk.Image(img.Image.Handle), img.Layout.ToVulkan(),
		vk.Image(swapChain.Images[idxSF].Image.Handle), vulkan_const.ImageLayoutTransferDstOptimal,
		1, &region, vulkan_const.FilterLinear)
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
	g.TransitionImageLayout(&targetTexture.TextureId,
		gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit,
		gpu_types.AccessTransferWriteBit, cmd)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutTransferSrcOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessTransferReadBit, cmd)
	vk.CmdBlitImage(cmd.buffer, vk.Image(img.Image.Handle), img.Layout.ToVulkan(),
		vk.Image(targetTexture.Image.Handle), vulkan_const.ImageLayoutTransferDstOptimal,
		1, &region, vulkan_const.FilterLinear)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutColorAttachmentOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)
	g.TransitionImageLayout(&targetTexture.TextureId, gpu_types.ImageLayoutShaderReadOnlyOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessShaderReadBit, cmd)
}

func (g *GPUDevice) writeDrawingDescriptors(material *Material, groups []DrawInstanceGroup, lights LightsForRender, shadows []TextureId, view RenderViewFrame, layerMask RenderLayerMask, p *runtime.Pinner) ([]vk.WriteDescriptorSet, bool) {
	defer tracing.NewRegion("Vulkan.writeDrawingDescriptors").End()
	allWrites := make([]vk.WriteDescriptorSet, 0, len(groups)*8)
	boundBufferInfos := make([]boundBufferInfo, 0)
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
		globalInfo := [1]vk.DescriptorBufferInfo{
			bufferInfo(vk.Buffer(globalBuffer.Handle),
				vk.DeviceSize(unsafe.Sizeof(*(*GlobalShaderData)(nil)))),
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
		var shadowImageInfos [MaxLocalLights]vk.DescriptorImageInfo
		var shadowCubeImageInfos [MaxLocalLights]vk.DescriptorImageInfo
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
					shadowImageInfos[j] = imageInfoVk(vk.ImageView(sm.View.Handle), vk.Sampler(sm.Sampler.Handle))
					shadowCubeImageInfos[j] = imageInfoVk(vk.ImageView(smCube.View.Handle), vk.Sampler(smCube.Sampler.Handle))
				}
			}
		}
		signature := descriptorSignatureForDrawGroup(material, group, state, g.Painter.currentFrame,
			g.descriptorGeneration, set, globalBuffer, boundBufferInfos, shadowMaps[:], shadowCubeMaps[:])
		shouldDraw = true
		if !state.descriptorCache.ShouldWrite(g.Painter.currentFrame, signature) {
			continue
		}
		addWrite(prepareSetWriteBuffer(vk.DescriptorSet(set.Handle), globalInfo[:],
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
				addWrite(prepareSetWriteImage(vk.DescriptorSet(set.Handle), shadowImageInfos[:], 2, false))
				addWrite(prepareSetWriteImage(vk.DescriptorSet(set.Handle), shadowCubeImageInfos[:], 3, false))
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
	dynOffsets := [...]uint32{0}
	vbOffsets := [...]vk.DeviceSize{0}
	ibOffsets := [...]vk.DeviceSize{0}
	var descriptorSets [1]vk.DescriptorSet
	var vb [1]vk.Buffer
	var instanceBuffers [1]vk.Buffer
	var namedBuffers [1]vk.Buffer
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
		descriptorSets[0] = vk.DescriptorSet(state.InstanceDriverData.descriptorSets[g.Painter.currentFrame].Handle)
		vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointGraphics,
			vk.PipelineLayout(groupLayout.Handle), 0, uint32(len(descriptorSets)), &descriptorSets[0], 0, &dynOffsets[0])
		instanceBuffers[0] = vk.Buffer(state.instanceBuffer.buffers[g.Painter.currentFrame].Handle)
		vk.CmdBindVertexBuffers(cmd, uint32(state.instanceBuffer.bindingId),
			uint32(len(instanceBuffers)), &instanceBuffers[0], &ibOffsets[0])
		for k := range state.boundBuffers {
			if state.boundBuffers[k].size > 0 {
				namedBuffers[0] = vk.Buffer(state.boundBuffers[k].buffers[g.Painter.currentFrame].Handle)
				vk.CmdBindVertexBuffers(cmd, uint32(state.boundBuffers[k].bindingId),
					uint32(len(namedBuffers)), &namedBuffers[0], &ibOffsets[0])
			}
		}
		if count > 0 || len(state.geometry.ranges) == 0 {
			meshId := group.Mesh.MeshId
			if state.geometry.original != nil {
				meshId = state.geometry.original.MeshId
			}
			vb[0] = vk.Buffer(meshId.vertexBuffer.Handle)
			vk.CmdBindVertexBuffers(cmd, 0, uint32(len(vb)), &vb[0], &vbOffsets[0])
			vk.CmdBindIndexBuffer(cmd, vk.Buffer(meshId.indexBuffer.Handle), 0, vulkan_const.IndexTypeUint32)
			n := count
			if n == 0 {
				n = uint32(state.visibleCount)
			}
			vk.CmdDrawIndexed(cmd, meshId.indexCount, n, 0, 0, first)
			continue
		}
		var bound *geometryPage
		bindPage := func(page *geometryPage) {
			if bound != page {
				bound = page
				vertex, index := group.Mesh.MeshId.vertexBuffer, group.Mesh.MeshId.indexBuffer
				if bound.block != nil {
					vertex = bound.block.buffer
					index = vertex
				}
				vb[0] = vk.Buffer(vertex.Handle)
				offset := [1]vk.DeviceSize{vk.DeviceSize(bound.offset)}
				vk.CmdBindVertexBuffers(cmd, 0, 1, &vb[0], &offset[0])
				vk.CmdBindIndexBuffer(cmd, vk.Buffer(index.Handle), vk.DeviceSize(bound.indexOffset), vulkan_const.IndexTypeUint32)
			}
		}
		if len(state.geometry.indirect) > 0 {
			buffer := g.geometry.compute.frames[g.Painter.currentFrame].block.buffer
			for _, r := range state.geometry.indirect {
				bindPage(r.page)
				vk.CmdDrawIndexedIndirect(cmd, vk.Buffer(buffer.Handle), vk.DeviceSize(r.offset)*4, r.runs, 20)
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
}

type combinedTargetSpec struct {
	premultiplied bool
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
	specs := make([]combinedTargetSpec, 0, len(passes))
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
	defer tracing.NewRegion("Vulkan.combinedTargetSignature").End()
	var builder strings.Builder
	for i := range specs {
		builder.WriteString(strconv.Itoa(specs[i].sort))
		builder.WriteByte(':')
		writeCombinedTextureSignature(&builder, specs[i].color)
		builder.WriteByte(',')
		writeCombinedTextureSignature(&builder, specs[i].position)
		builder.WriteByte(',')
		writeCombinedTextureSignature(&builder, specs[i].normal)
		builder.WriteByte(';')
	}
	return builder.String()
}

func writeCombinedTextureSignature(builder *strings.Builder, texture *Texture) {
	if texture == nil {
		return
	}
	builder.WriteString(texture.Key)
	builder.WriteByte('@')
	builder.WriteString(strconv.FormatUint(uint64(uintptr(unsafe.Pointer(texture))), 16))
	builder.WriteByte(':')
	builder.WriteString(strconv.FormatUint(uint64(uintptr(texture.TextureId.View.Handle)), 16))
}

func (g *GPUDevice) prepCombinedTargets(passes []*RenderPass) *combinedTargetDrawEntry {
	defer tracing.NewRegion("Vulkan.prepCombinedTargets").End()
	specs := g.combinedTargetSpecs(passes)
	signature := combinedTargetSignature(specs)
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

type uiDrawRange struct {
	draw, group int
	first       uint32
	placement   UIPaintPlacement
}

// Sort captured instances, then batch adjacent compatible ranges only. Reusing
// vertex buffers and descriptors must not change A/B/A painter order.
func (g *GPUDevice) renderOrderedUI(cmd vk.CommandBuffer, draws []ShaderDraw, materials []*Material, active []bool, view RenderViewFrame, mask RenderLayerMask, extent vk.Extent2D) {
	var entries []uiDrawRange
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
		axes := e.placement.Axes
		draw := func() {
			g.renderInstanceRange(cmd, shader.RenderId.graphicsPipeline, shader.RenderId.pipelineLayout, groups, shader, unsafe.Pointer(&axes), view, mask, e.first, uint32(end-i))
		}
		if len(e.placement.ExtraAxes) == 0 {
			draw()
		} else {
			for rect := range uiClipScissors(extent, e.placement.ExtraAxes) {
				vk.CmdSetScissor(cmd, 0, 1, &rect)
				draw()
			}
			full := vk.Rect2D{Extent: extent}
			vk.CmdSetScissor(cmd, 0, 1, &full)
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
