package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func TestTemporalRigidResetAndDeparture(t *testing.T) {
	group := rigidGroup()
	group.AddInstance(newTestDrawInstance())
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	group.CaptureDataForView(LightsForRender{}, view)
	state := group.viewStateForView(view.Key())
	taa := gpuTemporal{active: true, recorded: true}
	taa.rigid.capture(&group, state, false)
	if len(taa.rigid.draws) != 0 || len(taa.rigid.pending) != 1 {
		t.Fatal("reset must seed the next pose without issuing motion draws")
	}
	taa.submitted()
	taa.rigid.capture(&group, state, true)
	if taa.rigid.hasChanges() {
		t.Fatal("unchanged instance lost its pose after reset")
	}
	taa.submitted()
	// The object has left the view. No geometry is left to draw, but the
	// newly revealed background must bypass the stationary sample window.
	u := GlobalShaderData{SceneSky: matrix.Vec4{0, 0, 0, 1}}
	taa.push.valid = 2
	taa.drawRigidMotion(nil, view, &u)
	if taa.stationary() || taa.mixedMotion() || taa.push.valid != 3 || u.SceneSky[3] != 2 {
		t.Fatal("departure retained stationary camera accumulation")
	}
	taa.submitted()
	taa.push.valid = 2
	taa.drawRigidMotion(nil, view, &u)
	if !taa.stationary() {
		t.Fatal("empty view did not settle after departure")
	}
}

func TestTemporalMixedMotion(t *testing.T) {
	taa := gpuTemporal{active: true}
	taa.rigid.skin.draws = []skinnedMotionDraw{{}}
	for _, mode := range []uint32{0, 1, 2, 3, 3 | 8, 3 | 4} {
		taa.push.valid = mode
		if taa.mixedMotion() != (mode == 3 || mode == 3|8) {
			t.Fatalf("unexpected mixed motion for mode %d", mode)
		}
	}
	taa.push.valid = 3
	taa.motion.texture = &Texture{}
	if taa.mixedMotion() {
		t.Fatal("particle motion requires the ordinary temporal resolve")
	}
	taa.motion.texture = nil
	taa.push.raster = 320 | 180<<16
	if taa.mixedMotion() {
		t.Fatal("upscaling cannot use native camera samples")
	}
}

func TestTemporalPaneProjectionAndHistory(t *testing.T) {
	target := newRenderTarget(RenderTargetOptions{Name: "pane", Width: 640, Height: 360}, nil)
	frame := newRenderViewFrame(newRenderView(RenderViewOptions{Name: "pane", Target: target, TemporalAA: true}, 1))
	pane := &gpuTemporal{width: 1280, height: 720, overlay: new(viewUniforms)}
	state := &globalUniformBufferSet{temporal: pane}
	g := GPUDevice{globalUniforms: map[*RenderView]*globalUniformBufferSet{frame.Key(): state}}
	src := GlobalShaderData{View: matrix.Mat4Identity(), Projection: matrix.Mat4Identity(), ScreenSize: matrix.Vec2{640, 360}}
	var scene, overlay GlobalShaderData
	state.mapped[0] = unsafe.Pointer(&scene)
	pane.overlay.mapped[0] = unsafe.Pointer(&overlay)
	var rays rayHistory
	for i := range 8 {
		scene = src
		pane.jitter(frame, &scene)
		if scene.ScreenSize != src.ScreenSize ||
			matrix.Abs(scene.Projection[8])*1280 > 1 || matrix.Abs(scene.Projection[9])*720 > 1 {
			t.Fatal("jitter exceeded a half pixel of the opaque attachment")
		}
		if _, err := g.globalUniformBuffer(frame.Key(), 0, true); err != nil ||
			overlay != src || scene.Projection == overlay.Projection {
			t.Fatal("overlay and raster projections were not isolated")
		}
		if rays.samplePhase(&scene, pane, true) != i || rays.ready != (i != 0) {
			t.Fatal("pane jitter invalidated the ray denoiser")
		}
		rays.recorded, pane.recorded = true, true
		rays.submitted()
		pane.submitted()
	}
	// Same aspect ratio, same camera, different pane size.
	scene = src
	scene.ScreenSize = matrix.Vec2{960, 540}
	pane.jitter(frame, &scene)
	if pane.push.valid != 0 || rays.samplePhase(&scene, pane, true) != 0 || rays.ready {
		t.Fatal("pane resize retained temporal history")
	}
}

func TestTemporalPauseRetainsStorageAndRestartsHistory(t *testing.T) {
	view := newRenderView(RenderViewOptions{TemporalAA: true}, 0)
	frame := newRenderViewFrame(view)
	taa := gpuTemporal{width: 1280, height: 720}
	src := GlobalShaderData{View: matrix.Mat4Identity(), Projection: matrix.Mat4Identity()}
	for range 2 {
		u := src
		taa.jitter(frame, &u)
		taa.recorded = true
		taa.submitted()
	}
	if !taa.stationary() {
		t.Fatal("expected stationary samples before pause")
	}
	view.SetTemporalAAPaused(true)
	paused := newRenderViewFrame(view)
	if frame.Options.TemporalAAPaused || !paused.Options.TemporalAA || !paused.Options.TemporalAAPaused ||
		paused.Options.temporalRevision == frame.Options.temporalRevision {
		t.Fatal("pause changed the previous snapshot or failed to invalidate history")
	}
	var plan cameraPlan
	rays := rayHistory{ready: true, phase: 5}
	for range 10 {
		view.SetTemporalAAPaused(true)
		u := src
		taa.jitter(paused, &u)
		if u.Projection != src.Projection || taa.active || taa.stationary() || taa.ready || taa.recorded {
			t.Fatal("paused frame used jitter or temporal history")
		}
		if !plan.canAccumulate(&taa, 1<<30) || view.Options().temporalRevision != paused.Options.temporalRevision {
			t.Fatal("repeated pause changed scratch requirements or invalidated the view again")
		}
		if rays.samplePhase(&u, &taa, true) != 0 || rays.ready {
			t.Fatal("ray denoising retained the previous pose")
		}
		taa.submitted()
	}
	view.SetTemporalAAPaused(false)
	resumed := newRenderViewFrame(view)
	u := src
	taa.jitter(resumed, &u)
	if resumed.Options.temporalRevision == paused.Options.temporalRevision || taa.paused ||
		!taa.active || taa.phase != 0 || taa.push.valid != 0 || u.Projection == src.Projection {
		t.Fatal("resume did not start a new jitter sequence with empty history")
	}
	taa.recorded = true
	taa.submitted()
	u = src
	taa.jitter(resumed, &u)
	if !taa.stationary() {
		t.Fatal("stationary accumulation did not resume")
	}
}

func TestTemporalSubmissionAndReset(t *testing.T) {
	taa := gpuTemporal{width: 1280, height: 720}
	if packedOffset(taa.push, unsafe.Offsetof(taa.push.depth)) != 64 ||
		packedOffset(taa.push, unsafe.Offsetof(taa.push.jitter)) != 80 ||
		packedOffset(taa.push, unsafe.Offsetof(taa.push.valid)) != 96 ||
		packedOffset(taa.push, unsafe.Offsetof(taa.push.raster)) != 100 ||
		packedOffset(taa.push, unsafe.Offsetof(taa.push.exposure))+4 != temporalPushBytes {
		t.Fatal("temporal push layout differs from temporal.comp")
	}
	view := newRenderView(RenderViewOptions{TemporalAA: true}, 0)
	frame := newRenderViewFrame(view)
	cam := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3{0, 0, 4})
	cam.SetLookAt(matrix.Vec3Zero())
	src := globalShaderDataForCamera(cam, nil, LightsForRender{}, 0, matrix.Vec2{1280, 720})
	src.setSky(SkyEnvironment{Exposure: .035})
	jitter := func() {
		u := src
		taa.jitter(frame, &u)
		if taa.push.exposure != src.SceneHorizon[3] {
			t.Fatal("temporal resolve did not receive the view exposure")
		}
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
	var total, last matrix.Vec2
	for i := range 8 {
		u := src
		taa.jitter(frame, &u)
		current := matrix.Vec2{-u.Projection[8] * 640, -u.Projection[9] * 360}
		for j := range current {
			if matrix.Abs(taa.push.jitter[j]-current[j]) > 1e-6 || matrix.Abs(taa.push.jitter[j+2]-last[j]) > 1e-6 {
				t.Fatal("temporal raster offsets do not match submitted projections")
			}
		}
		last = current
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
