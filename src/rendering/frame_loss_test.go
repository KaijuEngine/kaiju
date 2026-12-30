// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"testing"

	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestVulkanAbandonedAcquireReplacesSyncObjects(t *testing.T) {
	for _, empty := range []bool{true, false} {
		var device GPUDevice
		chain := &device.LogicalDevice.SwapChain
		chain.Handle = 1
		chain.renderFinishedSemaphores = chain.imageSemaphores[:1]
		if !empty {
			// A missing fence rejects the batch before calling Vulkan.
			device.Painter.forceQueueCommand(CommandRecorder{}, false)
		}
		if device.SwapFrame(nil, nil, 1, 1) || !chain.outOfDate {
			t.Fatalf("abandoned acquire left reusable synchronization (empty=%v)", empty)
		}
		if device.FrameError() != nil || device.queuedCommandSubmitter().QueuedCommandCount() != 0 {
			t.Fatal("failed frame should be recoverable without replaying commands")
		}
	}
}

func TestVulkanFrameDeviceLoss(t *testing.T) {
	var device GPUDevice
	for _, result := range []vc.Result{vc.Success, vc.Suboptimal, vc.NotReady, vc.Timeout, vc.ErrorOutOfDate} {
		device.recordDeviceLoss("acquire", result)
		if err := device.FrameError(); err != nil {
			t.Fatalf("recoverable result %v became terminal: %v", result, err)
		}
	}
	device.recordDeviceLoss("acquire", vc.ErrorDeviceLost)
	first := device.FrameError()
	if !errors.Is(first, vk.Error(vc.ErrorDeviceLost)) {
		t.Fatalf("device loss missing: %v", first)
	}
	device.recordDeviceLoss("submit", vc.ErrorDeviceLost)
	if device.FrameError() != first {
		t.Fatal("lost the original failing operation")
	}
	// There is deliberately no live device. None of these calls may get
	// as far as a Vulkan command, including during benchmark capture.
	if device.ReadyFrame(nil, nil, nil, nil, LightsForRender{}, 0, nil) || device.SwapFrame(nil, nil, 1, 1) {
		t.Fatal("accepted a frame after device loss")
	}
	if _, err := device.ScreenshotRGBA(); err != first {
		t.Fatalf("readback after loss: %v", err)
	}
	if device.FlushForReadback() || device.queuedCommandSubmitter().SubmitAndWaitForReadback() {
		t.Fatal("accepted a readback after device loss")
	}
}
