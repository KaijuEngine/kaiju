// Copyright (c) 2015-present Brent Farris. MIT License.

package lighting_workspace

import (
	"strings"
	"testing"
	"time"

	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/lighting"
)

func TestGIPreviewDoesNotChangeGame(t *testing.T) {
	base := lighting.Default().Default
	p := base
	p.RayTracing = setGIEnabled(p.RayTracing, true)
	r := p.RayTracing
	if err := p.Validate(); err != nil || !r.Enabled || !r.GlobalIllumination || !r.Denoise || r.DirectionalShadows || r.LocalShadows || r.AmbientOcclusion || r.ContactShadows || r.Reflections {
		t.Fatalf("unexpected first GI settings %+v, %v", r, err)
	}
	p.RayTracing.Reflections = true
	p.RayTracing.GIDistance = 8
	for _, tc := range []struct {
		view  string
		debug lighting.RayDebug
		gi    bool
	}{
		{"shaded", lighting.RayDebugOff, true}, {"gi", lighting.RayDebugGI, true},
		{"coverage", lighting.RayDebugCoverage, true}, {"off", lighting.RayDebugOff, false},
	} {
		preview := giPreview(p, tc.view)
		rt := preview.RayTracing
		if err := preview.Validate(); err != nil || rt.Debug != tc.debug || rt.GlobalIllumination != tc.gi || rt.GIDistance != 8 || !rt.Reflections {
			t.Errorf("%s: %+v, %v", tc.view, rt, err)
		}
	}
	if giPreview(p, "shaded") != p || giPreview(base, "shaded") != base || !giPreview(base, "coverage").RayTracing.Enabled {
		t.Fatal("preview modified original settings or needs a saved ray preset")
	}
	disabled := p.RayTracing
	disabled.Enabled = false
	if setGIEnabled(disabled, true) != p.RayTracing {
		t.Fatal("enabling GI discarded authored ray settings")
	}
}

func TestGIQualityIsIndependent(t *testing.T) {
	r := setGIEnabled(lighting.RayTracing{}, true)
	r.Backend = lighting.RayBackendQuery
	r.GIQuality, r.IndirectSamples, r.HistoryWeight, r.Denoise = "custom", 3, .7, false
	r.GIStrength, r.GIDistance, r.MaxDistance = 1.5, 12, 25
	for _, quality := range []string{"advanced", "low", "high", "medium", "off"} {
		next, err := r.WithBaseQuality(quality)
		if err != nil || next.Validate() != nil || next.Quality != quality || next.Enabled != (quality != "off") ||
			!next.GlobalIllumination || next.GIQuality != r.GIQuality || next.IndirectSamples != r.IndirectSamples ||
			next.HistoryWeight != r.HistoryWeight || next.Denoise != r.Denoise || next.Backend != r.Backend ||
			next.GIStrength != r.GIStrength || next.GIDistance != r.GIDistance || next.MaxDistance != r.MaxDistance {
			t.Fatalf("preset %s reset GI: %+v (%v)", quality, next, err)
		}
	}
	r.GlobalIllumination = false
	advanced, _ := r.WithBaseQuality("advanced")
	if advanced.GlobalIllumination || !advanced.Reflections {
		t.Fatal("advanced must preserve a GI opt-out")
	}
}

func TestGIRecommendations(t *testing.T) {
	caps := rendering.RayTracingCapabilities{DeviceEnabled: true}
	for _, tc := range []struct {
		platform string
		gpu      gpu_types.PhysicalDeviceType
		quality  string
		fps      int
	}{
		{"android", gpu_types.PhysicalDeviceTypeDiscreteGpu, "low", 30},
		{"", gpu_types.PhysicalDeviceTypeIntegratedGpu, "medium", 60},
		{"", gpu_types.PhysicalDeviceTypeDiscreteGpu, "high", 120},
	} {
		s := suggestGI(tc.platform, tc.gpu, caps)
		if s.quality != tc.quality || s.fps != tc.fps {
			t.Fatal(tc, s)
		}
	}
	caps.DedicatedVideoBytes = 8 << 30
	if suggestGI("", gpu_types.PhysicalDeviceTypeOther, caps).quality != "high" {
		t.Fatal("DXGI dedicated memory ignored")
	}
	caps.SoftwareGI = true
	if suggestGI("", gpu_types.PhysicalDeviceTypeOther, caps).quality != "low" {
		t.Fatal("software path should take priority")
	}
}

func TestGIReadout(t *testing.T) {
	var caps rendering.RayTracingCapabilities
	stats := rendering.RayTracingStats{Dispatched: true, GlobalIllumination: true, Reflections: true,
		IndirectOutputBytes: 1 << 20, IndirectHistoryBytes: 2 << 20, MaterialBytes: 4 << 20, AccelerationBytes: 6 << 20,
		SurfaceWidth: 80, SurfaceHeight: 45, GIQuality: "medium"}
	timing := rendering.GPUFrameTiming{Sequence: 1, Supported: true, Duration: 10 * time.Millisecond, Count: 3}
	timing.Passes[0] = rendering.GPUPassTiming{Name: "ray_indirect", Duration: time.Millisecond}
	timing.Passes[1] = rendering.GPUPassTiming{Name: "ray_build", Duration: time.Millisecond}
	timing.Passes[2] = rendering.GPUPassTiming{Name: "ray_indirect", Duration: time.Millisecond}
	r := giTiming(nil, caps, stats, timing, 60)
	if !strings.Contains(r.grid, "80×45") || !strings.Contains(r.cost, "GI + reflections 2.00 ms") ||
		!strings.Contains(r.cost, "12%") || !strings.Contains(r.frame, "60%") ||
		!strings.Contains(r.memory, "3.0 MiB") || !strings.Contains(r.memory, "10.0 MiB") {
		t.Fatalf("%+v", r)
	}
	timing.Supported = false
	if r := giTiming(nil, caps, stats, timing, 120); r.fraction != 0 || !strings.Contains(r.cost, "unavailable") {
		t.Fatal(r)
	}
}
