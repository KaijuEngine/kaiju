// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Opt in before loading render passes. The selected depth precision must
// remain identical in all consumers of the shared opaque depth attachment.
var opaqueDepthOption string
var opaqueDepthRequested = opaqueDepthOption == "1" || os.Getenv("KAIJU_OPAQUE_DEPTH") == "1"

func opaqueStencilFormat(f gpu_types.Format) gpu_types.Format {
	switch f {
	case gpu_types.FormatX8D24UnormPack32:
		return gpu_types.FormatD24UnormS8Uint
	case gpu_types.FormatD32Sfloat:
		return gpu_types.FormatD32SfloatS8Uint
	case gpu_types.FormatD16Unorm:
		return gpu_types.FormatD16UnormS8Uint
	}
	return f
}

func configureOpaqueStencil(g *GPUDevice, pass string, source *RenderPassAttachmentDescription, a *RenderPassAttachmentDescriptionCompiled) {
	if g == nil || g.LogicalDevice.backend != nil || !g.PhysicalDevice.IsValid() || currentDepthEnabled() ||
		(source.Format != detectDepthFormatKey && source.Image.ExistingImage != "opaque.depth") ||
		(source.Image.Name != "opaque.depth" && source.Image.ExistingImage != "opaque.depth") {
		return
	}
	if f := opaqueStencilFormat(a.Format); f != a.Format {
		bits := g.PhysicalDevice.FormatProperties(f).OptimalTilingFeatures
		const required = gpu_types.FormatFeatureDepthStencilAttachmentBit | gpu_types.FormatFeatureSampledImageBit
		if bits&required != required {
			return
		}
		a.Format = f
	}
	if pass == "opaque" && source.Image.Name == "opaque.depth" && source.Image.Clear.Stencil == 0 &&
		a.StencilStoreOp == gpu_types.AttachmentStoreOpDontCare && formatHasStencil(a.Format) && a.StencilLoadOp == gpu_types.AttachmentLoadOpDontCare {
		a.StencilLoadOp = gpu_types.AttachmentLoadOpClear
	}
}

// Strict LESS establishes the nearest depth. Mark only samples that
// passed it, excluding the clear plane. EQUAL then shades the first
// matching fragment in the original order and consumes its stencil bit.
func opaqueDepthStates(base vk.PipelineDepthStencilStateCreateInfo) (vk.PipelineDepthStencilStateCreateInfo, vk.PipelineDepthStencilStateCreateInfo) {
	write, shade := base, base
	write.StencilTestEnable = vc.True
	write.Front = vk.StencilOpState{PassOp: vc.StencilOpReplace, CompareOp: vc.CompareOpAlways, CompareMask: 1, WriteMask: 1, Reference: 1}
	write.Back = write.Front
	shade.DepthCompareOp = vc.CompareOpEqual
	shade.DepthWriteEnable = vc.False
	shade.StencilTestEnable = vc.True
	shade.Front = vk.StencilOpState{PassOp: vc.StencilOpZero, CompareOp: vc.CompareOpEqual, CompareMask: 1, WriteMask: 1, Reference: 1}
	shade.Back = shade.Front
	return write, shade
}

func (g *GPUDevice) createOpaqueDepth(s *Shader, p *RenderPass, info vk.GraphicsPipelineCreateInfo, stages []vk.PipelineShaderStageCreateInfo, attachments []vk.PipelineColorBlendAttachmentState, vertex, fragment []byte) {
	if !opaqueDepthRequested || g.opaqueReplacement || g.stationary.enabled || len(stages) != 2 ||
		stages[0].Stage != vc.ShaderStageVertexBit || stages[1].Stage != vc.ShaderStageFragmentBit ||
		stages[0].PSpecializationInfo != nil || stages[1].PSpecializationInfo != nil || info.Subpass != 0 ||
		!selectionClearPass(p, []*RenderPass{p}) || len(attachments) != 3 || info.PDepthStencilState == nil ||
		info.PColorBlendState == nil || info.PColorBlendState.LogicOpEnable != vc.False ||
		info.PMultisampleState == nil || info.PMultisampleState.RasterizationSamples != vc.SampleCount1Bit ||
		info.PMultisampleState.AlphaToCoverageEnable != vc.False || info.PMultisampleState.AlphaToOneEnable != vc.False ||
		info.PRasterizationState == nil || info.PRasterizationState.DepthBiasEnable != vc.False || info.PRasterizationState.RasterizerDiscardEnable != vc.False || info.PRasterizationState.PolygonMode != vc.PolygonModeFill || info.PInputAssemblyState == nil || info.PInputAssemblyState.Topology != vc.PrimitiveTopologyTriangleList ||
		s.data.uniformMaps || s.data.samplesScene || s.pipelineInfo.PushConstant.Size != 0 {
		return
	}
	// The vertex stage executes twice. Reject clocks, writes, aliases
	// outside the normal binding contract and nondeterministic operations.
	bindings, ok := spirv.ReuseBindings(vertex, spirv.Vertex)
	if !ok || !stationaryBindings(bindings, true, false) {
		return
	}
	a := p.construction.AttachmentDescriptions[3]
	d := *info.PDepthStencilState
	if !formatHasStencil(a.Format) || a.StencilLoadOp != gpu_types.AttachmentLoadOpClear ||
		a.StencilStoreOp != gpu_types.AttachmentStoreOpDontCare || p.construction.ImageClears[3].Stencil != 0 ||
		d.DepthTestEnable != vc.True || d.DepthWriteEnable != vc.True || d.DepthCompareOp != vc.CompareOpLess ||
		d.StencilTestEnable != vc.False || d.DepthBoundsTestEnable != vc.False {
		return
	}
	blend := false
	for _, b := range attachments {
		if uint32(b.ColorWriteMask) != 15 {
			return
		}
		blend = blend || b.BlendEnable != vc.False
	}
	if blend {
		if !opaqueReplacementEligible(s.pipelineInfo, p, stages, fragment) {
			return
		}
	} else if !spirv.OpaqueAlphaOne(fragment) {
		return
	}
	write, shade := opaqueDepthStates(d)
	baseColors := info.PColorBlendState
	disabled := *baseColors
	var masks [3]vk.PipelineColorBlendAttachmentState
	disabled.PAttachments = &masks[0]
	var first, second vk.Pipeline
	device := vk.Device(g.LogicalDevice.Handle)
	info.StageCount = 1
	info.PDepthStencilState = &write
	info.PColorBlendState = &disabled
	if vk.CreateGraphicsPipelines(device, nil, 1, &info, nil, &first) != vc.Success {
		return
	}
	info.StageCount = 2
	info.PDepthStencilState = &shade
	info.PColorBlendState = baseColors
	if vk.CreateGraphicsPipelines(device, nil, 1, &info, nil, &second) != vc.Success {
		vk.DestroyPipeline(device, first, nil)
		return
	}
	g.LogicalDevice.dbg.track(unsafe.Pointer(first))
	g.LogicalDevice.dbg.track(unsafe.Pointer(second))
	s.RenderId.depthWrite.Handle = unsafe.Pointer(first)
	s.RenderId.depthShade.Handle = unsafe.Pointer(second)
}

// Match the entire active stream. Never mix ordinary and pretested draws
// when a late writer, custom producer or unsupported geometry is present.
func (g *GPUDevice) opaqueDepthEligible(p *RenderPass, view RenderViewFrame, mask RenderLayerMask, draws []ShaderDraw, mats []*Material, active []bool) bool {
	if !opaqueDepthRequested || p == nil || p != g.LogicalDevice.renderPassCache["opaque"] ||
		g.Painter.drawScratch.selectionFreePass != p || view.Target() != nil || view.pointFace != 0 ||
		view.Options.TemporalAA || g.rays != nil || len(g.static.late) != 0 || len(g.static.jobs) != 0 ||
		len(g.geometry.compute.frames[g.Painter.currentFrame].jobs) != 0 || g.passes.shadowFailed {
		return false
	}
	anyDraw := false
	for i := range draws {
		if !active[i] {
			continue
		}
		m := mats[i]
		if m == nil || m.renderPass != p || m.Shader == nil || draws[i].pushConstantData != nil {
			return false
		}
		id := &m.Shader.RenderId
		if !id.depthWrite.IsValid() || !id.depthShade.IsValid() {
			return false
		}
		for j := range draws[i].instanceGroups {
			group := &draws[i].instanceGroups[j]
			if !group.MatchesLayer(mask) {
				continue
			}
			state := group.viewStates[view.Key()]
			if state == nil || group.Mesh == nil || group.destroyed || !group.IsReady() || group.static != nil || state.static != nil || group.spriteBatch || group.spriteSurface != nil ||
				group.gpuSprites || state.litSurface != nil || state.geometry.culled || state.geometry.debug ||
				len(state.geometry.ranges) != 0 || len(state.geometry.indirect) != 0 || state.lattice != nil {
				return false
			}
			anyDraw = anyDraw || state.visibleCount > 0
		}
	}
	return anyDraw
}

func (g *GPUDevice) OpaqueDepthFrames() uint64 { return g.opaqueDepthFrames.Load() }
