package rendering

import (
	"log/slog"
	"sync/atomic"
	"time"

	"kaijuengine.com/platform/chrono"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

type framePacing struct {
	interval atomic.Int64
	clock    chrono.HighResolutionTimer
	started  bool
}

// SetFramePacingBudget lets short frames use spare time after present to
// wait for the oldest in-flight slot before the next render-thread handoff.
// A signaled slot returns immediately. This is not a frame rate limit.
// Pass zero to disable (the default). Safe to call from the update thread.
func (g *GPUDevice) SetFramePacingBudget(interval time.Duration) {
	g.pacing.interval.Store(int64(max(0, interval)))
}

func (p *framePacing) remaining(elapsed time.Duration) time.Duration {
	return max(0, time.Duration(p.interval.Load())-elapsed)
}

func (g *GPUDevice) paceAfterPresent() {
	p := &g.pacing
	defer p.clock.Start()
	if !p.started {
		p.started = true
		return
	}
	sc := &g.LogicalDevice.SwapChain
	if len(sc.Images) < 2 {
		return
	}
	// The ordinary ReadyFrame fence remains authoritative after a timeout,
	// swapchain change or error. Nothing is recycled or reset here.
	if wait := p.remaining(p.clock.Elapsed()); wait > 0 {
		slot := (g.Painter.currentFrame + 1) % len(sc.Images)
		g.submission.fence = vk.Fence(sc.renderFences[slot].Handle)
		res := vk.WaitForFences(vk.Device(g.LogicalDevice.Handle), 1, &g.submission.fence, vulkan_const.True, uint64(wait))
		if res != vulkan_const.Success && res != vulkan_const.Timeout {
			slog.Error("failed to wait for next frame slot after present", "result", res)
		}
	}
}
