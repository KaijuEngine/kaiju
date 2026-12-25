/******************************************************************************/
/* vk_command_buffer.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"
	"log/slog"
	"unsafe"
	"weak"

	"kaijuengine.com/engine/pooling"
	"kaijuengine.com/platform/profiler/tracing"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// Keep CommandRecorder comparable. Copies queued for submission retain the
// immutable list even when the original recorder starts another frame.
type chartUpload struct {
	ticket *bool
	next   *chartUpload
}

func (c *CommandRecorder) trackChartUpload(ticket *bool) {
	c.chartUploads = &chartUpload{ticket, c.chartUploads}
}

type CommandRecorder struct {
	chartUploads *chartUpload
	imageBarrier vk.ImageMemoryBarrier
	buffer       vk.CommandBuffer
	pool         vk.CommandPool
	poolingId    pooling.PoolGroupId
	elmId        pooling.PoolIndex
	fence        vk.Fence
	stage        int
	pooled       bool
}

type CommandRecorderSecondary struct {
	CommandRecorder
	renderPass weak.Pointer[RenderPass]
	subpassIdx uint32
	// Vulkan consumes these arguments synchronously. Keep them on the
	// recorder so escaping pointer arguments do not allocate per pass.
	inherit   vk.CommandBufferInheritanceInfo
	beginInfo vk.CommandBufferBeginInfo
	viewport  vk.Viewport
	scissor   vk.Rect2D
}

func NewCommandRecorder(device *GPUDevice) (CommandRecorder, error) {
	return createCommandPoolBufferPair(device, vulkan_const.CommandBufferLevelPrimary)
}

func NewCommandRecorderSecondary(device *GPUDevice, rp *RenderPass, subpassIdx int) (CommandRecorderSecondary, error) {
	c, err := createCommandPoolBufferPair(device, vulkan_const.CommandBufferLevelSecondary)
	if err != nil {
		return CommandRecorderSecondary{}, err
	}
	return CommandRecorderSecondary{
		CommandRecorder: c,
		renderPass:      weak.Make(rp),
		subpassIdx:      uint32(subpassIdx),
	}, err
}

func createCommandPoolBufferPair(device *GPUDevice, level vulkan_const.CommandBufferLevel) (CommandRecorder, error) {
	defer tracing.NewRegion("rendering.createCommandPoolBufferPair").End()
	alloc := commandRecorderAllocator{vk.CreateCommandPool, vk.AllocateCommandBuffers, vk.CreateFence, vk.DestroyCommandPool}
	return alloc.create(device, level)
}

// Keep allocation transactional. Destroying the new pool also frees its
// command buffer and releases the Vulkan dispatch binding. Only publish
// handles to the recorder and leak tracker once all three steps succeed.
type commandRecorderAllocator struct {
	createPool  func(vk.Device, *vk.CommandPoolCreateInfo, *vk.AllocationCallbacks, *vk.CommandPool) vulkan_const.Result
	allocate    func(vk.Device, *vk.CommandBufferAllocateInfo, *vk.CommandBuffer) vulkan_const.Result
	createFence func(vk.Device, *vk.FenceCreateInfo, *vk.AllocationCallbacks, *vk.Fence) vulkan_const.Result
	destroyPool func(vk.Device, vk.CommandPool, *vk.AllocationCallbacks)
}

func (a commandRecorderAllocator) create(device *GPUDevice, level vulkan_const.CommandBufferLevel) (CommandRecorder, error) {
	poolInfo := vk.CommandPoolCreateInfo{
		SType:            vulkan_const.StructureTypeCommandPoolCreateInfo,
		Flags:            vk.CommandPoolCreateFlags(vulkan_const.CommandPoolCreateResetCommandBufferBit),
		QueueFamilyIndex: uint32(device.PhysicalDevice.FindGraphicsFamiliy().Index),
	}
	vkDevice := vk.Device(device.LogicalDevice.Handle)
	var pool vk.CommandPool
	if a.createPool(vkDevice, &poolInfo, nil, &pool) != vulkan_const.Success || pool == vk.NullCommandPool {
		const e = "Failed to create command pool"
		slog.Error(e)
		return CommandRecorder{}, errors.New(e)
	}
	buffInfo := vk.CommandBufferAllocateInfo{
		SType:              vulkan_const.StructureTypeCommandBufferAllocateInfo,
		Level:              level,
		CommandBufferCount: 1,
		CommandPool:        pool,
	}
	var buffer vk.CommandBuffer
	if a.allocate(vkDevice, &buffInfo, &buffer) != vulkan_const.Success || buffer == vk.NullCommandBuffer {
		a.destroyPool(vkDevice, pool, nil)
		const e = "Failed to allocate command buffers"
		slog.Error(e)
		return CommandRecorder{}, errors.New(e)
	}
	cr := CommandRecorder{pool: pool, buffer: buffer}
	fenceInfo := vk.FenceCreateInfo{
		SType: vulkan_const.StructureTypeFenceCreateInfo,
	}
	if a.createFence(vkDevice, &fenceInfo, nil, &cr.fence) != vulkan_const.Success || cr.fence == vk.NullFence {
		a.destroyPool(vkDevice, pool, nil)
		const e = "Failed to create command fence"
		slog.Error(e)
		return CommandRecorder{}, errors.New(e)
	}
	device.LogicalDevice.dbg.track(unsafe.Pointer(pool))
	device.LogicalDevice.dbg.track(unsafe.Pointer(buffer))
	device.LogicalDevice.dbg.track(unsafe.Pointer(cr.fence))
	return cr, nil
}

func (c *CommandRecorder) Reset() {
	if vk.ResetCommandBuffer(c.buffer, 0) != vulkan_const.Success {
		recordingFailures.Add(1)
	}
}
func (c *CommandRecorder) End() {
	if vk.EndCommandBuffer(c.buffer) != vulkan_const.Success {
		recordingFailures.Add(1)
	}
}

// Input-only and identical for all primary command buffers.
var primaryBeginInfo = vk.CommandBufferBeginInfo{
	SType: vulkan_const.StructureTypeCommandBufferBeginInfo,
}

func (c *CommandRecorder) Begin() {
	c.chartUploads = nil
	defer tracing.NewRegion("CommandRecorder.Begin").End()
	c.Reset()
	if vk.BeginCommandBuffer(c.buffer, &primaryBeginInfo) != vulkan_const.Success {
		recordingFailures.Add(1)
		slog.Error("Failed to begin recording command buffer")
	}
}

func (c *CommandRecorder) Destroy(device *GPUDevice) {
	buff := c.buffer
	vkDevice := vk.Device(device.LogicalDevice.Handle)
	vk.FreeCommandBuffers(vkDevice, c.pool, 1, &buff)
	device.LogicalDevice.dbg.remove(unsafe.Pointer(buff))
	vk.DestroyCommandPool(vkDevice, c.pool, nil)
	device.LogicalDevice.dbg.remove(unsafe.Pointer(c.pool))
	vk.DestroyFence(vkDevice, c.fence, nil)
	device.LogicalDevice.dbg.remove(unsafe.Pointer(c.fence))
}

func (c *CommandRecorderSecondary) Begin(viewport vk.Viewport, scissor vk.Rect2D) {
	defer tracing.NewRegion("CommandRecorderSecondary.Begin").End()
	c.Reset()
	c.inherit = vk.CommandBufferInheritanceInfo{
		SType:      vulkan_const.StructureTypeCommandBufferInheritanceInfo,
		RenderPass: c.renderPass.Value().Handle,
		Subpass:    c.subpassIdx,
	}
	c.beginInfo = vk.CommandBufferBeginInfo{
		SType:            vulkan_const.StructureTypeCommandBufferBeginInfo,
		Flags:            vk.CommandBufferUsageFlags(vulkan_const.CommandBufferUsageRenderPassContinueBit),
		PInheritanceInfo: &c.inherit,
	}
	res := vk.BeginCommandBuffer(c.buffer, &c.beginInfo)
	c.beginInfo.PInheritanceInfo = nil
	if res != vulkan_const.Success {
		recordingFailures.Add(1)
		slog.Error("Failed to begin recording command buffer")
	}
	c.viewport, c.scissor = viewport, scissor
	vk.CmdSetViewport(c.buffer, 0, 1, &c.viewport)
	vk.CmdSetScissor(c.buffer, 0, 1, &c.scissor)
}
