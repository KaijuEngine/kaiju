/******************************************************************************/
/* gpu_device_vulkan.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func (g *GPUDevice) mapMemoryImpl(memory gpu_types.DeviceMemory, offset uintptr, size uintptr, flags gpu_types.MemoryFlags, out *unsafe.Pointer) error {
	defer tracing.NewRegion("GPUDevice.mapMemoryImpl").End()
	res := vk.MapMemory(vk.Device(g.LogicalDevice.Handle), vk.DeviceMemory(memory.Handle),
		vk.DeviceSize(offset), vk.DeviceSize(size), vk.MemoryMapFlags(flags.ToVulkan()), out)
	if res != vulkan_const.Success {
		g.recordDeviceLoss("mapping memory", res)
		slog.Error("Failed to map memory", "code", res)
		return fmt.Errorf("failed to map memory: %d", res)
	}
	return nil
}

func (g *GPUDevice) memcopyImpl(dst unsafe.Pointer, src []byte) int {
	const m = 0x7fffffff
	dstView := (*[m]byte)(dst)
	return copy(dstView[:len(src)], src)
}

func (g *GPUDevice) unmapMemoryImpl(memory gpu_types.DeviceMemory) {
	defer tracing.NewRegion("GPUDevice.unmapMemoryImpl").End()
	vk.UnmapMemory(vk.Device(g.LogicalDevice.Handle), vk.DeviceMemory(memory.Handle))
}

func (g *GPUDevice) createBufferImpl(size uintptr, usage gpu_types.BufferUsageFlags, properties gpu_types.MemoryPropertyFlags) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	defer tracing.NewRegion("GPUDevice.createBufferImpl").End()
	var buffer gpu_types.Buffer
	var bufferMemory gpu_types.DeviceMemory
	if size == 0 {
		// Soft-fail: a zero-length upload (empty texture/mesh staging) must not
		// take down the process. Callers get an error and skip the resource.
		return buffer, bufferMemory, fmt.Errorf("createBuffer: size is 0")
	}
	bufferInfo := vk.BufferCreateInfo{
		SType:       vulkan_const.StructureTypeBufferCreateInfo,
		Size:        vk.DeviceSize(g.PhysicalDevice.PadBufferSize(size)),
		Usage:       usage.ToVulkan(),
		SharingMode: vulkan_const.SharingModeExclusive,
	}
	// Secondary hits fetch the original indexed mesh through device addresses.
	// Keep the ordinary raster and shadow-only upload flags untouched.
	if g.rays != nil && g.rays.advanced && g.rays.software == nil && rayMeshBuffer(usage) {
		bufferInfo.Usage |= vulkan_const.BufferUsageShaderDeviceAddressBit
	}
	var localBuffer vk.Buffer
	res := vk.CreateBuffer(vk.Device(g.LogicalDevice.Handle), &bufferInfo, nil, &localBuffer)
	if res != vulkan_const.Success {
		slog.Error("Failed to create vertex buffer")
		return buffer, bufferMemory, fmt.Errorf("failed to create vertex buffer: %d", res)
	}
	buffer.Handle = uint64(localBuffer)
	g.LogicalDevice.dbg.track(buffer.Handle)
	var memRequirements vk.MemoryRequirements
	vk.GetBufferMemoryRequirements(vk.Device(g.LogicalDevice.Handle), vk.Buffer(buffer.Handle), &memRequirements)
	aInfo := vk.MemoryAllocateInfo{
		SType:          vulkan_const.StructureTypeMemoryAllocateInfo,
		AllocationSize: memRequirements.Size,
	}
	if bufferInfo.Usage&vulkan_const.BufferUsageShaderDeviceAddressBit != 0 {
		flags := vk.MemoryAllocateFlagsInfo{SType: vulkan_const.StructureTypeMemoryAllocateFlagsInfo, Flags: vulkan_const.MemoryAllocateDeviceAddressBit}
		aInfo.PNext = unsafe.Pointer(&flags)
	}
	// Indirect streams are bidirectional. The CPU reads completed counters,
	// page feedback and slot keys after the frame fence. Avoid uncached PCIe
	// or write-combined reads where coherent cached memory is available.
	memType := -1
	if usage&gpu_types.BufferUsageIndirectBufferBit != 0 && properties&gpu_types.MemoryPropertyHostVisibleBit != 0 {
		memType = g.PhysicalDevice.FindMemoryType(memRequirements.MemoryTypeBits, properties|gpu_types.MemoryPropertyHostCachedBit)
	}
	if memType < 0 {
		memType = g.PhysicalDevice.FindMemoryType(memRequirements.MemoryTypeBits, properties)
	}
	if memType == -1 {
		slog.Error("Failed to find suitable memory type")
		g.DestroyBuffer(buffer)
		return gpu_types.Buffer{}, bufferMemory, fmt.Errorf("failed to find suitable memory type")
	}
	aInfo.MemoryTypeIndex = uint32(memType)
	var localBufferMemory vk.DeviceMemory
	res = vk.AllocateMemory(vk.Device(g.LogicalDevice.Handle), &aInfo, nil, &localBufferMemory)
	if res != vulkan_const.Success {
		slog.Error("Failed to allocate vertex buffer memory")
		g.DestroyBuffer(buffer)
		return gpu_types.Buffer{}, bufferMemory, fmt.Errorf("failed to allocate vertex buffer memory: %d", res)
	}
	bufferMemory.Handle = uint64(localBufferMemory)
	g.LogicalDevice.dbg.track(bufferMemory.Handle)
	res = vk.BindBufferMemory(vk.Device(g.LogicalDevice.Handle),
		vk.Buffer(buffer.Handle), vk.DeviceMemory(bufferMemory.Handle), 0)
	if res != vulkan_const.Success {
		g.DestroyBuffer(buffer)
		g.FreeMemory(bufferMemory)
		return gpu_types.Buffer{}, gpu_types.DeviceMemory{}, fmt.Errorf("failed to bind buffer memory: %d", res)
	}
	return buffer, bufferMemory, nil
}

func (g *GPUDevice) destroyBufferImpl(buffer gpu_types.Buffer) {
	defer tracing.NewRegion("GPUDevice.destroyBufferImpl").End()
	vk.DestroyBuffer(vk.Device(g.LogicalDevice.Handle), vk.Buffer(buffer.Handle), nil)
	g.LogicalDevice.dbg.remove(buffer.Handle)
}

func (g *GPUDevice) freeMemoryImpl(memory gpu_types.DeviceMemory) {
	defer tracing.NewRegion("GPUDevice.freeMemoryImpl").End()
	vk.FreeMemory(vk.Device(g.LogicalDevice.Handle), vk.DeviceMemory(memory.Handle), nil)
	g.LogicalDevice.dbg.remove(memory.Handle)
}

func (g *GPUDevice) createFrameBufferImpl(renderPass *RenderPass, attachments []gpu_types.ImageView, width, height int32) (gpu_types.FrameBuffer, error) {
	defer tracing.NewRegion("GPULogicalDevice.createFrameBufferImpl").End()
	var frameBuffer gpu_types.FrameBuffer
	vkAttachments := make([]vk.ImageView, len(attachments))
	for i := range vkAttachments {
		vkAttachments[i] = vk.ImageView(attachments[i].Handle)
	}
	framebufferInfo := vk.FramebufferCreateInfo{
		SType:           vulkan_const.StructureTypeFramebufferCreateInfo,
		RenderPass:      renderPass.Handle,
		AttachmentCount: uint32(len(attachments)),
		PAttachments:    &vkAttachments[0],
		Width:           uint32(width),
		Height:          uint32(height),
		Layers:          1,
	}
	var fb vk.Framebuffer
	res := vk.CreateFramebuffer(vk.Device(g.LogicalDevice.Handle), &framebufferInfo, nil, &fb)
	if res != vulkan_const.Success {
		slog.Error("Failed to create framebuffer")
		return frameBuffer, fmt.Errorf("failed to create framebuffer: %d", res)
	}
	frameBuffer.Handle = uint64(fb)
	g.LogicalDevice.dbg.track(frameBuffer.Handle)
	return frameBuffer, nil
}

func (g *GPUDevice) destroyFrameBufferImpl(frameBuffer gpu_types.FrameBuffer) {
	defer tracing.NewRegion("GPULogicalDevice.destroyFrameBufferImpl").End()
	vk.DestroyFramebuffer(vk.Device(g.LogicalDevice.Handle), vk.Framebuffer(frameBuffer.Handle), nil)
}

func imageTypeFromDimensions(data *textures.TextureData) gpu_types.ImageType {
	switch data.Dimensions {
	case textures.TextureDimensions1:
		return gpu_types.ImageType1d
	case textures.TextureDimensions3:
		return gpu_types.ImageType3d
	case textures.TextureDimensions2:
		fallthrough
	default:
		return gpu_types.ImageType2d
	}
}

func viewTypeFromDimensions(data *textures.TextureData) gpu_types.ImageViewType {
	switch data.Dimensions {
	case textures.TextureDimensions1:
		return gpu_types.ImageViewType1d
	case textures.TextureDimensions3:
		return gpu_types.ImageViewType3d
	case textures.TextureDimensionsCube:
		return gpu_types.ImageViewTypeCube
	case textures.TextureDimensions2:
		fallthrough
	default:
		return gpu_types.ImageViewType2d
	}
}

func (g *GPUDevice) copyBufferImpl(srcBuffer gpu_types.Buffer, dstBuffer gpu_types.Buffer, size uintptr) {
	defer tracing.NewRegion("GPULogicalDevice.copyBufferImpl").End()
	cmd := g.beginSingleTimeCommands()
	defer g.endSingleTimeCommands(cmd)
	copyRegion := vk.BufferCopy{
		Size: vk.DeviceSize(size),
	}
	vk.CmdCopyBuffer(cmd.buffer, vk.Buffer(srcBuffer.Handle),
		vk.Buffer(dstBuffer.Handle), 1, &copyRegion)
}

func (g *GPUDevice) beginSingleTimeCommandsImpl() *CommandRecorder {
	defer tracing.NewRegion("GPUDevice.beginSingleTimeCommandsImpl").End()
	cmd, pool, elm := g.singleTimeCommandPool.Add()
	if cmd.buffer == vk.NullCommandBuffer {
		*cmd, _ = createCommandPoolBufferPair(g, vulkan_const.CommandBufferLevelPrimary)
		cmd.poolingId = pool
		cmd.elmId = elm
		cmd.pooled = true
	} else {
		cmd.Reset()
	}
	cmd.Begin()
	return cmd
}

func (g *GPUDevice) endSingleTimeCommandsImpl(cmd *CommandRecorder) {
	defer tracing.NewRegion("GPUDevice.endSingleTimeCommandsImpl").End()
	cmd.End()
	if g.FrameError() != nil {
		return
	}
	buff := cmd.buffer
	submitInfo := vk.SubmitInfo{
		SType:              vulkan_const.StructureTypeSubmitInfo,
		CommandBufferCount: 1,
		PCommandBuffers:    &buff,
	}
	if res := vk.QueueSubmit(vk.Queue(g.LogicalDevice.graphicsQueue), 1, &submitInfo, cmd.fence); res != vulkan_const.Success {
		g.recordDeviceLoss("submitting single-use commands", res)
		slog.Error("failed to submit single-use command buffer", "result", res)
		return
	}
	vkDevice := vk.Device(g.LogicalDevice.Handle)
	// A busy queue can exceed a second during scene setup. The caller
	// reclaims staging memory on return, and the next pool user resets
	// this command buffer. Both require a completed submission.
	if res := vk.WaitForFences(vkDevice, 1, &cmd.fence, vulkan_const.True, math.MaxUint64); res != vulkan_const.Success {
		g.recordDeviceLoss("waiting for single-use commands", res)
		slog.Error("failed to wait for single-use command buffer", "result", res)
		return
	}
	if res := vk.ResetFences(vkDevice, 1, &cmd.fence); res != vulkan_const.Success {
		g.recordDeviceLoss("resetting single-use fence", res)
		slog.Error("failed to reset single-use command fence", "result", res)
		return
	}
	g.singleTimeCommandPool.Remove(cmd.poolingId, cmd.elmId)
}

const descriptorPoolSetsPerImage = 1000

// MaxMaterialTextures is the pool ceiling before reserving shadow samplers.
// Device-specific limits can be lower.
const MaxMaterialTextures = 2 * descriptorPoolSetsPerImage

// A draw allocates every swapchain image's sets together. Compare the
// merged bindings against one image's share before growing any pools.
func descriptorPoolSizes() [4]vk.DescriptorPoolSize {
	return [4]vk.DescriptorPoolSize{
		{Type: vulkan_const.DescriptorTypeUniformBuffer, DescriptorCount: descriptorPoolSetsPerImage},
		{Type: vulkan_const.DescriptorTypeStorageBuffer, DescriptorCount: descriptorPoolSetsPerImage},
		{Type: vulkan_const.DescriptorTypeCombinedImageSampler, DescriptorCount: MaxMaterialTextures},
		{Type: vulkan_const.DescriptorTypeInputAttachment, DescriptorCount: descriptorPoolSetsPerImage},
	}
}

func (s DescriptorSetLayoutStructure) validatePoolCapacity() error {
	remaining := descriptorPoolSizes()
bindings:
	for _, b := range s.Types {
		for i := range remaining {
			if remaining[i].Type != b.Type {
				continue
			}
			if b.Count == 0 || b.Count > remaining[i].DescriptorCount {
				return fmt.Errorf("set %d binding %d requests %d descriptors, pool has %d remaining for type %d", b.Set, b.Binding, b.Count, remaining[i].DescriptorCount, b.Type)
			}
			remaining[i].DescriptorCount -= b.Count
			continue bindings
		}
		return fmt.Errorf("set %d binding %d uses unsupported descriptor pool type %d", b.Set, b.Binding, b.Type)
	}
	return nil
}

func (g *GPUDevice) createDescriptorPool(updateAfterBind bool) error {
	slog.Info("creating vulkan descriptor pool", "updateAfterBind", updateAfterBind)
	swapImageCount := uint32(len(g.LogicalDevice.SwapChain.Images))
	poolSizes := descriptorPoolSizes()
	for i := range poolSizes {
		poolSizes[i].DescriptorCount *= swapImageCount
	}
	poolInfo := vk.DescriptorPoolCreateInfo{}
	poolInfo.SType = vulkan_const.StructureTypeDescriptorPoolCreateInfo
	poolInfo.PoolSizeCount = uint32(len(poolSizes))
	poolInfo.PPoolSizes = &poolSizes[0]
	poolInfo.Flags = vk.DescriptorPoolCreateFlags(vulkan_const.DescriptorPoolCreateFreeDescriptorSetBit)
	pools := &g.Painter.descriptorPools
	if updateAfterBind {
		poolInfo.Flags |= vk.DescriptorPoolCreateFlags(vulkan_const.DescriptorPoolCreateUpdateAfterBindBit)
		pools = &g.Painter.updateAfterBindDescriptorPools
	}
	poolInfo.MaxSets = descriptorPoolSetsPerImage * swapImageCount
	var descriptorPool vk.DescriptorPool
	if vk.CreateDescriptorPool(vk.Device(g.LogicalDevice.Handle), &poolInfo, nil, &descriptorPool) != vulkan_const.Success {
		slog.Error("Failed to create descriptor pool")
		return errors.New("Failed to create descriptor pool")
	}
	pool := gpu_types.DescriptorPool{GpuHandle: gpu_types.GpuHandle{Handle: uint64(descriptorPool)}}
	g.LogicalDevice.dbg.track(pool.Handle)
	*pools = append(*pools, pool)
	return nil
}

func (g *GPUDevice) createDescriptorSet(layout gpu_types.DescriptorSetLayout, poolIdx int) ([maxFramesInFlight]gpu_types.DescriptorSet, gpu_types.DescriptorPool, error) {
	gpuSets := [maxFramesInFlight]gpu_types.DescriptorSet{}
	count := len(g.LogicalDevice.SwapChain.Images)
	if !layout.IsValid() || count == 0 || count > maxFramesInFlight {
		return gpuSets, gpu_types.DescriptorPool{}, fmt.Errorf("invalid descriptor layout or swapchain image count (%d)", count)
	}
	layouts := [maxFramesInFlight]vk.DescriptorSetLayout{}
	for i := range count {
		layouts[i] = vk.DescriptorSetLayout(layout.Handle)
	}
	aInfo := vk.DescriptorSetAllocateInfo{
		SType:              vulkan_const.StructureTypeDescriptorSetAllocateInfo,
		DescriptorSetCount: uint32(count),
		PSetLayouts:        &layouts[0],
	}
	// MoltenVK may report fragmentation instead of exhaustion. Try existing
	// pools and at most one new pool, even if the driver keeps rejecting it.
	_, updateAfterBind := g.Painter.updateAfterBindLayouts[layout.Handle]
	pools := &g.Painter.descriptorPools
	if updateAfterBind {
		pools = &g.Painter.updateAfterBindDescriptorPools
	}
	fresh := len(*pools)
	for ; ; poolIdx++ {
		if poolIdx == fresh {
			if err := g.createDescriptorPool(updateAfterBind); err != nil {
				return gpuSets, gpu_types.DescriptorPool{}, err
			}
		}
		pool := (*pools)[poolIdx]
		aInfo.DescriptorPool = vk.DescriptorPool(pool.Handle)
		var sets [maxFramesInFlight]vk.DescriptorSet
		res := vk.AllocateDescriptorSets(vk.Device(g.LogicalDevice.Handle), &aInfo, &sets[0])
		switch res {
		case vulkan_const.Success:
			for i := range count {
				gpuSets[i].Handle = uint64(sets[i])
			}
			return gpuSets, pool, nil
		case vulkan_const.ErrorOutOfPoolMemory, vulkan_const.ErrorFragmentedPool, vulkan_const.ErrorFragmentation:
			if poolIdx < fresh {
				continue
			}
		}
		return gpuSets, gpu_types.DescriptorPool{}, fmt.Errorf("failed to allocate descriptor sets: Vulkan result %d", res)
	}
}

func (g *GPUDevice) recordDeviceLoss(op string, res vulkan_const.Result) {
	if res == vulkan_const.ErrorDeviceLost {
		f := &frameFailure{fmt.Errorf("%s: %w", op, vk.Error(res))}
		g.frameFailure.CompareAndSwap(nil, f)
	}
}

func (g *GPUDevice) swapFrameImpl(window RenderingContainer, inst *GPUApplicationInstance, width, height int32) bool {
	defer tracing.NewRegion("Vulkan.SwapFrame").End()
	scratch := &g.submission
	scratch.wait[0] = vk.Semaphore(g.LogicalDevice.SwapChain.imageSemaphores[g.Painter.currentFrame].Handle)
	// The acquired image can first be used as a blit destination.
	scratch.stages[0] = vk.PipelineStageFlags(vulkan_const.PipelineStageColorAttachmentOutputBit | vulkan_const.PipelineStageTransferBit)
	scratch.signal[0] = vk.Semaphore(g.LogicalDevice.SwapChain.renderFinishedSemaphores[g.Painter.imageIndex[g.Painter.currentFrame]].Handle)
	fence := vk.Fence(g.LogicalDevice.SwapChain.renderFences[g.Painter.currentFrame].Handle)
	t := g.timing.Load()
	if t != nil && t.active != nil {
		t.active.cpu.Record = t.checkpoint()
	}
	g.queueVirtualFeedbackBarrier(g.Painter.currentFrame)
	if !g.queuedCommandSubmitter().SubmitForPresent(scratch.wait[:], scratch.stages[:], scratch.signal[:], fence) {
		return false
	}
	if t != nil && t.active != nil {
		t.active.cpu.Submit = t.checkpoint()
	}
	g.geometry.depthPyramid.submitted(g)
	for _, state := range g.globalUniforms {
		if t := state.temporal; t != nil {
			t.submitted()
		}
		if p := state.post; p != nil {
			p.ready = p.recorded
			if c := p.camera; c != nil {
				c.valid = p.recorded && c.recorded
			}
			if p.ready {
				p.dst ^= 1
			}
			p.recorded = false
		}
	}
	g.geometry.compute.frames[g.Painter.currentFrame].submitted = true
	qPresent := tracing.NewRegion("Vulkan.QueuePresent")
	//dependency := vk.SubpassDependency{
	//	SrcSubpass:    vulkan_const.SubpassExternal,
	//	DstSubpass:    0,
	//	SrcStageMask:  vk.PipelineStageFlags(vulkan_const.PipelineStageColorAttachmentOutputBit),
	//	SrcAccessMask: 0,
	//	DstStageMask:  vk.PipelineStageFlags(vulkan_const.PipelineStageColorAttachmentOutputBit),
	//	DstAccessMask: vk.AccessFlags(vulkan_const.AccessColorAttachmentWriteBit),
	//}
	scratch.chain = vk.Swapchain(g.LogicalDevice.SwapChain.Handle)
	scratch.present = vk.PresentInfo{
		SType:              vulkan_const.StructureTypePresentInfo,
		WaitSemaphoreCount: 1,
		PWaitSemaphores:    &scratch.signal[0],
		SwapchainCount:     1,
		PSwapchains:        &scratch.chain,
		PImageIndices:      &g.Painter.imageIndex[g.Painter.currentFrame],
		PResults:           nil, // Optional
	}
	if t != nil && t.active != nil {
		t.checkpoint()
	}
	res := vk.QueuePresent(vk.Queue(g.LogicalDevice.presentQueue), &scratch.present)
	g.recordDeviceLoss("presenting swapchain image", res)
	if t != nil && t.active != nil {
		t.active.cpu.Present = t.checkpoint()
	}
	qPresent.End()
	if res == vulkan_const.ErrorDeviceLost {
		slog.Error("Failed to present swap chain image", "result", res)
		return false
	}
	// Let presentation finish before ray resource destruction can contend
	// for the driver's device lock. Submission succeeded even on a resize.
	if g.rays != nil {
		g.rays.submitted(g)
	}
	if res == vulkan_const.Success && g.pacing.interval.Load() > 0 {
		g.paceAfterPresent()
		if t != nil && t.active != nil {
			t.active.cpu.Pacing = t.checkpoint()
		}
	} else {
		g.pacing.started = false
	}
	if t != nil && t.active != nil {
		t.submitted()
	}
	switch res {
	case vulkan_const.Success:
		// Do nothing
	case vulkan_const.Suboptimal:
		// VK_SUBOPTIMAL_KHR is a success code; the image was presented to the screen.
		// Only recreate the swapchain if the window's drawable dimensions have actually changed,
		// preventing an infinite rebuild loop on compositors where presentation is permanently suboptimal.
		w, h := window.GetDrawableSize()
		if int32(w) != g.LogicalDevice.SwapChain.Extent.Width() || int32(h) != g.LogicalDevice.SwapChain.Extent.Height() {
			return false
		}
	case vulkan_const.ErrorOutOfDate:
		return false
	default:
		slog.Error("Failed to present swap chain image", "result", res)
		return false
	}
	g.Painter.currentFrame = (g.Painter.currentFrame + 1) % int(len(g.LogicalDevice.SwapChain.Images))
	return true
}

// Rebuild on the next acquire, with the next frame's drawable size and
// preference. A resize can invalidate an older frame during presentation.
func (g *GPUDevice) invalidateSwapChain() {
	g.LogicalDevice.SwapChain.outOfDate = true
	g.presentation.invalidate()
}

func (g *GPUDevice) flushQueuedCommandsImpl() bool {
	defer tracing.NewRegion("Vulkan.flushQueuedCommandsImpl").End()
	g.flushPendingImageWritesSync()
	g.rvtRaster.enqueue(g, g.Painter.currentFrame)
	g.queueVirtualFeedbackBarrier(g.Painter.currentFrame)
	// A superseded RVT upload can leave this flush with nothing to submit.
	// In that case no fence has retired the previous use of this frame slot.
	if len(g.Painter.writtenCommands) == 0 {
		return true
	}
	if !g.queuedCommandSubmitter().SubmitAndWaitForReadback() {
		return false
	}
	g.collectVirtualFeedback(g.Painter.currentFrame)
	g.rvtRaster.retire(g, g.Painter.currentFrame)
	return true
}

func (g *GPUDevice) readyFrameImpl(inst *GPUApplicationInstance, window RenderingContainer, camera cameras.Camera, uiCamera cameras.Camera, lights LightsForRender, runtime float32, views []RenderViewFrame) bool {
	defer tracing.NewRegion("Vulkan.readyFrameImpl").End()
	painter := &g.Painter
	ld := &g.LogicalDevice

	// Coalesce resize, surface invalidation and policy changes before acquire.
	w, h := window.GetDrawableSize()
	if w <= 0 || h <= 0 {
		time.Sleep(10 * time.Millisecond)
		return false
	}
	if g.needsSwapChain(w, h) {
		if err := ld.RemakeSwapChain(window, inst, g); err != nil {
			time.Sleep(10 * time.Millisecond)
			return false
		}
	}

	g.submission.fence = vk.Fence(ld.SwapChain.renderFences[painter.currentFrame].Handle)
	t := g.timing.Load()
	if t != nil && !t.requested() {
		t = nil
	}
	cpu := RenderCPUTiming{Between: t.checkpoint()}
	if res := vk.WaitForFences(vk.Device(ld.Handle), 1, &g.submission.fence, vulkan_const.True, math.MaxUint64); res != vulkan_const.Success {
		g.recordDeviceLoss("waiting for frame slot", res)
		slog.Error("failed to wait for frame slot", "result", res)
		return false
	}
	cpu.Fence = t.checkpoint()
	g.rvtRaster.retire(g, painter.currentFrame)
	g.collectVirtualFeedback(painter.currentFrame)
	painter.resetTargetBlitCommands(painter.currentFrame)
	for _, renderPass := range ld.renderPassCache {
		renderPass.resetViewCommandSets(painter.currentFrame)
	}
	frame := painter.currentFrame
	cpu.Setup = t.checkpoint()
	res := vk.AcquireNextImage(vk.Device(ld.Handle),
		vk.Swapchain(ld.SwapChain.Handle),
		math.MaxUint64, vk.Semaphore(ld.SwapChain.imageSemaphores[frame].Handle),
		vk.Fence(vk.NullHandle), &painter.imageIndex[frame])
	cpu.Acquire = t.checkpoint()
	switch res {
	case vulkan_const.Success:
		// Do nothing
	case vulkan_const.Suboptimal:
		w, h := window.GetDrawableSize()
		if int32(w) != ld.SwapChain.Extent.Width() || int32(h) != ld.SwapChain.Extent.Height() {
			g.invalidateSwapChain()
			return false
		}
	case vulkan_const.ErrorOutOfDate:
		g.invalidateSwapChain()
		return false
	case vulkan_const.NotReady, vulkan_const.Timeout:
		w, h := window.GetDrawableSize()
		if int32(w) != ld.SwapChain.Extent.Width() || int32(h) != ld.SwapChain.Extent.Height() {
			g.invalidateSwapChain()
			return false
		}
		// Presentation engine has no available image yet; sleep briefly to avoid a 100% CPU spin loop.
		time.Sleep(time.Millisecond)
		return false
	default:
		g.recordDeviceLoss("acquiring swapchain image", res)
		slog.Error("Failed to acquire swap chain image", "result", res)
		return false
	}
	ld.bufferTrash.Cycle()
	ld.vfxArena.advance(g)
	ld.instanceArena.reclaim(g, &ld.instanceArenaBytes)
	g.recycleGPUTiming(frame)
	for _, state := range g.globalUniforms {
		if t := state.temporal; t != nil {
			t.active, t.recorded, t.paused = false, false, false
			t.rigid.reset()
			t.rigidTexture = nil
		}
	}
	if err := g.updateGlobalUniformBuffers(views, camera, uiCamera, lights, runtime); err != nil {
		// Acquire succeeded but no submission will wait on its semaphore.
		g.invalidateSwapChain()
		slog.Error("Failed to update global uniforms after acquire", "error", err)
		return false
	}
	if painter.caches != nil {
		g.geometry.beginFrame(g, painter.caches.MeshCache().GeometrySettings())
	}
	painter.combinedTargets.beginFrame(g)
	g.recordPendingImageWrites(frame)
	g.rvtRaster.enqueue(g, frame)
	for _, r := range painter.takePreRuns() {
		r()
	}
	painter.executeCompute(g)
	if t != nil && t.active != nil {
		cpu.Setup += t.checkpoint()
		t.active.cpu = cpu
	}
	return true
}
