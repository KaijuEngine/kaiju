package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func TestTemporalSubmissionAndReset(t *testing.T) {
	var taa gpuTemporal
	if unsafe.Offsetof(taa.push.depth) != 64 || unsafe.Offsetof(taa.push.valid)+4 != temporalPushBytes {
		t.Fatal("temporal push layout differs from temporal.comp")
	}
	view := newRenderView(RenderViewOptions{TemporalAA: true}, 0)
	frame := newRenderViewFrame(view)
	cam := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3{0, 0, 4})
	cam.SetLookAt(matrix.Vec3Zero())
	src := globalShaderDataForCamera(cam, nil, LightsForRender{}, 0, matrix.Vec2{1280, 720})
	jitter := func() {
		u := src
		taa.jitter(frame, &u)
		if u.UIProjection != src.UIProjection || u.View != src.View || u.Projection == src.Projection {
			t.Fatal("expected only camera projection jitter")
		}
	}
	jitter()
	if taa.push.valid != 0 || taa.phase != 0 {
		t.Fatal("new view reused stale history")
	}
	// Simulate a recording that failed to reach the graphics queue.
	taa.recorded = true
	jitter()
	if taa.push.valid != 0 || taa.phase != 0 || taa.dst != 0 {
		t.Fatal("advanced without submission")
	}
	var total matrix.Vec2
	for i := range 8 {
		u := src
		taa.jitter(frame, &u)
		total[0] += u.Projection[8] - src.Projection[8]
		total[1] += u.Projection[9] - src.Projection[9]
		taa.recorded = true
		taa.submitted()
		if taa.dst != (i+1)%2 || taa.push.previous != matrix.Mat4Multiply(u.View, u.Projection) {
			t.Fatal("did not retain submitted camera")
		}
	}
	if matrix.Abs(total[0]) > 1e-8 || matrix.Abs(total[1]) > 1e-8 || taa.phase != 0 {
		t.Fatalf("jitter drift %v", total)
	}
	jitter()
	if taa.push.valid != 2 {
		t.Fatal("fixed camera missed coverage resolve")
	}
	taa.submitted()
	src.View[12] += .1
	jitter()
	if taa.push.valid != 1 {
		t.Fatal("motion requires reprojection")
	}
	taa.submitted()
	view.ResetTemporalHistory()
	frame = newRenderViewFrame(view)
	jitter()
	if taa.push.valid != 0 {
		t.Fatal("camera cut retained history")
	}
	taa.submitted()
	src.Projection[0] *= 2
	jitter()
	if taa.push.valid != 0 {
		t.Fatal("changed projection retained history")
	}
	taa.recorded = false
	taa.submitted()
	jitter()
	if taa.push.valid != 0 {
		t.Fatal("missing pass retained history")
	}
	if n := testing.AllocsPerRun(100, func() {
		u := src
		taa.jitter(frame, &u)
		taa.recorded = true
		taa.submitted()
	}); n != 0 {
		t.Fatalf("temporal preparation allocated %v", n)
	}
}
