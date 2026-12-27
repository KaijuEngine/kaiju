// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"unsafe"

	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const shortSurfaceBytes = 16

// The dummy binding exposes four words. Let the mobile compiler discard
// unreachable receiver code without touching the material or its layout.
// Keep the full pipeline for views with live GI and as a creation fallback.
func (g *GPUDevice) createShortSurfacePipeline(s *Shader, info vk.GraphicsPipelineCreateInfo, stages []vk.PipelineShaderStageCreateInfo, fragment []byte) {
	if len(stages) != 2 || stages[0].Stage != vc.ShaderStageVertexBit ||
		stages[1].Stage != vc.ShaderStageFragmentBit || stages[1].PSpecializationInfo != nil {
		return
	}
	code := spirv.FixedFragmentLength(fragment, surfaceGIBinding, shortSurfaceBytes/4)
	if code == nil {
		return
	}
	module, ok := g.createSpvModule(code)
	if !ok {
		return
	}
	dev := vk.Device(g.LogicalDevice.Handle)
	defer func() {
		vk.DestroyShaderModule(dev, module, nil)
		g.LogicalDevice.dbg.remove(unsafe.Pointer(module))
	}()
	pair := [2]vk.PipelineShaderStageCreateInfo{stages[0], stages[1]}
	pair[1].Module = module
	info.PStages = &pair[0]
	var handle vk.Pipeline
	if vk.CreateGraphicsPipelines(dev, vk.PipelineCache(vk.NullHandle), 1, &info, nil, &handle) == vc.Success {
		s.RenderId.shortSurfacePipeline.Handle = unsafe.Pointer(handle)
		g.LogicalDevice.dbg.track(unsafe.Pointer(handle))
	}
}
