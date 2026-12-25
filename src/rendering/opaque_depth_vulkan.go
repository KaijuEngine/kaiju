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

// The intermediate pass and the material pass independently consume the
// first matching fragment. When the intermediate draw is skipped, the
// unused second bit is ignored by shade and cleared at the next pass.
func opaqueRelayStates(write, shade vk.PipelineDepthStencilStateCreateInfo) (vk.PipelineDepthStencilStateCreateInfo, vk.PipelineDepthStencilStateCreateInfo) {
	write.Front.CompareMask, write.Front.WriteMask, write.Front.Reference = 3, 3, 3
	write.Back = write.Front
	incident := shade
	incident.Front.CompareMask, incident.Front.WriteMask, incident.Front.Reference = 2, 2, 2
	incident.Back = incident.Front
	return write, incident
}

// The writer has a fixed input layout. Material Studio can assign different
// locations to the same varyings, so a matching directory tag alone is unsafe.
func opaqueRelayVaryings(vars []spirv.Variable) bool {
	var found uint32
	for _, v := range vars {
		if v.Location == nil {
			continue
		}
		loc := *v.Location
		kind, n := spirv.Float, uint32(4)
		switch loc {
		case 3:
			n = 3
		case 5:
			kind, n = spirv.Uint, 2
		case 6, 7:
		default:
			continue
		}
		t := v.Type
		if found&(1<<loc) != 0 || v.Flat != (loc != 3) || v.NoPerspective || v.Centroid || v.Sample || v.Patch ||
			v.MemberIndex != nil || v.BuiltIn != nil || v.Component != 0 || v.Index != 0 ||
			t == nil || t.Kind != spirv.Vector || t.Length.Value != n || t.Element == nil || t.Element.Kind != kind || t.Element.Width != 32 {
			return false
		}
		found |= 1 << loc
	}
	return found == 1<<3|1<<5|1<<6|1<<7
}

func opaqueRelayVertex(vertex []byte) bool {
	m, err := spirv.Parse(vertex)
	if err != nil {
		return false
	}
	v, err := m.Reflect("main", spirv.Vertex)
	return err == nil && opaqueRelayVaryings(v.Outputs)
}

func opaqueRelayBindings(layout DescriptorSetLayoutStructure) bool {
	var field, atlas bool
	for _, d := range layout.Types {
		if d.Set != 0 {
			continue
		}
		switch d.Binding {
		case surfaceGIBinding:
			const both = vc.ShaderStageVertexBit | vc.ShaderStageFragmentBit
			if field || d.Count != 1 || d.Type != vc.DescriptorTypeStorageBuffer || d.Flags&both != both {
				return false
			}
			field = true
		case surfaceGIAtlasBinding:
			if atlas || d.Count != 1 || d.Type != vc.DescriptorTypeCombinedImageSampler || d.Flags&vc.ShaderStageFragmentBit == 0 {
				return false
			}
			atlas = true
		}
	}
	return field && atlas
}

func (g *GPUDevice) createOpaqueIncident(s *Shader, info vk.GraphicsPipelineCreateInfo, stages []vk.PipelineShaderStageCreateInfo, vertex, fragment []byte) vk.Pipeline {
	if (!s.RenderId.tileReader && (!surfaceRequestStores || !g.PhysicalDevice.Features.FragmentStoresAndAtomics || !spirv.RelayReader(vertex, fragment))) ||
		!s.data.surfaceGI || !s.data.surfaceGIVertex || !s.data.surfaceGIAtlas ||
		!opaqueRelayBindings(s.DriverData.DescriptorSetLayoutStructure) ||
		!opaqueRelayVertex(vertex) {
		return nil
	}
	code := opaqueRelayCode()
	if s.RenderId.tileReader {
		code = opaqueTileCode()
	}
	if len(code) == 0 {
		return nil
	}
	module, ok := g.createSpvModule(code)
	if !ok {
		return nil
	}
	device := vk.Device(g.LogicalDevice.Handle)
	defer func() {
		vk.DestroyShaderModule(device, module, nil)
		g.LogicalDevice.dbg.remove(unsafe.Pointer(module))
	}()
	// Copy the stages. The original array is also used for the shade pass.
	pair := [2]vk.PipelineShaderStageCreateInfo{stages[0], stages[1]}
	pair[1].Module = module
	info.PStages, info.StageCount = &pair[0], 2
	var pipeline vk.Pipeline
	if vk.CreateGraphicsPipelines(device, nil, 1, &info, nil, &pipeline) != vc.Success {
		return nil
	}
	return pipeline
}

func (g *GPUDevice) createOpaqueDepth(s *Shader, p *RenderPass, info vk.GraphicsPipelineCreateInfo, stages []vk.PipelineShaderStageCreateInfo, attachments []vk.PipelineColorBlendAttachmentState, vertex, fragment []byte) {
	if !opaqueDepthRequested || g.opaqueReplacement || len(stages) != 2 ||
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
	// The vertex stage executes repeatedly. Reject clocks, writes, aliases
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
	relayWrite, relayRead := opaqueRelayStates(write, shade)
	separate := separateIncidentPass(s.RenderId.tileReader, opaqueTileWinner)
	info.PDepthStencilState = &relayRead
	info.PColorBlendState = &disabled
	if s.RenderId.tileReader {
		if !opaqueTilePass(p) {
			return
		}
		if !separate {
			info.PDepthStencilState = &write
		}
		masks[0].ColorWriteMask = 15
	}
	incident := g.createOpaqueIncident(s, info, stages, vertex, fragment)
	masks[0].ColorWriteMask = 0
	if incident != nil && separate {
		write = relayWrite
	}
	info.StageCount = 1
	info.PDepthStencilState = &write
	if vk.CreateGraphicsPipelines(device, nil, 1, &info, nil, &first) != vc.Success {
		if incident != nil {
			vk.DestroyPipeline(device, incident, nil)
		}
		return
	}
	info.StageCount = 2
	info.PDepthStencilState = &shade
	info.PColorBlendState = baseColors
	if vk.CreateGraphicsPipelines(device, nil, 1, &info, nil, &second) != vc.Success {
		vk.DestroyPipeline(device, first, nil)
		if incident != nil {
			vk.DestroyPipeline(device, incident, nil)
		}
		return
	}
	if incident != nil {
		g.LogicalDevice.dbg.track(unsafe.Pointer(incident))
		s.RenderId.depthIncident.Handle = unsafe.Pointer(incident)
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

// OpaqueDepthFrames counts recorded depth-first passes. Stationary reuse
// can omit the complete opaque command from the final queue submission.
func (g *GPUDevice) OpaqueDepthFrames() uint64 { return g.opaqueDepthFrames.Load() }
