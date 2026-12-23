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
	do("configure", session.Args{"shadows": session.Args{"distance": 200, "memoryMiB": 64}})
	do("configure", session.Args{"rayTracing": session.Args{"quality": "off"}})
	expected := v.Lighting()
	if expected.Distance != 200 || expected.RayTracing.Quality != "off" || !d.lighting.Active(v) {
		t.Fatal("partial edits did not compose")
	}
	for _, opts := range []session.Args{
		{"stage": true}, {"platform": "windows"}, {"preset": "ultra"}, {"shadows": session.Args{"distance": -1}},
		{"rayTracing": session.Args{"quality": "advanced"}, "shadows": session.Args{"distance": 300}},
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
