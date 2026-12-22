package rendering

import "testing"

func TestNativeUIInvalidation(t *testing.T) {
	target := newRenderTarget(RenderTargetOptions{Name: "canvas", Width: 100, Height: 50}, nil)
	opts := RenderViewOptions{Name: "canvas", Target: target, NativeUI: true, UIIsolation: true, Camera: struct{}{}}
	if err := validateRenderViewOptions(opts); err != nil {
		t.Fatal(err)
	}
	v := newRenderView(opts, 1)
	first := newRenderViewFrame(v)
	if !first.IsEnabled() {
		t.Fatal("first frame must clear the target")
	}
	v.InvalidateUI()
	first.finishUI()
	next := newRenderViewFrame(v)
	if !next.IsEnabled() {
		t.Fatal("old frame swallowed an update")
	}
	next.finishUI()
	if newRenderViewFrame(v).IsEnabled() {
		t.Fatal("unchanged UI should retain its texture")
	}
	opts.UIIsolation = false
	if err := validateRenderViewOptions(opts); err == nil {
		t.Fatal("native UI cannot mix in world draws")
	}
}
