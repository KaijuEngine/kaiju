package host_container

import (
	"syscall/js"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/platform/chrono"
)

func TestBrowserFrameScheduling(t *testing.T) {
	g := js.Global()
	if g.Get("document").Truthy() || !g.Get("EventTarget").Truthy() {
		t.Skip("requires Node with EventTarget")
	}
	doc := g.Get("EventTarget").New()
	g.Set("document", doc)
	defer g.Delete("document")
	frames := 0
	request := js.FuncOf(func(_ js.Value, args []js.Value) any {
		frames++
		// Delivery must require a return to the event loop.
		g.Call("setTimeout", args[0], 1)
		return nil
	})
	defer request.Release()
	g.Set("requestAnimationFrame", request)
	defer g.Delete("requestAnimationFrame")
	var p platformFrames
	p.init(&engine.Host{})
	defer p.close()
	var clock chrono.HighResolutionTimer
	clock.Start()
	if dt := p.next(&clock); dt != 0 {
		t.Fatalf("startup advanced by %f", dt)
	}
	clock.Start()
	if dt := p.next(&clock); dt <= 0 {
		t.Fatalf("second tick delta %f", dt)
	}
	doc.Call("dispatchEvent", g.Get("Event").New("visibilitychange"))
	if dt := p.next(&clock); dt != 0 {
		t.Fatalf("hidden tab time advanced by %f", dt)
	}
	if frames != 3 {
		t.Fatalf("scheduled %d frames", frames)
	}
}
