package rendering

import (
	"testing"
	"time"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func TestTemporalScaleAndFeedback(t *testing.T) {
	v := newRenderView(RenderViewOptions{}, 0)
	config := TemporalResolution{Scale: 2.0 / 3, DetailScale: .8, GPUFrameBudget: 10 * time.Millisecond}
	v.SetTemporalResolution(config)
	v.SetTemporalResolution(config)
	if !v.options.TemporalAA || v.options.temporalRevision != 1 || v.geometry.shadowRevision != 1 {
		t.Fatal("unexpected invalidation")
	}
	if w, h := temporalExtent(1280, 720, config.Scale); w != 853 || h != 480 {
		t.Fatal(w, h)
	}
	var c temporalController
	for i := range 40 {
		seq := uint64(i + 1)
		got := c.update(config, seq, 14*time.Millisecond)
		if got < config.Scale || got > 1 || got != c.update(config, seq, 14*time.Millisecond) {
			t.Fatal("unbounded or duplicate feedback")
		}
	}
	if c.scale != config.Scale {
		t.Fatal("did not reach floor")
	}
	for i := range 128 {
		c.update(config, uint64(i+41), 5*time.Millisecond)
	}
	if c.scale != 1 {
		t.Fatal("did not recover")
	}
	v.SetTemporalResolution(TemporalResolution{})
	if v.options.resolution.Scale != 1 || v.options.resolution.DetailScale != 1 || v.geometry.shadowRevision != 2 {
		t.Fatal("native restore")
	}
}

func TestTemporalDetailAndSampleGrid(t *testing.T) {
	cam := cameras.NewStandardCamera(1920, 1080, 1920, 1080, matrix.Vec3{0, 0, 4})
	cam.SetLookAt(matrix.Vec3Zero())
	v := newRenderView(RenderViewOptions{Camera: cam}, 0)
	full := newRenderViewFrame(v).geometryProjection()
	v.SetTemporalResolution(TemporalResolution{Scale: .625})
	if p := newRenderViewFrame(v).geometryProjection(); p != full || p.pixelScale == 0 {
		t.Fatal("raster scale changed the geometry projection")
	}
	v.SetTemporalResolution(TemporalResolution{Scale: .625, DetailScale: .75})
	frame := newRenderViewFrame(v)
	p := frame.geometryProjection()
	if !matrix.Approx(p.pixelScale, full.pixelScale*.75) {
		t.Fatal("detail scale not reflected in selection")
	}
	p.pixelScale = full.pixelScale
	if p != full {
		t.Fatal("detail scale moved the frustum")
	}
	u := globalShaderDataForCamera(cam, nil, LightsForRender{}, 0, matrix.Vec2{1200, 675})
	tm := gpuTemporal{scaled: true, inputWidth: 1200, inputHeight: 675}
	unshifted := matrix.Mat4Multiply(u.View, u.Projection)
	if n := testing.AllocsPerRun(360, func() {
		g := u
		tm.jitter(frame, &g)
		if tm.next != unshifted || g.UIProjection != u.UIProjection || g.Projection == u.Projection || tm.push.width != 1200 || tm.push.height != 675 {
			panic("incompatible reconstruction grid")
		}
		tm.recorded = true
		tm.submitted()
	}); n != 0 {
		t.Fatalf("scaled jitter allocated %v", n)
	}
}

func TestTemporalMotionHistory(t *testing.T) {
	var m temporalMotion
	id := matrix.Mat4Identity()
	a := temporalInstance{owner: &ShaderDataBase{}, model: id, slot: 2}
	m.begin()
	m.add([]temporalInstance{a})
	m.resolve(id)
	if m.transforms[2] != (matrix.Mat4{}) {
		t.Fatal("new object reused history")
	}
	m.submit(true)
	m.begin()
	a.model[12] = 2
	m.add([]temporalInstance{a})
	m.resolve(id)
	if p := m.transforms[2].TransformPoint(matrix.Vec3{3, 1, 0}); p != (matrix.Vec3{1, 1, 0}) {
		t.Fatal(p)
	}
	bad := a
	bad.model[0] = 0
	m.add([]temporalInstance{bad})
	m.resolve(id)
	if m.transforms[2] != (matrix.Mat4{}) {
		t.Fatal("singular transform reused history")
	}
	m.add([]temporalInstance{a})
	b := a
	b.owner = &ShaderDataBase{}
	m.add([]temporalInstance{b})
	m.resolve(id)
	if m.transforms[2] != (matrix.Mat4{}) {
		t.Fatal("motion slot collision")
	}
	m.submit(false)
	if m.previous[2].owner != nil {
		t.Fatal("reused failed submission")
	}
	if n := testing.AllocsPerRun(360, func() { m.begin(); m.add([]temporalInstance{a}); m.resolve(id); m.submit(true) }); n != 0 {
		t.Fatalf("motion allocated %v", n)
	}
}

func TestTemporalSubmissionAndReset(t *testing.T) {
	var taa gpuTemporal
	if unsafe.Offsetof(taa.push.jitterX) != 84 || unsafe.Offsetof(taa.push.motionCount)+4 != reconstructionPushBytes {
		t.Fatal("reconstruction push layout")
	}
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
