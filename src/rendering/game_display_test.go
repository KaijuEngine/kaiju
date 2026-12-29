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

func TestSpatialHistoryAllocationFallback(t *testing.T) {
	v := RenderViewFrame{SceneSize: image.Pt(960, 540)}
	taa := gpuTemporal{width: 1280, height: 720}
	var output, history geometryBlock
	calls := 0
	allocate := func() *geometryBlock {
		calls++
		switch calls {
		case 1:
			return &output
		case 2, 3:
			return nil
		default:
			return &history
		}
	}
	frame := func() GlobalShaderData {
		t.Helper()
		u := GlobalShaderData{Projection: matrix.Mat4Identity(), ScreenSize: matrix.Vec2{1280, 720}}
		if !taa.prepareResolve(v, &u, allocate) {
			t.Fatal("lost the spatial output")
		}
		taa.recorded = true
		taa.submitted()
		return u
	}
	frame()
	v.Options.TemporalAA = true
	for range 3 {
		u := frame()
		prev, out := taa.historyBuffers()
		if calls != 2 || prev != &output || out != &output || taa.history[1] != nil {
			t.Fatal("failed history allocation must keep the first buffer without retrying every frame")
		}
		if !taa.upscaling() || !taa.key.spatial || taa.push.valid != 0 || taa.push.jitter != (matrix.Vec4{}) ||
			u.Projection != matrix.Mat4Identity() || u.ScreenSize != (matrix.Vec2{960, 540}) {
			t.Fatal("fallback must preserve the unjittered scene raster without history reads")
		}
	}
	v.Options.temporalRevision++
	frame()
	if calls != 3 || !taa.key.spatial {
		t.Fatal("history reset must retry allocation and preserve fallback on failure")
	}
	v.Options.TemporalAA = false
	frame()
	if calls != 3 || !taa.key.spatial {
		t.Fatal("disabling AA must keep the spatial buffer")
	}
	v.Options.TemporalAA = true
	frame()
	if calls != 4 || taa.history != [2]*geometryBlock{&output, &history} || taa.key.spatial || taa.push.valid != 0 {
		t.Fatal("re-enabling AA must retry allocation and start with a fresh sample")
	}
	frame()
	if calls != 4 || taa.push.valid == 0 {
		t.Fatal("temporal AA did not resume after recovery")
	}
}

func TestTemporalResolveRequiresOutputAndNativeHistory(t *testing.T) {
	taa := gpuTemporal{width: 1280, height: 720}
	v := RenderViewFrame{SceneSize: image.Pt(960, 540)}
	u := GlobalShaderData{Projection: matrix.Mat4Identity()}
	fail := func() *geometryBlock { return nil }
	if taa.prepareResolve(v, &u, fail) || taa.active {
		t.Fatal("cannot resolve without an output buffer")
	}
	taa.history[0] = new(geometryBlock)
	v.SceneSize = image.Point{}
	v.Options.TemporalAA = true
	if taa.prepareResolve(v, &u, fail) || taa.active || u.Projection != matrix.Mat4Identity() {
		t.Fatal("native temporal AA must never alias history and output")
	}
}
