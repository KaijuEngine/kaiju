// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"math"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/terrainvt"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

type rvtRasterGPU struct {
	shader *Shader
	cmd    CommandRecorder
	sets   [maxFramesInFlight]gpu_types.DescriptorSet
	pool   gpu_types.DescriptorPool
	blocks [3]*geometryBlock
}

func (g *GPUDevice) SupportsRVTWriter() bool {
	if g == nil || g.LogicalDevice.backend != nil || !g.LogicalDevice.IsValid() || g.Painter.caches == nil || !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute {
		return false
	}
	l := &g.PhysicalDevice.Properties.Limits
	return l.MaxPerStageDescriptorStorageBuffers >= 3 && l.MaxDescriptorSetStorageBuffers >= 3 &&
		l.MaxComputeWorkGroupSize[0] >= 8 && l.MaxComputeWorkGroupSize[1] >= 8 && l.MaxComputeWorkGroupInvocations >= 64 &&
		l.MaxStorageBufferRange > 0
}

// RenderRVTPages runs on the device thread. The page cache needs coverage
// and the packed image for its CPU mirror, low-mip bakes and fallback. Read
// the entire batch once after one fence, never one page or texel at a time.
func (g *GPUDevice) RenderRVTPages(pages []terrainvt.RenderPage) error {
	if len(pages) == 0 {
		return nil
	}
	if !g.SupportsRVTWriter() {
		return errors.New("RVT compute writer unavailable")
	}
	l := &g.PhysicalDevice.Properties.Limits
	b, err := packRVTPages(pages, l.MaxStorageBufferRange)
	// A dense batch can exceed a dispatch budget while its individual
	// pages fit. Split only at page boundaries to preserve depth and ties.
	if errors.Is(err, errRVTBatchSize) && len(pages) > 1 {
		mid := len(pages) / 2
		if err := g.RenderRVTPages(pages[:mid]); err != nil {
			return err
		}
		return g.RenderRVTPages(pages[mid:])
	}
	if err != nil {
		return err
	}
	for i, n := range b.groups {
		if n > l.MaxComputeWorkGroupCount[i] {
			return errRVTBatchSize
		}
	}
	k := &g.rvtRaster
	if k.shader == nil {
		if err := k.init(g); err != nil {
			k.destroy(g)
			return err
		}
	}
	var descriptors descriptorBatch
	set := vk.DescriptorSet(k.sets[0].Handle)
	for i, n := range [3]int{len(b.input), b.outputWords, len(b.writers)} {
		size := n * 4
		if block := k.blocks[i]; block == nil || block.capacity < size {
			if block != nil {
				block.destroy(g)
			}
			k.blocks[i] = newGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit)
			if k.blocks[i] == nil {
				return errors.New("RVT compute storage allocation failed")
			}
		}
		descriptors.addBuffer(set, uint32(i), vc.DescriptorTypeStorageBuffer, bufferInfo(vk.Buffer(k.blocks[i].buffer.Handle), vk.DeviceSize(size)))
	}
	for _, i := range []int{0, 2} {
		src := b.input
		if i == 2 {
			src = b.writers
		}
		copy(k.blocks[i].mapped, unsafe.Slice((*byte)(unsafe.Pointer(&src[0])), len(src)*4))
	}
	descriptors.submit(vk.Device(g.LogicalDevice.Handle))
	if err := k.dispatch(g, set, b.groups); err != nil {
		g.LogicalDevice.WaitIdle()
		k.destroy(g)
		return err
	}
	unpackRVTPages(pages, k.blocks[1].mapped[:b.outputWords*4])
	return nil
}

func (k *rvtRasterGPU) init(g *GPUDevice) error {
	k.shader = newBuiltinComputeShader(rvtRasterShader)
	if err := g.CreateShader(k.shader, g.Painter.caches.AssetDatabase()); err != nil {
		return err
	}
	var err error
	k.sets, k.pool, err = g.createDescriptorSet(k.shader.RenderId.descriptorSetLayout, 0)
	if err != nil {
		return err
	}
	k.cmd, err = NewCommandRecorder(g)
	if err == nil && k.cmd.fence == vk.NullFence {
		return errors.New("RVT compute fence allocation failed")
	}
	return err
}

func (k *rvtRasterGPU) dispatch(g *GPUDevice, set vk.DescriptorSet, groups [3]uint32) error {
	cmd := k.cmd.buffer
	id := &k.shader.RenderId
	if code := vk.ResetCommandBuffer(cmd, 0); code != vc.Success {
		return vk.Error(code)
	}
	if code := vk.BeginCommandBuffer(cmd, &primaryBeginInfo); code != vc.Success {
		return vk.Error(code)
	}
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, vk.PipelineLayout(id.pipelineLayout.Handle), 0, 1, &set, 0, nil)
	vk.CmdDispatch(cmd, groups[0], groups[1], groups[2])
	barrier := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessHostReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), vk.PipelineStageFlags(vc.PipelineStageHostBit), 0, 1, &barrier, 0, nil, 0, nil)
	if code := vk.EndCommandBuffer(cmd); code != vc.Success {
		return vk.Error(code)
	}
	info := vk.SubmitInfo{SType: vc.StructureTypeSubmitInfo, CommandBufferCount: 1, PCommandBuffers: &cmd}
	if code := vk.QueueSubmit(vk.Queue(g.LogicalDevice.graphicsQueue), 1, &info, k.cmd.fence); code != vc.Success {
		return vk.Error(code)
	}
	device := vk.Device(g.LogicalDevice.Handle)
	if code := vk.WaitForFences(device, 1, &k.cmd.fence, vc.True, math.MaxUint64); code != vc.Success {
		return vk.Error(code)
	}
	if code := vk.ResetFences(device, 1, &k.cmd.fence); code != vc.Success {
		return vk.Error(code)
	}
	return nil
}

func (k *rvtRasterGPU) destroy(g *GPUDevice) {
	if k.cmd.buffer != vk.NullCommandBuffer {
		k.cmd.Destroy(g)
	}
	if k.pool.IsValid() {
		gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(k.pool, validDescriptorSets(k.sets))
	}
	for _, b := range k.blocks {
		if b != nil {
			b.destroy(g)
		}
	}
	if k.shader != nil && k.shader.RenderId.compModule.IsValid() {
		g.releaseShaderHandle(k.shader.RenderId)
	}
	*k = rvtRasterGPU{}
}
