/******************************************************************************/
/* queued_command_submitter_test.go                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"slices"
	"testing"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestQueuedCommandSubmitterCountsStages(t *testing.T) {
	device := &GPUDevice{}
	device.Painter.writtenCommands = []CommandRecorder{
		{stage: 1},
		{stage: 0},
		{stage: 1},
		{stage: 99},
	}
	submitter := device.queuedCommandSubmitter()

	if submitter.QueuedCommandCount() != 4 {
		t.Fatalf("queued command count = %d, want 4", submitter.QueuedCommandCount())
	}
	counts := submitter.stageCommandCounts()
	if counts[0] != 1 || counts[1] != 3 {
		t.Fatalf("stage counts = %v, want [1 3]", counts)
	}
}

func TestQueueFrameBatchOrderAndSemaphores(t *testing.T) {
	device := &GPUDevice{}
	p := &device.Painter
	p.currentFrame = 1
	var handles [6]byte
	commands := make([]vk.CommandBuffer, len(handles))
	for i := range handles {
		commands[i] = vk.CommandBuffer(unsafe.Pointer(&handles[i]))
	}
	// Uploads may be queued after a draw. They run first, with every
	// draw and blit still covered by the final semaphore signal.
	for _, i := range []int{2, 0, 3, 1, 4, 5} {
		p.forceQueueCommand(CommandRecorder{buffer: commands[i]}, i < 2)
	}
	p.blitCmds[1].buffer = commands[4]
	s := device.queuedCommandSubmitter()
	scratch := &device.submission
	scratch.stages[0] = vk.PipelineStageFlags(vulkan_const.PipelineStageColorAttachmentOutputBit | vulkan_const.PipelineStageTransferBit)
	options := queuedCommandSubmitOptions{
		waitSemaphores: scratch.wait[:], waitStages: scratch.stages[:],
		signalSemaphores: scratch.signal[:], signalFence: vk.Fence(unsafe.Pointer(new(byte))),
	}
	s.prepareSubmission(options)
	if !slices.Equal(scratch.commands, commands) || scratch.fence != options.signalFence {
		t.Fatal("incorrect stage order or frame fence")
	}
	present := scratch.info
	if present.PCommandBuffers != &scratch.commands[0] || present.CommandBufferCount != uint32(len(commands)) ||
		present.WaitSemaphoreCount != 1 || present.PWaitSemaphores != &scratch.wait[0] ||
		present.PWaitDstStageMask != &scratch.stages[0] || present.SignalSemaphoreCount != 1 ||
		present.PSignalSemaphores != &scratch.signal[0] {
		t.Fatalf("unexpected swapchain submission %+v", present)
	}
	if n := testing.AllocsPerRun(100, func() { s.prepareSubmission(options) }); n != 0 {
		t.Fatalf("warmed submission allocated %g times", n)
	}
}

func TestQueueReadbackRetiresBothStagesWithOneFence(t *testing.T) {
	device := &GPUDevice{}
	drawFence := vk.Fence(unsafe.Pointer(new(byte)))
	device.Painter.forceQueueCommand(CommandRecorder{fence: drawFence}, false)
	device.Painter.forceQueueCommand(CommandRecorder{fence: vk.Fence(unsafe.Pointer(new(byte)))}, true)
	device.queuedCommandSubmitter().prepareSubmission(queuedCommandSubmitOptions{waitForFence: true})
	scratch := &device.submission
	if scratch.info.CommandBufferCount != 2 || scratch.fence != drawFence ||
		scratch.info.WaitSemaphoreCount != 0 || scratch.info.SignalSemaphoreCount != 0 {
		t.Fatal("readback must use the last ordered command's fence without presentation semaphores")
	}
}

func TestQueuedCommandSubmitterReadbackNoopsWithoutCommands(t *testing.T) {
	device := &GPUDevice{}
	if !device.queuedCommandSubmitter().SubmitAndWaitForReadback() {
		t.Fatalf("readback submitter should succeed with no queued commands")
	}
	if !device.FlushForReadback() {
		t.Fatalf("FlushForReadback should succeed with no queued commands")
	}
}
