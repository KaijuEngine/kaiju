package host_container

import (
	"syscall/js"

	"kaijuengine.com/engine"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering"
)

// Keep the host loop on its own goroutine. Running it inside the browser
// callback would deadlock any GPU operation that waits for a Promise.
type platformFrames struct {
	tick              chan struct{}
	frame, visibility js.Func
	resume            bool
}

func (p *platformFrames) init(h *engine.Host) {
	p.tick = make(chan struct{}, 1)
	p.frame = js.FuncOf(func(js.Value, []js.Value) any {
		p.tick <- struct{}{}
		return nil
	})
	// Don't advance the simulation by the time spent loading or in a
	// background tab, where browsers suspend animation callbacks.
	p.resume = true
	p.visibility = js.FuncOf(func(js.Value, []js.Value) any {
		p.resume = true
		return nil
	})
	js.Global().Get("document").Call("addEventListener", "visibilitychange", p.visibility)
	h.RunAfterRender(func(*rendering.GPUDevice, engine.RenderFrame) {
		js.Global().Call("dispatchEvent", js.Global().Get("Event").New("kaiju-ready"))
	})
}

func (p *platformFrames) next(clock *chrono.HighResolutionTimer) float64 {
	js.Global().Call("requestAnimationFrame", p.frame)
	<-p.tick
	dt := clock.Stop()
	if p.resume {
		p.resume = false
		return 0
	}
	return dt
}

func (p *platformFrames) close() {
	js.Global().Get("document").Call("removeEventListener", "visibilitychange", p.visibility)
	p.frame.Release()
	p.visibility.Release()
}
