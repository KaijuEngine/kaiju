package rendering

import (
	"image"
	"testing"

	"kaijuengine.com/matrix"
)

func TestGameSceneRaster(t *testing.T) {
	v := RenderViewFrame{SceneSize: image.Pt(320, 240)}
	for _, aa := range []bool{false, true} {
		v.Options.TemporalAA = aa
		v.Options.TemporalScale = .5
		temporal := gpuTemporal{width: 1920, height: 1440}
		for range 3 {
			u := GlobalShaderData{Projection: matrix.Mat4Identity(), ScreenSize: matrix.Vec2{1920, 1440}}
			temporal.jitter(v, &u)
			w, h := temporal.rasterSize()
			if w != 320 || h != 240 || u.ScreenSize != (matrix.Vec2{320, 240}) {
				t.Fatal(w, h, u.ScreenSize)
			}
			if !aa && (temporal.push.valid != 0 || u.Projection != matrix.Mat4Identity()) {
				t.Fatal("spatial resolve used history or jitter")
			}
			temporal.recorded = true
			temporal.submitted()
		}
	}
}
