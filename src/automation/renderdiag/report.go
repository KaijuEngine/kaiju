package renderdiag

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func Rays(device *rendering.GPUDevice) Args {
	r := RayFrame(device.RayTracingStats())
	r["deviceEnabled"] = device.LogicalDevice.RayQueriesEnabled()
	return r
}

func RayFrame(s rendering.RayTracingStats) Args {
	backend := "raster"
	switch {
	case s.SoftwareGI:
		backend = "software"
	case s.DedicatedPipeline:
		backend = "pipeline"
	case s.Dispatched:
		backend = "query"
	}
	return Args{
		"dispatched": s.Dispatched, "softwareGI": s.SoftwareGI,
		"activeBackend": backend, "traceWidth": s.TraceWidth, "traceHeight": s.TraceHeight,
		"surfaceWidth": s.SurfaceWidth, "surfaceHeight": s.SurfaceHeight, "giQuality": s.GIQuality,
		"reflections": s.Reflections, "globalIllumination": s.GlobalIllumination, "dedicatedPipeline": s.DedicatedPipeline,
		"materials": s.Materials, "materialBytes": s.MaterialBytes, "indirectHistoryBytes": s.IndirectHistoryBytes, "indirectOutputBytes": s.IndirectOutputBytes,
		"directionalShadows": s.DirectionalShadows, "localShadows": s.LocalShadows,
		"contactShadows": s.ContactShadows, "ambientOcclusion": s.AmbientOcclusion, "denoised": s.Denoised,
		"instances": s.Instances, "animatedInstances": s.AnimatedInstances, "maskedInstances": s.MaskedInstances,
		"warmHits": s.WarmHits, "warmBytes": s.WarmBytes,
		"blasCompactions": s.BLASCompactions, "compactionBytes": s.CompactionBytes,
		"retirementBytes": s.RetirementBytes,
		"localLights":     s.LocalLights, "blasCount": s.BLASCount, "blasBuilds": s.BLASBuilds,
		"blasRefits": s.BLASRefits, "tlasBuilds": s.TLASBuilds, "accelerationBytes": s.AccelerationBytes,
		"outputBytes": s.OutputBytes, "historyBytes": s.HistoryBytes, "maskBytes": s.MaskBytes,
	}
}

var series = [...]string{"record", "wall", "gpu", "fence", "submit", "present", "rayBuild", "rayEffects", "rayIndirect", "cameraPasses"}
var suffixes = [...]string{"MeanMS", "P50MS", "P95MS", "P99MS", "MaxMS"}

func limit(value any) (float64, bool) {
	switch x := value.(type) {
	case float64:
		return x, x >= 0 && !matrix.IsInf(x, 0)
	case int64:
		return float64(x), x >= 0
	case int:
		return float64(x), x >= 0
	}
	return 0, false
}

// CheckBudgets rejects misspellings before starting a potentially expensive run.
func CheckBudgets(budgets Args) error {
	for key, v := range budgets {
		ok := key == "accelerationBytes" || key == "builds" || key == "refits" || key == "compactions" || key == "missedDispatches"
		for _, name := range series {
			for _, suffix := range suffixes {
				if key == name+suffix {
					ok = true
				}
			}
		}
		if !ok {
			return fmt.Errorf("unknown render budget %q", key)
		}
		if _, valid := limit(v); !valid {
			return fmt.Errorf("budget %s must be a finite nonnegative number", key)
		}
	}
	return nil
}

func summarize(metrics Args, name string, values []float64) {
	slices.Sort(values)
	sum := 0.
	for _, v := range values {
		sum += v
	}
	n := len(values)
	stats := [...]float64{sum / float64(n), values[(n-1)/2], values[(95*n-1)/100], values[(99*n-1)/100], values[n-1]}
	for i, v := range stats {
		metrics[name+suffixes[i]] = v
	}
}

// Report is computed after capture. The RT counters correspond to the same
// submission as the timer, even when timestamps arrive several frames later.
func Report(samples []rendering.GPUFrameTiming, rays []rendering.RayTracingStats, budgets Args) (Args, error) {
	return LightingReport(samples, rays, nil, budgets)
}

// LightingReport includes local shadow counters when the caller captured
// them. A missing series must not look like a measured zero cost.
func LightingReport(samples []rendering.GPUFrameTiming, rays []rendering.RayTracingStats, local []rendering.LocalShadowStats, budgets Args) (Args, error) {
	if err := CheckBudgets(budgets); err != nil {
		return nil, err
	}
	if len(samples) == 0 || len(samples) != len(rays) {
		return nil, errors.New("expected corresponding frame timings and ray statistics")
	}
	if local != nil && len(samples) != len(local) {
		return nil, errors.New("expected one local shadow sample per frame")
	}
	metrics := Args{}
	frames := make([]any, len(samples))
	var values [len(series)][]float64
	var peak uint64
	var builds, refits, compactions, missed int
	for i := range samples {
		s, r := &samples[i], &rays[i]
		if !s.Supported || s.Sequence == 0 || s.Duration <= 0 || s.CPU.Record <= 0 || s.Count < 0 || s.Count > len(s.Passes) || (i > 0 && s.Sequence != samples[i-1].Sequence+1) {
			return nil, fmt.Errorf("missing or incomplete timing at frame %d", i+1)
		}
		if s.Dropped > 0 {
			for key := range budgets {
				if strings.HasPrefix(key, "ray") || strings.HasPrefix(key, "cameraPasses") {
					return nil, fmt.Errorf("dropped GPU passes at frame %d invalidate pass budgets", i+1)
				}
			}
		}
		c := s.CPU
		wall := c.Between + c.Fence + c.Acquire + c.Setup + c.Record + c.Submit + c.Present + c.Pacing
		d := [len(series)]time.Duration{c.Record, wall, s.Duration, c.Fence, c.Submit, c.Present}
		for _, pass := range s.Passes[:s.Count] {
			switch pass.Name {
			case "ray_build":
				d[6] += pass.Duration
			case "ray_effects":
				d[7] += pass.Duration
			case "ray_indirect":
				d[8] += pass.Duration
			case "camera passes":
				d[9] += pass.Duration
			}
		}
		frame := Args{"frame": i + 1, "sequence": s.Sequence, "rayTracing": RayFrame(*r), "droppedPasses": s.Dropped,
			"betweenMS": ms(c.Between), "acquireMS": ms(c.Acquire), "setupMS": ms(c.Setup), "pacingMS": ms(c.Pacing)}
		if local != nil {
			a := local[i]
			frame["localShadows"] = Args{
				"lights": a.Lights, "faces": a.Faces, "draws": a.Draws, "cached": a.Cached,
				"deferred": a.Deferred, "evictions": a.Evictions, "maxWaitFrames": a.MaxWaitFrames,
				"tileSize": a.TileSize, "atlasBytes": a.AtlasBytes, "budget": a.Budget,
			}
		}
		for j, v := range d {
			values[j] = append(values[j], ms(v))
			frame[series[j]+"MS"] = ms(v)
		}
		frames[i] = frame
		peak = max(peak, r.AccelerationBytes)
		builds += r.BLASBuilds
		refits += r.BLASRefits
		compactions += r.BLASCompactions
		if !r.Dispatched {
			missed++
		}
	}
	for j, name := range series {
		summarize(metrics, name, values[j])
	}
	metrics["accelerationBytes"], metrics["builds"], metrics["refits"], metrics["compactions"], metrics["missedDispatches"] = float64(peak), float64(builds), float64(refits), float64(compactions), float64(missed)
	violations := []string{}
	for k, v := range budgets {
		bound, _ := limit(v)
		if metrics[k].(float64) > bound {
			violations = append(violations, k)
		}
	}
	slices.Sort(violations)
	return Args{"samples": frames, "metrics": metrics, "budgets": budgets, "budgetPassed": len(violations) == 0, "violations": violations}, nil
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
