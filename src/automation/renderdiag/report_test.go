package renderdiag

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func TestReportBudgetAndPairing(t *testing.T) {
	frames := make([]rendering.GPUFrameTiming, 20)
	rays := make([]rendering.RayTracingStats, len(frames))
	for i := range frames {
		f := &frames[i]
		f.Supported = true
		f.Duration = 8 * time.Millisecond
		f.CPU.Record = time.Duration(20-i) * time.Millisecond
		f.CPU.Fence = time.Millisecond
		f.CPU.Present = 3 * time.Millisecond
		f.Sequence = uint64(i + 10)
		rays[i].Dispatched = true
	}
	frames[0].Count = 3
	frames[0].Passes[2] = rendering.GPUPassTiming{Name: "camera passes", Duration: time.Millisecond / 2}
	frames[0].Passes[0] = rendering.GPUPassTiming{Name: "ray_build", Duration: time.Millisecond}
	frames[0].Passes[1] = frames[0].Passes[0]
	rays[0] = rendering.RayTracingStats{BLASBuilds: 5, BLASCompactions: 3, AccelerationBytes: 101, RetirementBytes: 50}
	rays[1].SoftwareGI, rays[1].GlobalIllumination = true, true
	rays[1].GIQuality = "medium"
	rays[1].SurfaceWidth, rays[1].SurfaceHeight = 160, 90
	rays[1].TraceWidth, rays[1].TraceHeight = 1280, 720
	rays[2].DedicatedPipeline, rays[2].Reflections = true, true
	data, err := Report(frames, rays, Args{"recordMaxMS": 19.9999, "recordP95MS": 19, "gpuP95MS": 8, "builds": int64(5), "missedDispatches": 0, "accelerationBytes": 100})
	if err != nil {
		t.Fatal(err)
	}
	if data["budgetPassed"] != false || !slices.Equal(data["violations"].([]string), []string{"accelerationBytes", "missedDispatches", "recordMaxMS"}) {
		t.Fatal(data["violations"])
	}
	m := data["metrics"].(Args)
	for name, want := range map[string]float64{"recordP50MS": 10, "recordP95MS": 19, "recordMaxMS": 20, "recordMeanMS": 10.5, "cameraPassesMaxMS": .5, "rayBuildMaxMS": 2, "wallMaxMS": 24, "compactions": 3, "accelerationBytes": 101} {
		if m[name] != want {
			t.Errorf("%s got %v want %v", name, m[name], want)
		}
	}
	f := data["samples"].([]any)[0].(Args)
	if f["recordMS"] != 20. || f["rayTracing"].(Args)["retirementBytes"] != uint64(50) {
		t.Fatal("lost peak pairing", f)
	}
	for i, want := range []string{"raster", "software", "pipeline", "query"} {
		r := data["samples"].([]any)[i].(Args)["rayTracing"].(Args)
		if r["activeBackend"] != want || r["softwareGI"] != (i == 1) {
			t.Fatal("lost per-frame traversal mode", r)
		}
		if i == 1 && (r["giQuality"] != "medium" || r["surfaceWidth"] != uint32(160) || r["surfaceHeight"] != uint32(90) ||
			r["traceWidth"] != uint32(1280) || r["traceHeight"] != uint32(720)) {
			t.Fatal("lost GI grid or view resolution", r)
		}
	}
	if _, err := json.Marshal(data); err != nil {
		t.Fatal(err)
	}
	frames[0].Dropped = 1
	if _, err := Report(frames, rays, Args{"rayBuildMaxMS": 10}); err == nil {
		t.Fatal("accepted dropped pass")
	}
	frames[1].Sequence++
	if _, err := Report(frames, rays, nil); err == nil {
		t.Fatal("accepted skipped frame")
	}
	if _, err := Report(frames, rays[:1], nil); err == nil {
		t.Fatal("accepted mismatched samples")
	}
	if _, err := Report(nil, nil, nil); err == nil {
		t.Fatal("accepted empty samples")
	}
}

func TestLocalShadowReportPairing(t *testing.T) {
	frames := make([]rendering.GPUFrameTiming, 2)
	rays := make([]rendering.RayTracingStats, len(frames))
	for i := range frames {
		frames[i].Sequence = uint64(i + 1)
		frames[i].Supported = true
		frames[i].Duration = time.Millisecond
		frames[i].CPU.Record = time.Millisecond
	}
	local := []rendering.LocalShadowStats{
		{Lights: 1, Faces: 6, Draws: 4, Budget: 4, Deferred: 2, MaxWaitFrames: 1},
		{Lights: 1, Faces: 6, Draws: 2, Budget: 4, Cached: 4},
	}
	if _, err := LightingReport(frames, rays, local[:1], nil); err == nil {
		t.Fatal("accepted mismatched local shadow samples")
	}
	report, err := LightingReport(frames, rays, local, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, sample := range report["samples"].([]any) {
		s := sample.(Args)["localShadows"].(Args)
		if s["draws"] != local[i].Draws || s["deferred"] != local[i].Deferred ||
			s["cached"] != local[i].Cached || s["maxWaitFrames"] != local[i].MaxWaitFrames {
			t.Fatalf("incorrect local shadow pairing at %d: %v", i, s)
		}
	}
}

func TestBudgetValidation(t *testing.T) {
	for _, v := range []any{matrix.Inf(1), float64(matrix.Inf(1)), float64(matrix.NaN()), -1, int64(-1), nil, "1", true} {
		if err := CheckBudgets(Args{"recordP99MS": v}); err == nil {
			t.Errorf("bad limit accepted %v", v)
		}
	}
	if err := CheckBudgets(Args{"recordMaxMs": 5}); err == nil {
		t.Fatal("misspelled budget")
	}
}

func TestPatchAndSerialize(t *testing.T) {
	base := lighting.Default().Default
	p, err := Patch(base, Args{"rayTracing": Args{"quality": "advanced", "backend": "query", "debug": "gi"}})
	if err != nil {
		t.Fatal(err)
	}
	p, err = Patch(p, Args{"rayTracing": Args{"giStrength": .4}})
	if err != nil || p.RayTracing.Backend.String() != "query" || p.RayTracing.Debug.String() != "gi" || base.RayTracing.Enabled {
		t.Fatal(err, p.RayTracing)
	}
	raw, err := json.Marshal(Settings(p))
	if err != nil {
		t.Fatal(err)
	}
	var m Args
	if err = json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m["rayTracing"].(Args)["debug"] != "gi" || m["rayTracing"].(Args)["backend"] != "query" {
		t.Fatal(m)
	}
	for _, v := range []Args{{"platform": "windows"}, {"rayTracing": Args{"backend": "other"}}, {"rayTracing": Args{"debug": "hidden"}}, {"rayTracing": Args{"debug": "gi", "globalIllumination": false}}} {
		if _, err := Patch(p, v); err == nil {
			t.Fatal("accepted bad patch", v)
		}
	}
}
