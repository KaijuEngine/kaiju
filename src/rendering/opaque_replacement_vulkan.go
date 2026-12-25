// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// EnableOpaqueReplacement opts into removing redundant HDR source-over
// blending. Configure before shader creation on the rendering thread.
func (g *GPUDevice) EnableOpaqueReplacement() { g.opaqueReplacement = true }

// OpaqueReplacementFrames counts recorded frames with at least one direct
// indexed draw on the replacement primary, excluding alternate draw paths.
func (g *GPUDevice) OpaqueReplacementFrames() uint64 { return g.opaqueReplacementFrames.Load() }

// OpaqueReplacementCount counts successfully created primary pipelines
// using replacement, including reloads. Derived vertex variants are excluded.
func (g *GPUDevice) OpaqueReplacementCount() uint64 { return g.opaqueReplacementCount.Load() }

func opaqueReplacementEligible(s *ShaderPipelineDataCompiled, p *RenderPass, stages []vk.PipelineShaderStageCreateInfo, fragment []byte) bool {
	if len(fragment) == 0 || len(stages) != 2 || stages[0].Stage != vc.ShaderStageVertexBit ||
		stages[1].Stage != vc.ShaderStageFragmentBit || stages[1].PSpecializationInfo != nil ||
		s == nil || s.GraphicsPipeline.Subpass != 0 || s.PushConstant.Size != 0 ||
		s.InputAssembly.Topology != gpu_enums.PrimitiveTopologyTriangleList || s.InputAssembly.PrimitiveRestart ||
		s.Rasterization.DiscardEnable || s.Rasterization.PolygonMode != gpu_enums.PolygonModeFill ||
		s.Multisample.RasterizationSamples != gpu_types.SampleCount1Bit ||
		s.Multisample.AlphaToCoverageEnable || s.Multisample.AlphaToOneEnable ||
		!s.DepthStencil.DepthTestEnable || !s.DepthStencil.DepthWriteEnable ||
		s.DepthStencil.DepthCompareOp != gpu_enums.CompareOpLess ||
		s.DepthStencil.DepthBoundsTestEnable || s.DepthStencil.StencilTestEnable ||
		s.ColorBlend.LogicOpEnable || len(s.ColorBlendAttachments) != 3 {
		return false
	}
	const rgba = gpu_enums.ColorComponentRBit | gpu_enums.ColorComponentGBit |
		gpu_enums.ColorComponentBBit | gpu_enums.ColorComponentABit
	for i, a := range s.ColorBlendAttachments {
		if a.ColorWriteMask != rgba || a.BlendEnable != (i == 0) {
			return false
		}
	}
	// With literal source alpha 1, RGB = src * 1 + dst * 0. The original
	// alpha equation must already store source alpha unchanged.
	a := s.ColorBlendAttachments[0]
	if a.SrcColorBlendFactor != gpu_enums.BlendFactorSrcAlpha || a.DstColorBlendFactor != gpu_enums.BlendFactorOneMinusSrcAlpha ||
		a.ColorBlendOp != gpu_enums.BlendOpAdd || a.SrcAlphaBlendFactor != gpu_enums.BlendFactorOne ||
		a.DstAlphaBlendFactor != gpu_enums.BlendFactorZero || a.AlphaBlendOp != gpu_enums.BlendOpAdd {
		return false
	}
	// Verify the ordinary pass layout, independent of the graph or shader name.
	if !selectionClearPass(p, []*RenderPass{p}) {
		return false
	}
	hdr, depth := &p.construction.AttachmentDescriptions[0], &p.construction.AttachmentDescriptions[3]
	const usage = gpu_types.ImageUsageColorAttachmentBit | gpu_types.ImageUsageSampledBit
	return hdr.Format == gpu_types.FormatR16g16b16a16Sfloat && hdr.Image.Aspect == gpu_types.ImageAspectColorBit &&
		hdr.InitialLayout == gpu_types.ImageLayoutColorAttachmentOptimal && hdr.FinalLayout == hdr.InitialLayout &&
		hdr.Image.Usage&usage == usage && depth.IsDepthFormat() && spirv.OpaqueAlphaOne(fragment)
}

// Edit only the local Vulkan attachment array. Static vertex variants inherit
// the state of the successful primary pipeline. A failed attempt must leave
// the original pipeline available using exactly the same module and layout.
func createOpaquePipeline(replace bool, colors []vk.PipelineColorBlendAttachmentState, create func() vc.Result) (vc.Result, bool) {
	if replace {
		colors[0].BlendEnable = vc.False
		result := create()
		if result == vc.Success {
			return result, true
		}
		colors[0].BlendEnable = vc.True
		if result == vc.ErrorDeviceLost {
			return result, false
		}
	}
	return create(), false
}
