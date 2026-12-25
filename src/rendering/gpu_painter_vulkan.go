/******************************************************************************/
/* gpu_painter_vulkan.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"kaijuengine.com/platform/profiler/tracing"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func (g *GPUPainter) executeCompute(device *GPUDevice) {
	if len(g.computeTasks) == 0 {
		return
	}
	if device.stationary.enabled {
		device.stationary.reject("compute")
	}
	// TODO:  Cache this for reuse on subsequent calls
	ds := [1]vk.DescriptorSet{}
	computeCmd := device.beginSingleTimeCommands()
	for _, task := range g.computeTasks {
		vk.CmdBindPipeline(computeCmd.buffer, vulkan_const.PipelineBindPointCompute, vk.Pipeline(task.Shader.RenderId.computePipeline.Handle))
		ds[0] = vk.DescriptorSet(task.DescriptorSets[g.currentFrame].Handle)
		if len(ds) > 0 {
			vk.CmdBindDescriptorSets(computeCmd.buffer,
				vulkan_const.PipelineBindPointCompute,
				vk.PipelineLayout(task.Shader.RenderId.pipelineLayout.Handle), 0,
				uint32(len(ds)), &ds[0], 0, nil)
		}
		vk.CmdDispatch(computeCmd.buffer, task.WorkGroups[0], task.WorkGroups[1], task.WorkGroups[2])
	}
	barrier := vk.MemoryBarrier{
		SType:         vulkan_const.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vulkan_const.AccessShaderWriteBit),
		DstAccessMask: vk.AccessFlags(vulkan_const.AccessShaderReadBit | vulkan_const.AccessVertexAttributeReadBit),
	}
	vk.CmdPipelineBarrier(computeCmd.buffer,
		vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit),
		vk.PipelineStageFlags(vulkan_const.PipelineStageVertexInputBit|vulkan_const.PipelineStageVertexShaderBit|vulkan_const.PipelineStageFragmentShaderBit),
		0, 1, &barrier, 0, nil, 0, nil)
	device.endSingleTimeCommands(computeCmd)
	g.computeTasks = g.computeTasks[:0]
}

func (g *GPUPainter) destroyDescriptorPoolsImpl(device *GPUDevice) {
	defer tracing.NewRegion("GPUPainter.destroyDescriptorPoolsImpl").End()
	for i := range device.Painter.descriptorPools {
		vk.DestroyDescriptorPool(vk.Device(device.LogicalDevice.Handle),
			vk.DescriptorPool(g.descriptorPools[i].Handle), nil)
		device.LogicalDevice.dbg.remove(g.descriptorPools[i].Handle)
	}
}
