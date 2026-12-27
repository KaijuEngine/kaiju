package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestRayDebugResolve(t *testing.T) {
	profile, _ := lighting.RayTracingPreset("advanced")
	for _, tc := range []struct {
		mode                         lighting.RayDebug
		reflections, gi, denoise     bool
		visibilityView, indirectView matrix.Float
	}{
		{lighting.RayDebugOff, true, true, true, 0, 0},
		{lighting.RayDebugShadows, false, false, true, 1, 0},
		{lighting.RayDebugAO, false, false, true, 2, 0},
		{lighting.RayDebugReflections, true, false, true, 0, 1},
		{lighting.RayDebugGI, false, true, true, 0, 1},
		{lighting.RayDebugRaw, true, true, false, 0, 0},
		{lighting.RayDebugFiltered, true, true, true, 0, 0},
		{lighting.RayDebugCoverage, true, true, true, 0, 2},
	} {
		p := profile
		p.Debug = tc.mode
		p.Denoise = tc.mode != lighting.RayDebugFiltered
		s := RayTracingProfile(p)
		if s.Debug != tc.mode || s.Reflections != tc.reflections || s.GlobalIllumination != tc.gi || s.Denoise != tc.denoise {
			t.Fatal(tc.mode, s)
		}
		var u GlobalShaderData
		if push := rayPush(&u, s, 0); push.filter[3] != tc.visibilityView {
			t.Fatal(tc.mode, push)
		}
		if s.indirect() {
			push := indirectPush(&u, new(viewLights), s, new(rayLighting), 0)
			if push.filter[3] != tc.indirectView || (push.ao[0] > 0) != tc.reflections || (push.shadows[0] > 0) != tc.gi {
				t.Fatal(tc.mode, push)
			}
		}
		p.Enabled = false
		if RayTracingProfile(p) != (RayTracingSettings{}) {
			t.Fatal("diagnostics activated disabled tracing", tc.mode)
		}
	}
}

func TestRayDebugHistoryTransitions(t *testing.T) {
	c := lighting.Default()
	c.Default.RayTracing, _ = lighting.RayTracingPreset("advanced")
	c.Default.RayTracing.Debug = lighting.RayDebugShadows
	var app GPUApplication
	app.ConfigureRayTracing(c, "windows", false)
	if !app.requestIndirect {
		t.Fatal("leaving the shadow debug view would silently lose indirect lighting")
	}
	v := RenderViewFrame{Enabled: true, Options: RenderViewOptions{Lighting: c.Default}}
	r := rayRenderer{advanced: true}
	for _, debug := range []lighting.RayDebug{lighting.RayDebugShadows, lighting.RayDebugAO, lighting.RayDebugReflections, lighting.RayDebugGI, lighting.RayDebugCoverage, lighting.RayDebugOff} {
		v.Options.Lighting.RayTracing.Debug = debug
		r.effects.ready, r.indirect.ready = true, true
		if !r.selectSettings(&v) || r.effects.ready || r.indirect.ready {
			t.Fatal("debug view inherited stale temporal history", debug)
		}
		r.effects.ready, r.indirect.ready = true, true
		if !r.selectSettings(&v) || !r.effects.ready || !r.indirect.ready {
			t.Fatal("stable debug view lost history", debug)
		}
	}
}
