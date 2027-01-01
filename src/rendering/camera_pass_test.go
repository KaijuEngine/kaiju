package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestViewportSampleWindow(t *testing.T) {
	const pixels = 640 * 480
	taa := &gpuTemporal{active: true, width: 640, height: 480}
	plan := cameraPlan{}
	for i := 1; i <= 3; i++ {
		plan.count = i - 1
		plan.graphs = i == 3
		limit := uint32((8*i + 28) * pixels)
		if !plan.canAccumulate(taa, limit) || plan.canAccumulate(taa, limit-1) {
			t.Fatalf("incorrect sample storage budget for %d camera images", i)
		}
	}
	for _, mode := range []uint32{0, 1, 2} {
		taa.push.valid = mode
		if taa.stationary() != (mode == 2) {
			t.Fatalf("unexpected stationary resolve for mode %d", mode)
		}
	}
	taa.motion.texture = &Texture{}
	if taa.stationary() {
		t.Fatal("particle motion must use velocity reprojection")
	}
}

func TestObjectMotionSampleWindow(t *testing.T) {
	var window cameraWindow
	var step cameraPush
	const offset = 1280 * 720
	check := func(valid, still, mixed bool, samples, mask, full, outlines int) {
		t.Helper()
		got := window.advance(&step, offset, valid, still, mixed, false)
		want := matrix.Vec4{matrix.Float(samples), matrix.Float(mask), matrix.Float(full)}
		if got != outlines || step.params != want || (samples > 0 && step.src != offset) {
			t.Fatalf("resolve %+v, outlines %d, want params %v and %d outlines", step, got, want, outlines)
		}
	}
	for i := 1; i <= 8; i++ {
		check(true, true, false, i, 0, 0, i)
	}
	// Motion keeps all eight phases but cannot interpret the previous
	// outline as a change mask. The following frame can reuse the mask.
	check(true, false, true, 8, 1, 1, 0)
	check(true, false, true, 8, 2, 1, 0)
	check(true, true, false, 1, 0, 0, 1)
	check(true, false, false, 0, 0, 0, 0)
	check(true, false, true, 1, 1, 0, 0)
	check(true, false, true, 2, 2, 0, 0)
	check(false, false, true, 1, 1, 0, 0)
}

func TestUpscaledWindowLayout(t *testing.T) {
	var window cameraWindow
	var step cameraPush
	check := func(upscaled bool, samples int, layout matrix.Float) {
		t.Helper()
		got := window.advance(&step, 400, true, true, false, upscaled)
		if got != samples || step.params != (matrix.Vec4{matrix.Float(samples), 0, 0, layout}) {
			t.Fatalf("upscaled=%v got %d outlines and params %v", upscaled, got, step.params)
		}
	}
	check(false, 1, 0)
	for i := 1; i <= 9; i++ {
		check(true, min(i, 8), 1)
	}
	check(false, 1, 0)
	check(false, 2, 0)
}

func TestCameraHistoryRouting(t *testing.T) {
	const n = 197 * 113
	for count := 1; count <= lighting.MaxCameraPasses; count++ {
		plan := cameraPlan{count: count}
		for i := range count {
			plan.active[i].Effect = lighting.CameraGraph
		}
		for slot := range 2 {
			for _, valid := range []bool{false, true} {
				final := plan.route(n, true, valid, slot, .125)
				previous := (2 - final) * n
				if final != uint32(2*slot) || plan.steps[count].dst != final*n || plan.steps[0].dst == previous {
					t.Fatal("incorrect final image")
				}
				for i := 1; i <= count; i++ {
					s := plan.steps[i]
					if s.src != plan.steps[i-1].dst || s.src == s.dst || s.dst == previous {
						t.Fatal("aliased history", count, slot, i)
					}
					if valid && (s.kernel != previous+1 || s.background[0] != .125) || !valid && (s.kernel != 0 || s.background[0] != 0) {
						t.Fatal("incorrect history or time", s)
					}
				}
			}
		}
	}
}

func TestCameraPlan(t *testing.T) {
	var u GlobalShaderData
	u.Post.Grade[3], u.SceneSky[3] = 1, 1
	u.ScreenSize = matrix.Vec2{193, 107}
	var plan cameraPlan
	post := lighting.PostPreset("balanced")
	bg := matrix.Vec4{.2, .3, .4, -1}
	prepare := func() { plan.prepare(&u, &post, bg) }
	for n := 0; n <= lighting.MaxCameraPasses; n++ {
		if n > 0 {
			post.Passes[n-1], _ = lighting.NewCameraPass(string(rune('a'+n)), "blur")
		}
		prepare()
		if plan.count != n || plan.steps[n].dst != 0 {
			t.Fatalf("result for %d passes is not in the first image", n)
		}
		if n == 0 {
			continue
		}
		if plan.steps[0].kernel != 0 || plan.steps[0].background != bg {
			t.Fatal("missing resolve")
		}
		for i := 1; i <= n; i++ {
			step := plan.steps[i]
			if step.src != plan.steps[i-1].dst || step.src == step.dst || step.src+step.dst != 193*107 || step.kernel == 0 {
				t.Fatalf("pass %d aliases input or reads stale output", i)
			}
		}
	}
	if testing.AllocsPerRun(100, prepare) != 0 {
		t.Fatal("allocated while planning")
	}
	for i := range post.Passes {
		post.Passes[i].Disabled = true
	}
	prepare()
	if plan.count != 0 {
		t.Fatal("disabled stack scheduled work")
	}
	post.Passes[2].Disabled = false
	post.Passes[2].Values[0] = 3
	prepare()
	if plan.count != 1 || plan.steps[1].params[0] != 3 {
		t.Fatal("bypass changed parameters")
	}
	post.BypassPasses = true
	prepare()
	if plan.count != 0 {
		t.Fatal("stack bypass ignored")
	}
	post.BypassPasses = false
	for _, field := range []*matrix.Float{&u.SkyTint[3], &u.SceneIndirect[3], &u.Post.Grade[3], &u.SceneSky[3]} {
		saved := *field
		*field = 0
		if field == &u.SkyTint[3] {
			*field = 1
		}
		if field == &u.SceneIndirect[3] {
			*field = -1
		}
		prepare()
		if plan.count != 0 {
			t.Fatal("debug or disabled view scheduled camera work")
		}
		*field = saved
	}
}

func TestCameraPassEditsPreserveHistory(t *testing.T) {
	m := NewRenderViewManager()
	v, _ := m.Default()
	p := lighting.Default().Default
	if err := v.SetLighting(p); err != nil {
		t.Fatal(err)
	}
	shadow, temporal := v.geometry.shadowRevision, v.options.temporalRevision
	p.Post.Passes[0], _ = lighting.NewCameraPass("lens", "lensDistortion")
	if err := v.SetLighting(p); err != nil {
		t.Fatal(err)
	}
	if v.Lighting() != p || shadow != v.geometry.shadowRevision || temporal != v.options.temporalRevision {
		t.Fatal("camera edit lost or invalidated world histories")
	}
}

func TestStationaryAccumulationForRuntimeViews(t *testing.T) {
	var u viewportShaderData
	cam := cameras.NewStandardCamera(640, 360, 640, 360, matrix.Vec3{0, 0, 4})
	cam.SetLookAt(matrix.Vec3Zero())
	sky := SkyEnvironment{Exposure: 1}
	run := func(name string, target *RenderTarget, configure func(*GPUDevice, *globalUniformBufferSet, *RenderViewOptions)) bool {
		taa := &gpuTemporal{active: true, width: 640, height: 360}
		state := &globalUniformBufferSet{temporal: taa}
		state.mapped[0] = unsafe.Pointer(&u)
		opts := RenderViewOptions{
			Name:       name,
			Target:     target,
			TemporalAA: true,
			Sky:        sky,
		}
		v := newRenderView(opts, 0)
		g := GPUDevice{globalUniforms: map[*RenderView]*globalUniformBufferSet{v: state}}
		g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange = 1 << 30
		if configure != nil {
			configure(&g, state, &opts)
			v = newRenderView(opts, 0)
			g.globalUniforms[v] = state
		}
		if err := g.updateGlobalUniformBufferForView(newRenderViewFrame(v), cam, nil, LightsForRender{}, 0); err != nil {
			t.Fatal(err)
		}
		return state.camera.accumulate
	}
	if !run(DefaultRenderViewName, nil, nil) {
		t.Fatal("default swapchain view did not enable stationary accumulation")
	}
	target := newRenderTarget(RenderTargetOptions{Name: "pane", Width: 640, Height: 360}, nil)
	if !run("pane", target, nil) {
		t.Fatal("render target view did not enable stationary accumulation")
	}
	if run("pane", nil, nil) {
		t.Fatal("non-default targetless view enabled stationary accumulation")
	}
	if !run(DefaultRenderViewName, nil, func(_ *GPUDevice, s *globalUniformBufferSet, _ *RenderViewOptions) {
		s.temporal.push.raster = 320 | 180<<16
	}) {
		t.Fatal("temporal upscaling lost stationary accumulation")
	}
	if run(DefaultRenderViewName, nil, func(_ *GPUDevice, s *globalUniformBufferSet, _ *RenderViewOptions) {
		s.temporal.push.raster = 320 | 180<<16
		s.temporal.key.spatial = true
	}) {
		t.Fatal("spatial upscaling enabled stationary accumulation")
	}
	if run(DefaultRenderViewName, nil, func(g *GPUDevice, _ *globalUniformBufferSet, _ *RenderViewOptions) {
		g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange = 1
	}) {
		t.Fatal("storage-constrained view enabled stationary accumulation")
	}
	if run(DefaultRenderViewName, nil, func(_ *GPUDevice, _ *globalUniformBufferSet, o *RenderViewOptions) {
		o.Lighting.RayTracing.Enabled = true
		o.Lighting.RayTracing.Debug = 1
	}) {
		t.Fatal("ray-tracing debug view enabled stationary accumulation")
	}
}
