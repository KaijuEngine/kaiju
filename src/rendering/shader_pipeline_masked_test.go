package rendering

import (
	"testing"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestMaskedDepthPipeline(t *testing.T) {
	vertex := vk.ShaderModule(unsafe.Pointer(new(uint32)))
	color := vk.ShaderModule(unsafe.Pointer(new(uint32)))
	cutout := vk.ShaderModule(unsafe.Pointer(new(uint32)))
	stages := []vk.PipelineShaderStageCreateInfo{{Module: vertex}, {Module: color}}
	attachments := [3]vk.PipelineColorBlendAttachmentState{}
	for i := range attachments {
		attachments[i].ColorWriteMask = 15
	}
	base := vk.GraphicsPipelineCreateInfo{
		StageCount: 2, PStages: &stages[0],
		PRasterizationState: &vk.PipelineRasterizationStateCreateInfo{},
		PColorBlendState: &vk.PipelineColorBlendStateCreateInfo{
			AttachmentCount: 3, PAttachments: &attachments[0],
		},
		PDepthStencilState: &vk.PipelineDepthStencilStateCreateInfo{
			DepthCompareOp: vulkan_const.CompareOpLess, DepthWriteEnable: 1, DepthTestEnable: 1,
		},
	}
	shading := maskedPipelineInfo(base, stages, cutout, false)
	ss := unsafe.Slice(shading.PStages, shading.StageCount)
	if ss[0].Module != vertex || ss[1].Module != cutout || stages[1].Module != color ||
		shading.PRasterizationState != base.PRasterizationState || shading.PColorBlendState != base.PColorBlendState ||
		shading.PDepthStencilState != base.PDepthStencilState {
		t.Fatal("shading specialization must change only the fragment module")
	}
	depth := maskedPipelineInfo(base, stages, cutout, true)
	ds := unsafe.Slice(depth.PStages, depth.StageCount)
	if ds[0].Module != vertex || ds[1].Module != cutout || stages[1].Module != color {
		t.Fatal("depth replay must change only its own fragment module")
	}
	if depth.PDepthStencilState != base.PDepthStencilState || base.PDepthStencilState.DepthWriteEnable != 1 ||
		base.PDepthStencilState.DepthCompareOp != vulkan_const.CompareOpLess {
		t.Fatal("depth draw must keep the original strict depth write")
	}
	raster := depth.PRasterizationState
	if raster.DepthBiasEnable != 1 || raster.DepthBiasConstantFactor <= 0 ||
		raster.DepthBiasSlopeFactor != 0 || raster.DepthBiasClamp != 0 || base.PRasterizationState.DepthBiasEnable != 0 {
		t.Fatal("only the prepass may have a positive constant depth bias")
	}
	for i, a := range unsafe.Slice(depth.PColorBlendState.PAttachments, depth.PColorBlendState.AttachmentCount) {
		if a.ColorWriteMask != 0 || attachments[i].ColorWriteMask != 15 {
			t.Errorf("incorrect write masks for attachment %d", i)
		}
	}
}
