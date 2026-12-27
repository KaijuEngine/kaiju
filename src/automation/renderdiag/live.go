package renderdiag

import (
	"context"
	"errors"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

// LiveFrames samples successful presentations even when simulation is paused.
// The callbacks run on the render thread. Only publish completed slices; on
// cancellation, any outstanding slots retain their private storage until
// recycled. No timer or callback is installed until a request arrives.
func LiveFrames(ctx context.Context, h *engine.Host, settle, frames int) ([]rendering.GPUFrameTiming, []rendering.RayTracingStats, error) {
	samples, rays, _, err := LiveLightingFrames(ctx, h, settle, frames)
	return samples, rays, err
}

// LiveLightingFrames pairs the default view's atlas counters with each
// presentation before the timestamp ring drains or another frame overwrites them.
func LiveLightingFrames(ctx context.Context, h *engine.Host, settle, frames int) ([]rendering.GPUFrameTiming, []rendering.RayTracingStats, []rendering.LocalShadowStats, error) {
	if settle < 0 || settle > 240 || frames < 1 || frames > 240 {
		return nil, nil, nil, errors.New("expected 1..240 frames and 0..240 settle frames")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, err
	}
	// Enable timing between frames, before the next ReadyFrame. Enabling it
	// from the caller could miss the first sample when settle is zero.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var device *rendering.GPUDevice
	samples := make([]rendering.GPUFrameTiming, frames)
	rays := make([]rendering.RayTracingStats, frames)
	local := make([]rendering.LocalShadowStats, frames)
	done := make(chan error, 1)
	count, retired, drain := 0, 0, 0
	var collect func(*rendering.GPUDevice, engine.RenderFrame)
	collect = func(g *rendering.GPUDevice, frame engine.RenderFrame) {
		if ctx.Err() != nil {
			return
		}
		switch {
		case device == nil:
			device = g
			context.AfterFunc(ctx, g.ObserveGPUTiming())
		case g != device:
			done <- errors.New("render device changed while profiling")
			return
		case settle > 0:
			settle--
		case count < frames:
			if err := g.CapturePresentedTiming(&samples[count]); err != nil {
				done <- err
				return
			}
			rays[count] = g.RayTracingStats()
			for i := range frame.Views {
				v := &frame.Views[i]
				if v.Name() == rendering.DefaultRenderViewName && v.IsEnabled() {
					local[count] = v.Key().LocalShadowStats()
					break
				}
			}
			count++
		default:
			// Each presentation advances the slot ring. A missing sample
			// after a full cycle can indicate a resize or timestamp loss.
			for retired < frames && samples[retired].Sequence != 0 {
				retired++
			}
			if retired == frames {
				done <- nil
				return
			}
			drain++
			if drain >= len(g.LogicalDevice.SwapChain.Images) {
				done <- errors.New("incomplete Vulkan samples, retry after any resize")
				return
			}
		}
		h.RunAfterRender(collect)
	}
	h.RunAfterRender(collect)
	select {
	case <-ctx.Done():
		return nil, nil, nil, ctx.Err()
	case err := <-done:
		if err != nil {
			return nil, nil, nil, err
		}
		return samples, rays, local, nil
	}
}
