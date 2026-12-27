package lighting

import (
	"bytes"
	"encoding/json"
	"testing"

	"kaijuengine.com/matrix"
)

func TestRayTracingSnapshots(t *testing.T) {
	for _, name := range []string{"performance", "balanced", "ultra", "off"} {
		p, err := Preset(name)
		if err != nil || p.RayTracing != (RayTracing{}) {
			t.Fatalf("%s changed the game request", name)
		}
	}
	cfg := Default()
	p := cfg.Default
	for _, tc := range []struct {
		quality, stage, platform string
		samples                  int
	}{
		{"medium", "", "windows", 2},
		{"high", "temple", "", 4},
		{"low", "temple", "linux", 1},
		{"off", "temple", "android", 2},
		{"advanced", "gallery", "windows", 2},
	} {
		r, err := RayTracingPreset(tc.quality)
		if err != nil || r.Samples != tc.samples || r.Enabled != (tc.quality != "off") {
			t.Fatalf("quality %s: %+v, %v", tc.quality, r, err)
		}
		p.RayTracing = r
		cfg = cfg.With(tc.stage, tc.platform, p, false)
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ stage, platform, quality string }{
		{"", "windows", "medium"}, {"", "linux", ""}, {"temple", "windows", "high"},
		{"temple", "linux", "low"}, {"temple", "android", "off"}, {"other", "android", ""},
		{"gallery", "windows", "advanced"},
	} {
		r := got.Resolve(tc.stage, tc.platform).RayTracing
		if r != cfg.Resolve(tc.stage, tc.platform).RayTracing || r.Quality != tc.quality {
			t.Fatalf("%s@%s: %+v", tc.stage, tc.platform, r)
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		if got.Resolve("other", "android").RayTracing.Enabled {
			t.Fatal("override leaked")
		}
	}); n != 0 {
		t.Fatalf("disabled profile lookup allocated %g times", n)
	}
}

func TestGIQualityMigration(t *testing.T) {
	c := Default()
	legacy, _ := RayTracingPreset("advanced")
	legacy.GIQuality = ""
	legacy.GIDistance, legacy.GIStrength, legacy.IndirectSamples = 8, .75, 3
	c.Default.RayTracing = legacy
	c = c.With("stage", "android", c.Default, false)
	c = c.With("stage", "", Default().Default, false)
	disabled := c.Default
	disabled.RayTracing.Enabled = false
	disabled.RayTracing.GlobalIllumination = false
	c = c.With("", "windows", disabled, false)
	raw, err := json.Marshal(c)
	if err != nil || bytes.Contains(raw, []byte("giQuality")) {
		t.Fatal("expected old profile without GI quality", err)
	}
	got, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	legacy.GIQuality = "medium"
	disabled.RayTracing.GIQuality = "medium"
	if got.Default.RayTracing != legacy || got.Resolve("stage", "android").RayTracing != legacy {
		t.Fatal("migration lost authored settings or missed a scope")
	}
	if got.Resolve("stage", "windows").RayTracing != (RayTracing{}) {
		t.Fatal("migration overrode game defaults")
	}
	for save := range 2 {
		raw, err = json.Marshal(got)
		if err != nil || !bytes.Contains(raw, []byte(`"giQuality":"medium"`)) {
			t.Fatal("missing migrated GI setting", save, err)
		}
		got, err = Decode(raw)
		if err != nil || got.Resolve("", "windows").RayTracing != disabled.RayTracing ||
			got.Resolve("stage", "android").RayTracing != legacy || got.Default.RayTracing != legacy {
			t.Fatal("saved overrides failed to round-trip", save, err)
		}
	}
	for _, quality := range []string{"low", "medium", "high", "ultra", "custom"} {
		got.Default.RayTracing.GIQuality = quality
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		reloaded, err := Decode(raw)
		if err != nil || reloaded.Default.RayTracing != got.Default.RayTracing {
			t.Fatalf("GI quality %q failed to round-trip: %v", quality, err)
		}
	}
}

func BenchmarkRayTracingProfileLookup(b *testing.B) {
	for _, quality := range []string{"unconfigured", "off", "medium", "high"} {
		b.Run(quality, func(b *testing.B) {
			cfg := Default()
			p := cfg.Default
			if quality != "unconfigured" {
				p.RayTracing, _ = RayTracingPreset(quality)
			}
			cfg = cfg.With("", "windows", p, false)
			b.ReportAllocs()
			for b.Loop() {
				cfg.Resolve("temple", "windows")
			}
		})
	}
}

func TestInvalidRayTracing(t *testing.T) {
	if _, err := RayTracingPreset("ultra"); err == nil {
		t.Fatal("invalid ray preset accepted")
	}
	for name, mutate := range map[string]func(*RayTracing){
		"quality":             func(r *RayTracing) { r.Quality = "ultra" },
		"conflict":            func(r *RayTracing) { r.Quality = "off" },
		"lights":              func(r *RayTracing) { r.MaxLights = 9 },
		"samples":             func(r *RayTracing) { r.Samples = 0 },
		"history":             func(r *RayTracing) { r.HistoryWeight = 1 },
		"ao":                  func(r *RayTracing) { r.AOStrength = matrix.NaN() },
		"range":               func(r *RayTracing) { r.MaxDistance = 0 },
		"contact":             func(r *RayTracing) { r.ContactDistance = -.1 },
		"radius":              func(r *RayTracing) { r.AORadius = matrix.NaN() },
		"shadow":              func(r *RayTracing) { r.ShadowDistance = matrix.NaN() },
		"roughness":           func(r *RayTracing) { r.MaxRoughness = 1.01 },
		"reflection length":   func(r *RayTracing) { r.ReflectionDistance = 0 },
		"reflection strength": func(r *RayTracing) { r.ReflectionStrength = matrix.Inf(1) },
		"GI distance":         func(r *RayTracing) { r.GIDistance = matrix.NaN() },
		"GI strength":         func(r *RayTracing) { r.GIStrength = -1 },
		"GI quality":          func(r *RayTracing) { r.GIQuality = "advanced" },
		"indirect samples":    func(r *RayTracing) { r.IndirectSamples = 5 },
		"sun":                 func(r *RayTracing) { r.SunRadius = matrix.NaN() },
		"local":               func(r *RayTracing) { r.LocalRadius = -1 },
	} {
		p := Default().Default
		p.RayTracing, _ = RayTracingPreset("medium")
		mutate(&p.RayTracing)
		if p.Validate() == nil {
			t.Errorf("invalid %s accepted", name)
		}
	}
}
