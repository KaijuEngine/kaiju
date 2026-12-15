package rendering

import (
	"math"
	"testing"
	"unsafe"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestViewportDisplayControls(t *testing.T) {
	defaults := DefaultViewportDisplay()
	for _, name := range []string{"editing", "production", "modeling"} {
		d, err := ViewportPreset(name)
		if err != nil || d.Validate() != nil || d.Effective(true).Environment != defaults.Environment || d.Effective(false) != d {
			t.Fatalf("invalid %s preset or workspace isolation", name)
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

func TestViewportDisplaySnapshot(t *testing.T) {
	var u viewportShaderData
	if unsafe.Offsetof(u.display) != unsafe.Sizeof(GlobalShaderData{}) || unsafe.Sizeof(u) > 16*1024 {
		t.Fatal("editor uniforms must follow the global prefix and fit the Vulkan minimum")
	}
	g := GPUDevice{globalUniforms: map[*RenderView]*globalUniformBufferSet{nil: {}}}
	state := g.globalUniforms[nil]
	state.mapped[0] = unsafe.Pointer(&u)
	profile, _ := lighting.Preset("ultra")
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
	if !state.request.meter || !state.request.bloom || authored.Atmosphere.Fog[0] == 0 {
		t.Fatal("expected authored lighting")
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
		!state.request.meter || !state.request.bloom {
		t.Fatal("Lighting failed to restore authored environment")
	}
	clean, _ := ViewportPreset("production")
	if err := v.SetViewportDisplay(clean, GridXZ, 1); err != nil {
		t.Fatal(err)
	}
	if newRenderViewFrame(v).LayerMask() != RenderLayerWorld || stage.LayerMask() != RenderLayerWorld|RenderLayerEditor {
		t.Fatal("helpers modified the original layer mask")
	}
	v.ClearViewportDisplay()
	if restored := newRenderViewFrame(v); restored.Options.viewport != nil || restored.LayerMask() != production.LayerMask() {
		t.Fatal("editor state leaked to production")
	}
}
