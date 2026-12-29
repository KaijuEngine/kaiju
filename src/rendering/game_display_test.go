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

func TestSpatialHistoryBindings(t *testing.T) {
	v := RenderViewFrame{SceneSize: image.Pt(960, 540)}
	var a, b geometryBlock
	taa := gpuTemporal{width: 1280, height: 720}
	taa.history[0] = &a
	for i := range 3 {
		v.Options.TemporalAA = i == 2
		v.Options.TemporalAAPaused = i == 2
		taa.jitter(v, &GlobalShaderData{Projection: matrix.Mat4Identity()})
		prev, out := taa.historyBuffers()
		if !taa.key.spatial || taa.push.valid != 0 || prev != &a || out != &a || taa.history[1] != nil {
			t.Fatal("spatial frame must bind one output without reading or owning a second buffer")
		}
		taa.recorded = true
		taa.submitted()
	}

	// The first temporal frame must start fresh after a spatial frame.
	v.Options.TemporalAAPaused = false
	taa.history[1] = &b
	taa.jitter(v, &GlobalShaderData{Projection: matrix.Mat4Identity()})
	prev, out := taa.historyBuffers()
	if taa.key.spatial || taa.push.valid != 0 || prev != &a || out != &b {
		t.Fatal("temporal resolve reused a spatial sample")
	}
	taa.recorded = true
	taa.submitted()
	taa.jitter(v, &GlobalShaderData{Projection: matrix.Mat4Identity()})
	if p, q := taa.historyBuffers(); p != out || q != prev || taa.push.valid == 0 {
		t.Fatal("temporal history did not follow the submitted frame")
	}
}
