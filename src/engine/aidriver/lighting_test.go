package aidriver

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func TestGameRenderDiscoveryAndLimits(t *testing.T) {
	s := NewSession(&engine.Host{Window: &windowing.Window{}})
	if !slices.Contains(s.Capabilities, "lighting") {
		t.Fatal("missing lighting capability")
	}
	for _, name := range []string{"settings", "capabilities", "configure", "reset", "profile", "regression"} {
		if len(s.Help("render."+name)) == 0 {
			t.Fatal("missing help", name)
		}
	}
	h := s.Handler()
	if _, err := h(t.Context(), "execute", json.RawMessage(`{"script":"return kaiju.render.regression{baseline={typo=1}}"}`)); err == nil || !strings.Contains(err.Error(), "typo") {
		t.Fatal(err)
	}
	for _, q := range []string{"render.configure", "render.reset", "render.save"} {
		raw, _ := json.Marshal(session.Args{"query": q})
		if _, err := h(t.Context(), "inspect", raw); err == nil || !strings.Contains(err.Error(), "unknown inspection") {
			t.Fatal(q, err)
		}
	}
	for _, tc := range []struct{ args, contains string }{
		{"frames=0", "1..240"}, {"settle=241", "0..240"}, {"budgets={typo=2}", "typo"}, {"extra=true", "extra"},
	} {
		raw, _ := json.Marshal(session.Args{"script": "return kaiju.render.profile{" + tc.args + "}"})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), tc.contains) {
			t.Fatal(tc.args, err)
		}
	}
}

func TestGameLightingPatchAndReset(t *testing.T) {
	d := driver{host: &engine.Host{RenderViews: rendering.NewRenderViewManager()}}
	g := new(rendering.GPUDevice)
	v, _ := d.host.RenderViews.Default()
	d.host.RenderViews.SetShadowCapacity(2)
	do := func(name string, a session.Args) any {
		t.Helper()
		result, err := d.renderOnMain("render."+name, a, g)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if do("settings", nil).(session.Args)["legacy"] != true {
		t.Fatal("unconfigured view should retain camera settings")
	}
	do("configure", session.Args{"shadows": session.Args{"distance": 200, "memoryMiB": 64}, "maxAnisotropy": 8, "giTargetFPS": 120})
	do("configure", session.Args{"rayTracing": session.Args{"quality": "off"}})
	expected := v.Lighting()
	if expected.Distance != 200 || expected.RayTracing.Quality != "off" || !d.lighting.Active(v) ||
		expected.MaxAnisotropy != 8 || expected.GITargetFPS != 120 {
		t.Fatal("partial edits did not compose")
	}
	for _, opts := range []session.Args{
		{"stage": true}, {"platform": "windows"}, {"preset": "ultra"}, {"shadows": session.Args{"distance": -1}},
		{"rayTracing": session.Args{"quality": "advanced", "enabled": true}, "shadows": session.Args{"distance": 300}},
		{"maxAnisotropy": 3, "giTargetFPS": 0}, {"maxAnisotropy": 0, "giTargetFPS": 1001},
		{"skylight": session.Args{"mode": "baked"}},
	} {
		if _, err := d.renderOnMain("render.configure", opts, g); err == nil || v.Lighting() != expected {
			t.Fatal("invalid edit changed the view", opts, err)
		}
	}
	if do("reset", nil).(session.Args)["preview"] != false || v.Lighting() != (lighting.Profile{}) {
		t.Fatal("reset lost legacy settings")
	}
	do("configure", session.Args{"preset": "2d", "post": session.Args{"exposure": 1.5}})
	sprite, _ := lighting.Preset("2d")
	sprite.Post.Exposure = 1.5
	if v.Lighting() != sprite {
		t.Fatal("2D did not accept an exposure override")
	}
	do("configure", session.Args{"preset": "performance"})
	stage := lighting.Default().Default
	stage.MemoryMiB = 64
	if err := v.SetLighting(stage); err != nil {
		t.Fatal(err)
	}
	do("reset", nil)
	if v.Lighting() != stage {
		t.Fatal("reset overwrote game stage lighting")
	}
	do("configure", session.Args{"preset": "off"})
	do("reset", nil)
	if v.Lighting() != stage {
		t.Fatal("reset did not restore game stage lighting")
	}
}

func TestGameRayReservations(t *testing.T) {
	full := rendering.RayTracingCapabilities{DeviceEnabled: true, ProductionEnabled: true, FoliageEnabled: true, IndirectEnabled: true, PipelineEnabled: true}
	r, _ := lighting.RayTracingPreset("advanced")
	r.Backend = lighting.RayBackendPipeline
	if err := checkGameRays(r, full); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*rendering.RayTracingCapabilities){
		"device":     func(c *rendering.RayTracingCapabilities) { c.DeviceEnabled = false },
		"forced":     func(c *rendering.RayTracingCapabilities) { c.Forced = true },
		"production": func(c *rendering.RayTracingCapabilities) { c.ProductionEnabled = false },
		"foliage":    func(c *rendering.RayTracingCapabilities) { c.FoliageEnabled = false },
		"indirect":   func(c *rendering.RayTracingCapabilities) { c.IndirectEnabled = false },
		"pipeline":   func(c *rendering.RayTracingCapabilities) { c.PipelineEnabled = false },
	} {
		c := full
		change(&c)
		if err := checkGameRays(r, c); err == nil {
			t.Fatal("missing reservation accepted", name)
		}
	}
	r.Backend = lighting.RayBackendQuery
	full.PipelineEnabled = false
	if err := checkGameRays(r, full); err != nil {
		t.Fatal(err)
	}
}

func TestSoftwareGIReservations(t *testing.T) {
	c := rendering.RayTracingCapabilities{SoftwareGI: true}
	r, _ := lighting.RayTracingPreset("medium")
	r.DirectionalShadows, r.LocalShadows, r.ContactShadows, r.AmbientOcclusion = false, false, false, false
	r.GlobalIllumination = true
	if err := checkGameRays(r, c); err == nil || !strings.Contains(err.Error(), "foliage") {
		t.Fatal("missing foliage reservation accepted", err)
	}
	r.Foliage = false
	r.Backend = lighting.RayBackendPipeline
	if err := checkGameRays(r, c); err == nil || !strings.Contains(err.Error(), "pipeline") {
		t.Fatal("dedicated pipeline accepted in software mode", err)
	}
	r.Backend = lighting.RayBackendAuto
	if err := checkGameRays(r, c); err != nil {
		t.Fatal("GI alone required hardware reservations", err)
	}
	for _, effect := range []*bool{&r.Reflections, &r.DirectionalShadows, &r.LocalShadows, &r.ContactShadows, &r.AmbientOcclusion} {
		*effect = true
		if err := checkGameRays(r, c); err == nil {
			t.Fatal("software GI allowed an unavailable hardware effect", r)
		}
		*effect = false
	}
	// A software-only renderer can also be selected on a ray-capable device.
	c.DeviceEnabled, c.ProductionEnabled, c.FoliageEnabled, c.IndirectEnabled = true, true, true, true
	mixed, _ := lighting.RayTracingPreset("advanced")
	if err := checkGameRays(mixed, c); err == nil {
		t.Fatal("software renderer accepted unsupported hardware effects")
	}
	tuned := mixed
	tuned.GIQuality, tuned.IndirectSamples, tuned.GIStrength = "custom", 3, .5
	tuned.Denoise, tuned.HistoryWeight, tuned.MaxDistance = false, .5, 30
	if err := checkGameRayEdit(mixed, tuned, c); err != nil {
		t.Fatal("inherited hardware effects blocked a GI-only edit", err)
	}
	for _, mode := range []lighting.RayDebug{lighting.RayDebugCoverage, lighting.RayDebugGI, lighting.RayDebugRaw, lighting.RayDebugFiltered} {
		preview := tuned
		preview.Debug = mode
		if err := checkGameRayEdit(tuned, preview, c); err != nil {
			t.Fatal("inherited hardware effects blocked GI diagnostics", mode, err)
		}
		if err := checkGameRayEdit(preview, tuned, c); err != nil {
			t.Fatal("could not exit GI diagnostics", mode, err)
		}
	}
	hardware := tuned
	hardware.Debug = lighting.RayDebugReflections
	if err := checkGameRayEdit(tuned, hardware, c); err == nil {
		t.Fatal("hardware debug view accepted on software GI")
	}
	if err := checkGameRayEdit(r, tuned, c); err == nil {
		t.Fatal("GI edit enabled unavailable hardware effects")
	}
	c.Forced = true
	if err := checkGameRayEdit(mixed, tuned, c); err == nil {
		t.Fatal("GI edit bypassed an explicit driver override")
	}
	if err := checkGameRays(r, c); err == nil {
		t.Fatal("software GI bypassed an explicit driver override")
	}
	if err := checkGameRays(r, rendering.RayTracingCapabilities{}); err == nil {
		t.Fatal("GI accepted with neither backend")
	}
}
