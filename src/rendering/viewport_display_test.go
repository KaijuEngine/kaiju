package rendering

import (
	"math"
	"testing"
	"unsafe"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestStagePreviewRaster(t *testing.T) {
	if !build.Editor {
		t.Skip("editor-only preview")
	}
	profile := lighting.Default().Default
	v := newRenderView(RenderViewOptions{Target: &RenderTarget{}, LayerMask: RenderLayerWorld | RenderLayerEditor, Lighting: profile}, 0)
	r := &rayRenderer{software: new(softwareRayScene), advanced: true, defaults: RayTracingSettings{GlobalIllumination: true}}
	g := GPUDevice{rays: r}
	check := func(wantReduced, wantGI bool) {
		t.Helper()
		f := newRenderViewFrame(v)
		w, h, reduced := g.stagePreviewRaster(f, 1088, 754, 1920, 1080)
		if reduced != wantReduced || reduced && (w != 725 || h != 503) || r.selectSettings(&f) != wantGI {
			t.Fatalf("raster %dx%d, reduced %v, GI %v", w, h, reduced, r.settings.GlobalIllumination)
		}
		if v.Lighting() != profile || (!r.forced && f.Options.Lighting.Enabled == wantReduced) {
			t.Fatal("shadow change missing or escaped the reduced frame")
		}
	}
	d := DefaultViewportDisplay()
	set := func(slow bool) {
		t.Helper()
		if err := v.SetStageViewportDisplay(d, GridXZ, 1, slow); err != nil {
			t.Fatal(err)
		}
	}
	set(false)
	check(false, false)
	set(true)
	check(true, false)
	r.forced = true
	check(false, true)
	r.forced = false
	d.Environment.CameraPasses = true
	set(true)
	check(false, false)
	d.Environment.CameraPasses = false
	d.Environment.FullQuality = true
	set(true)
	check(false, true)
	if err := v.SetViewportDisplay(DefaultViewportDisplay(), GridXZ, 1); err != nil {
		t.Fatal(err)
	}
	check(false, true)
}

func TestViewportDisplayControls(t *testing.T) {
	defaults := DefaultViewportDisplay()
	authored := AuthoredViewportDisplay()
	if !authored.Environment.CameraPasses || defaults.Environment.CameraPasses || !defaults.Environment.CameraEffects {
		t.Fatal("Editing should bypass only the camera stack")
	}
	for _, name := range []string{"editing", "production", "modeling"} {
		d, err := ViewportPreset(name)
		if err != nil || d.Validate() != nil || d.Effective(true).Environment != authored.Environment || d.Effective(false) != d {
			t.Fatalf("invalid %s preset or workspace isolation", name)
		}
		if d.Environment.CameraPasses != (name == "production") || name == "editing" && d != defaults {
			t.Fatalf("unexpected camera defaults for %s", name)
		}
	}
	if _, err := ViewportPreset("unknown"); err == nil {
		t.Fatal("unknown preset accepted")
	}
	for _, bad := range []func(*ViewportDisplay){
		func(d *ViewportDisplay) { d.Grid.Contrast = "unknown" },
		func(d *ViewportDisplay) { d.Grid.Scale = "unknown" },
		func(d *ViewportDisplay) { d.Grid.Opacity = -1 },
		func(d *ViewportDisplay) { d.Grid.AxisOpacity = 2 },
		func(d *ViewportDisplay) { d.Grid.Color[0] = 1.01 },
		func(d *ViewportDisplay) { d.Grid.Thickness = .49 },
		func(d *ViewportDisplay) { d.Grid.MajorDivisions = 101 },
		func(d *ViewportDisplay) { d.Grid.Spacing = 0 },
		func(d *ViewportDisplay) { d.Grid.Spacing = float32(math.Inf(1)) },
		func(d *ViewportDisplay) { d.Environment.Background = "unknown" },
		func(d *ViewportDisplay) { d.Environment.Brightness = float32(math.NaN()) },
		func(d *ViewportDisplay) { d.Environment.Color[2] = -1 },
	} {
		d := defaults
		bad(&d)
		if d.Validate() == nil {
			t.Fatalf("accepted invalid display %+v", d)
		}
	}
}

func TestViewportPostExtent(t *testing.T) {
	var g GPUDevice
	var src, dst viewportShaderData
	src.ScreenSize = matrix.Vec2{766, 209}
	src.Time = 1.25
	src.display.Background = matrix.Vec4{.3, .4, .5, 1}
	s := globalUniformBufferSet{post: &postGPU{camera: &cameraGPU{}}}
	s.mapped[0] = unsafe.Pointer(&src)
	prepare := func(size matrix.Vec2) {
		if err := g.preparePostUniforms(&s, 0, size); err != nil {
			t.Fatal(err)
		}
	}
	prepare(src.ScreenSize)
	if s.postUniforms() != &s.viewUniforms || s.post.composite != nil {
		t.Fatal("native size should share scene uniforms")
	}
	// Supply mapped memory for the mock device's offscreen composite.
	s.post.composite = &viewUniforms{}
	s.post.composite.mapped[0] = unsafe.Pointer(&dst)
	extent := matrix.Vec2{1280, 720}
	prepare(extent)
	if dst.ScreenSize != extent || src.ScreenSize != (matrix.Vec2{766, 209}) || dst.Time != src.Time || build.Editor && dst.display != src.display {
		t.Fatal("incorrect post dimensions or missing display data")
	}
	dst.Post.Lens[3] = 3
	if src.Post.Lens[3] != 0 {
		t.Fatal("camera state leaked into the scene")
	}
	s.post.ready, s.post.camera.valid = true, true
	prepare(extent)
	if !s.post.ready || !s.post.camera.valid || dst.Post.Lens[3] != 0 {
		t.Fatal("steady preview dropped history or kept stale post flags")
	}
	src.ScreenSize[1]++
	prepare(extent)
	if s.post.ready || s.post.camera.valid {
		t.Fatal("pane resize reused temporal history")
	}
}

func TestViewportDisplaySnapshot(t *testing.T) {
	var u viewportShaderData
	if packedOffset(u, unsafe.Offsetof(u.display)) != packedSize(GlobalShaderData{}) || packedSize(u) > 16*1024 {
		t.Fatal("editor uniforms must follow the global prefix and fit the Vulkan minimum")
	}
	g := GPUDevice{globalUniforms: map[*RenderView]*globalUniformBufferSet{nil: {}}}
	state := g.globalUniforms[nil]
	state.mapped[0] = unsafe.Pointer(&u)
	profile, _ := lighting.Preset("ultra")
	profile.Post.Passes[0], _ = lighting.NewCameraPass("lens", "lensDistortion")
	profile.Post.Passes[1], _ = lighting.NewCameraPass("grain", "filmGrain")
	v := newRenderView(RenderViewOptions{Name: DefaultRenderViewName, LayerMask: RenderLayerWorld | RenderLayerEditor, Lighting: profile}, 0)
	production := newRenderViewFrame(v)
	edit, _ := ViewportPreset("modeling")
	if !build.Editor {
		if v.SetViewportDisplay(edit, GridYZ, 1) == nil || v.Options().viewport != nil {
			t.Fatal("game build activated an editor overlay")
		}
		return
	}
	edit.Grid.Scale = "snap"
	if err := v.SetViewportDisplay(edit, GridYZ, .125); err != nil {
		t.Fatal(err)
	}
	stage := newRenderViewFrame(v)
	if err := v.SetViewportDisplay(edit.Effective(true), GridXY, 0); err != nil {
		t.Fatal(err)
	}
	preview := newRenderViewFrame(v)
	update := func(frame RenderViewFrame) {
		if err := g.updateGlobalUniformBufferForView(frame, nil, nil, LightsForRender{}, 0); err != nil {
			t.Fatal(err)
		}
	}
	update(production)
	authored := u.GlobalShaderData
	if !state.request.meter || !state.request.bloom || authored.Atmosphere.Fog[0] == 0 || state.camera.count != 2 {
		t.Fatal("expected authored lighting")
	}
	if err := v.SetViewportDisplay(DefaultViewportDisplay(), GridXZ, 1); err != nil {
		t.Fatal(err)
	}
	update(newRenderViewFrame(v))
	if state.camera.count != 0 || !state.request.meter || !state.request.bloom ||
		u.GlobalShaderData != authored || v.Lighting() != profile {
		t.Fatal("Editing must skip the stack without changing grading or authored lighting")
	}
	if n := testing.AllocsPerRun(100, func() { update(stage) }); n != 0 {
		t.Fatalf("display update allocated %v times", n)
	}
	if u.display.Grid[0] != 3 || u.display.Scale[0] != .125 || u.display.Background != (matrix.Vec4{.32, .32, .32, -1}) ||
		state.request.meter || state.request.bloom || u.Atmosphere.Fog[0] != 0 || u.Post.Grade[3] != 0 ||
		u.SceneSky != authored.SceneSky || u.SceneSunRadiance != authored.SceneSunRadiance {
		t.Fatal("modeling overrides leaked into lighting or changed in flight")
	}
	update(preview)
	if u.display.Grid[0] != 2 || u.display.Scale[0] != 1 || u.GlobalShaderData != authored ||
		!state.request.meter || !state.request.bloom || state.camera.count != 2 {
		t.Fatal("Lighting failed to restore authored environment")
	}
	clean, _ := ViewportPreset("production")
	if err := v.SetViewportDisplay(clean, GridXZ, 1); err != nil {
		t.Fatal(err)
	}
	if newRenderViewFrame(v).LayerMask() != RenderLayerWorld || stage.LayerMask() != RenderLayerWorld|RenderLayerEditor {
		t.Fatal("helpers modified the original layer mask")
	}
	update(newRenderViewFrame(v))
	if state.camera.count != 2 {
		t.Fatal("Production did not restore camera passes")
	}
	bypassed := newRenderViewFrame(v)
	bypassed.Options.Lighting.Post.BypassPasses = true
	update(bypassed)
	if state.camera.count != 0 {
		t.Fatal("Production overrode the lighting profile's bypass")
	}
	v.ClearViewportDisplay()
	if restored := newRenderViewFrame(v); restored.Options.viewport != nil || restored.LayerMask() != production.LayerMask() {
		t.Fatal("editor state leaked to production")
	}
}
