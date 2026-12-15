package rendering

import "errors"

// CapturePresentedTiming binds dst to the frame just presented, so a live
// profiler can pair immediately available scene counters with that frame's
// later CPU/GPU sample. Only call this on the render thread after a successful
// swap, with timing already enabled. Read dst on the render thread until its
// Sequence is nonzero. Never take a slot owned by another capture.
func (g *GPUDevice) CapturePresentedTiming(dst *GPUFrameTiming) error {
	t := g.timing.Load()
	n := len(g.LogicalDevice.SwapChain.Images)
	if t == nil || n == 0 || n > len(t.slots) || dst == nil {
		return errors.New("no presented frame to profile")
	}
	// SwapFrame advances currentFrame only after successful presentation.
	slot := &t.slots[(g.Painter.currentFrame+n-1)%n]
	if !slot.submitted || slot.count == 0 {
		return errors.New("no Vulkan timestamps for the presented frame")
	}
	if slot.output != nil {
		return errors.New("another profiler is capturing the presented frame")
	}
	*dst = GPUFrameTiming{}
	slot.output = dst
	return nil
}
