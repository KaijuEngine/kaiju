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

type CommandRecorder struct {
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
	poolInfo := vk.CommandPoolCreateInfo{
		SType:            vulkan_const.StructureTypeCommandPoolCreateInfo,
		Flags:            vk.CommandPoolCreateFlags(vulkan_const.CommandPoolCreateResetCommandBufferBit),
		QueueFamilyIndex: uint32(device.PhysicalDevice.FindGraphicsFamiliy().Index),
	}
	vkDevice := vk.Device(device.LogicalDevice.Handle)
	var pool vk.CommandPool
	if vk.CreateCommandPool(vkDevice, &poolInfo, nil, &pool) != vulkan_const.Success {
		const e = "Failed to create command pool"
		slog.Error(e)
		return CommandRecorder{}, errors.New(e)
	}
	device.LogicalDevice.dbg.track(unsafe.Pointer(pool))
	buffInfo := vk.CommandBufferAllocateInfo{
		SType:              vulkan_const.StructureTypeCommandBufferAllocateInfo,
		Level:              level,
		CommandBufferCount: 1,
		CommandPool:        pool,
	}
	var buffer vk.CommandBuffer
	if vk.AllocateCommandBuffers(vkDevice, &buffInfo, &buffer) != vulkan_const.Success {
		const e = "Failed to allocate command buffers"
		slog.Error(e)
		return CommandRecorder{}, errors.New(e)
	}
	device.LogicalDevice.dbg.track(unsafe.Pointer(buffer))
	cr := CommandRecorder{pool: pool, buffer: buffer}
	fenceInfo := vk.FenceCreateInfo{
		SType: vulkan_const.StructureTypeFenceCreateInfo,
	}
	vk.CreateFence(vkDevice, &fenceInfo, nil, &cr.fence)
	device.LogicalDevice.dbg.track(unsafe.Pointer(cr.fence))
	return cr, nil
}

func (c *CommandRecorder) Reset() { vk.ResetCommandBuffer(c.buffer, 0) }
func (c *CommandRecorder) End()   { vk.EndCommandBuffer(c.buffer) }

// Input-only and identical for all primary command buffers.
var primaryBeginInfo = vk.CommandBufferBeginInfo{
	SType: vulkan_const.StructureTypeCommandBufferBeginInfo,
}

func (c *CommandRecorder) Begin() {
	defer tracing.NewRegion("CommandRecorder.Begin").End()
	c.Reset()
	if vk.BeginCommandBuffer(c.buffer, &primaryBeginInfo) != vulkan_const.Success {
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
		slog.Error("Failed to begin recording command buffer")
	}
	c.viewport, c.scissor = viewport, scissor
	vk.CmdSetViewport(c.buffer, 0, 1, &c.viewport)
	vk.CmdSetScissor(c.buffer, 0, 1, &c.scissor)
}
