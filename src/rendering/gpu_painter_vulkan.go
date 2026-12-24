/******************************************************************************/
/* gpu_painter_vulkan.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func (g *GPUPainter) executeCompute(device *GPUDevice) {
	if len(g.computeTasks) == 0 {
		return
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
	for _, pools := range [...][]gpu_types.DescriptorPool{g.descriptorPools, g.updateAfterBindDescriptorPools} {
		for i := range pools {
			vk.DestroyDescriptorPool(vk.Device(device.LogicalDevice.Handle),
				vk.DescriptorPool(pools[i].Handle), nil)
			device.LogicalDevice.dbg.remove(pools[i].Handle)
		}
	}
	clear(g.updateAfterBindLayouts)
}
