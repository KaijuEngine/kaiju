package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestTemporalScale(t *testing.T) {
	v := newRenderView(RenderViewOptions{Name: "world", TemporalAA: true}, 1)
	for _, s := range []matrix.Float{-.1, .49, 1.01} {
		if v.SetTemporalScale(s) == nil || validateRenderViewOptions(RenderViewOptions{Name: "world", TemporalScale: s}) == nil {
			t.Fatalf("accepted invalid scale %f", s)
		}
	}
	taa := gpuTemporal{width: 1281, height: 721}
	src := GlobalShaderData{View: matrix.Mat4Identity(), Projection: matrix.Mat4Identity(), ScreenSize: matrix.Vec2{1281, 721}}
	for _, step := range []struct {
		scale         matrix.Float
		paused, reuse bool
		width, height int
	}{
		{0, false, false, 1281, 721},
		{.5, false, false, 641, 361},
		{.5, false, true, 641, 361},
		{.5, true, false, 1281, 721},
		{.5, false, false, 641, 361},
		{.75, false, false, 961, 541},
		{1, false, false, 1281, 721},
		{1, false, true, 1281, 721},
	} {
		if err := v.SetTemporalScale(step.scale); err != nil {
			t.Fatal(err)
		}
		v.SetTemporalAAPaused(step.paused)
		u := src
		taa.jitter(newRenderViewFrame(v), &u)
		w, h := taa.rasterSize()
		if w != step.width || h != step.height || u.ScreenSize != (matrix.Vec2{matrix.Float(w), matrix.Float(h)}) ||
			taa.upscaling() != (w != taa.width) || (taa.push.valid != 0) != step.reuse {
			t.Fatalf("step %+v got %dx%d valid %d, screen %v", step, w, h, taa.push.valid, u.ScreenSize)
		}
		if step.paused && u != src || taa.upscaling() && taa.stationary() {
			t.Fatal("reduced raster escaped the temporal reconstruction path")
		}
		taa.recorded = taa.active
		taa.submitted()
	}
}
