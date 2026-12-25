/******************************************************************************/
/* queued_command_submitter_vulkan.go                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"log/slog"
	"math"
	"slices"

	"kaijuengine.com/platform/profiler/tracing"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

const queuedCommandStageCount = 2

// Vulkan consumes the submit and present arguments synchronously. Reuse
// their backing storage on the render thread across stages and frame slots.
type submissionScratch struct {
	commands     []vk.CommandBuffer
	fence        vk.Fence
	info         vk.SubmitInfo
	wait, signal [1]vk.Semaphore
	stages       [1]vk.PipelineStageFlags
	chain        vk.Swapchain
	present      vk.PresentInfo
}

type QueuedCommandSubmitter struct {
	device *GPUDevice
}

func (g *GPUDevice) queuedCommandSubmitter() QueuedCommandSubmitter {
	return QueuedCommandSubmitter{device: g}
}

func (s QueuedCommandSubmitter) QueuedCommandCount() int {
	if s.device == nil {
		return 0
	}
	return len(s.device.Painter.writtenCommands)
}

func (s QueuedCommandSubmitter) SubmitForPresent(waitSemaphores []vk.Semaphore, waitStages []vk.PipelineStageFlags, signalSemaphores []vk.Semaphore, fence vk.Fence) bool {
	defer tracing.NewRegion("QueuedCommandSubmitter.SubmitForPresent").End()
	return s.submit(queuedCommandSubmitOptions{
		waitSemaphores:   waitSemaphores,
		waitStages:       waitStages,
		signalSemaphores: signalSemaphores,
		signalFence:      fence,
		waitForFence:     false,
		errorContext:     "present",
	})
}

func (s QueuedCommandSubmitter) SubmitAndWaitForReadback() bool {
	defer tracing.NewRegion("QueuedCommandSubmitter.SubmitAndWaitForReadback").End()
	return s.submit(queuedCommandSubmitOptions{
		waitForFence: true,
		errorContext: "readback",
	})
}

type queuedCommandSubmitOptions struct {
	waitSemaphores   []vk.Semaphore
	waitStages       []vk.PipelineStageFlags
	signalSemaphores []vk.Semaphore
	signalFence      vk.Fence
	waitForFence     bool
	errorContext     string
}

func (s QueuedCommandSubmitter) submit(options queuedCommandSubmitOptions) (submitted bool) {
	if s.device == nil || len(s.device.Painter.writtenCommands) == 0 {
		return true
	}
	if options.waitForFence && s.device.stationary.enabled {
		s.device.stationary.reject("partial_submit")
	}
	defer func() {
		s.device.submission.info = vk.SubmitInfo{}
		if !submitted {
			if s.device.stationary.enabled {
				s.device.stationary.reject("submit")
			}
			clear(s.device.passes.shadowCache[:])
		}
		s.device.Painter.writtenCommands = s.device.Painter.writtenCommands[:0]
	}()
	if len(options.waitStages) != len(options.waitSemaphores) {
		slog.Error("queued command waits need one stage mask per semaphore", "context", options.errorContext)
		return false
	}
	scratch := &s.device.submission
	s.prepareSubmission(options)
	if scratch.fence == vk.NullFence {
		slog.Error("queued command batch has no fence", "context", options.errorContext)
		return false
	}
	s.device.flushUniforms()
	if s.device.stationary.enabled {
		s.device.stationarySubmit(options)
	}
	if !s.submitBatch(options) {
		return false
	}
	// Stationary reuse may omit a recorded opaque pass. Never mark the
	// page current unless this exact copy reached the graphics queue.
	for i := range s.device.Painter.writtenCommands {
		c := &s.device.Painter.writtenCommands[i]
		c.confirmChartUploads(scratch.commands[:scratch.info.CommandBufferCount])
	}
	return true
}

func (c *CommandRecorder) confirmChartUploads(submitted []vk.CommandBuffer) {
	if c.chartUploads != nil && slices.Contains(submitted, c.buffer) {
		for u := c.chartUploads; u != nil; u = u.next {
			*u.ticket = true
		}
	}
}

// Order uploads before draws, preserving queue order within each stage. Both
// are on the graphics queue and existing barriers cover their dependencies.
// One fence retires the whole batch, including all staging buffers.
func (s QueuedCommandSubmitter) prepareSubmission(options queuedCommandSubmitOptions) {
	scratch := &s.device.submission
	written := s.device.Painter.writtenCommands
	counts := s.stageCommandCounts()
	next := [queuedCommandStageCount]int{0, counts[0]}
	scratch.commands = slices.Grow(scratch.commands[:0], len(written))[:len(written)]
	scratch.fence = options.signalFence
	for i := range written {
		cmd := &written[i]
		stage := queuedCommandStage(cmd.stage)
		index := next[stage]
		next[stage]++
		scratch.commands[index] = cmd.buffer
		if options.waitForFence && index == len(written)-1 {
			scratch.fence = cmd.fence
		}
	}

	// Use one batch even when there is a final swapchain blit. Splitting
	// just to postpone the acquire wait cost more on the measured driver.
	info := &scratch.info
	*info = vk.SubmitInfo{
		SType:              vulkan_const.StructureTypeSubmitInfo,
		PCommandBuffers:    &scratch.commands[0],
		CommandBufferCount: uint32(len(written)),
	}
	if len(options.waitSemaphores) > 0 {
		info.WaitSemaphoreCount = uint32(len(options.waitSemaphores))
		info.PWaitSemaphores = &options.waitSemaphores[0]
		info.PWaitDstStageMask = &options.waitStages[0]
	}
	if len(options.signalSemaphores) > 0 {
		info.SignalSemaphoreCount = uint32(len(options.signalSemaphores))
		info.PSignalSemaphores = &options.signalSemaphores[0]
	}
}

func (s QueuedCommandSubmitter) stageCommandCounts() [queuedCommandStageCount]int {
	var counts [queuedCommandStageCount]int
	for i := range s.device.Painter.writtenCommands {
		counts[queuedCommandStage(s.device.Painter.writtenCommands[i].stage)]++
	}
	return counts
}

func queuedCommandStage(stage int) int {
	if stage < 0 || stage >= queuedCommandStageCount {
		return queuedCommandStageCount - 1
	}
	return stage
}

func (s QueuedCommandSubmitter) submitBatch(options queuedCommandSubmitOptions) bool {
	defer tracing.NewRegion("QueuedCommandSubmitter.QueueSubmit").End()
	vkDevice := vk.Device(s.device.LogicalDevice.Handle)
	scratch := &s.device.submission
	if res := vk.ResetFences(vkDevice, 1, &scratch.fence); res != vulkan_const.Success {
		slog.Error("failed to reset queued command fence",
			slog.String("context", options.errorContext),
			slog.Int("count", len(scratch.commands)),
			slog.Int("code", int(res)))
		return false
	}
	eCode := vk.QueueSubmit(vk.Queue(s.device.LogicalDevice.graphicsQueue), 1, &scratch.info, scratch.fence)
	if eCode != vulkan_const.Success {
		slog.Error("failed to submit queued command buffers",
			slog.String("context", options.errorContext),
			slog.Int("count", len(scratch.commands)),
			slog.Int("code", int(eCode)))
		return false
	}
	if !options.waitForFence {
		return true
	}
	wait := tracing.NewRegion("QueuedCommandSubmitter.WaitForFences")
	res := vk.WaitForFences(vkDevice, 1, &scratch.fence, vulkan_const.True, math.MaxUint64)
	wait.End()
	if res != vulkan_const.Success {
		slog.Error("failed to wait for queued command buffers",
			slog.String("context", options.errorContext),
			slog.Int("count", len(scratch.commands)),
			slog.Int("code", int(res)))
		return false
	}
	vk.ResetFences(vkDevice, 1, &scratch.fence)
	return true
}
