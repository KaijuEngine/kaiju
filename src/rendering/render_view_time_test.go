package rendering

import "testing"

func TestStudioShaderClockIsolation(t *testing.T) {
	a := newRenderView(RenderViewOptions{}, 1)
	b := newRenderView(RenderViewOptions{}, 2)
	a.SetShaderTime(3.5)
	frame := newRenderViewFrame(a)
	a.SetShaderTime(0)
	if b.Options().OverrideShaderTime || !a.Options().OverrideShaderTime || a.Options().ShaderTime != 0 {
		t.Fatal("clock leaked or could not pause at zero")
	}
	a.ClearShaderTime()
	if a.Options().OverrideShaderTime || !frame.Options.OverrideShaderTime || frame.Options.ShaderTime != 3.5 {
		t.Fatal("render snapshot mutated or clock not released")
	}
}
