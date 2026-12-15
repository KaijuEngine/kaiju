//go:build debug && editor

package integration_testing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/rendering"
)

// Compare every sample with the independent traversal log. A one-frame
// timestamp skew is easy to miss when comparing only means and peaks.
func TestJungleRenderDiagnostics(t *testing.T) {
	dir := os.Getenv("KAIJU_JUNGLE_DIAGNOSTICS_RUN")
	if dir == "" {
		t.Skip("set KAIJU_JUNGLE_DIAGNOSTICS_RUN to a traversal recorded with KAIJU_JUNGLE_DIAGNOSTICS=1")
	}
	run := readJungleRayRun(t, dir)
	data, err := os.ReadFile(filepath.Join(dir, "render-diagnostics.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Samples []struct {
			Frame, Sequence                                          int
			RecordMS, GPUMS, RayBuildMS, RayEffectsMS, RayIndirectMS float64
			RayTracing                                               *rendering.RayTracingStats
		}
		Metrics struct {
			RecordMaxMS, RecordP95MS              float64
			AccelerationBytes                     uint64
			Builds, Compactions, MissedDispatches int
		}
		BudgetPassed bool
	}
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if !report.BudgetPassed || len(report.Samples) != len(run.Frames) {
		t.Fatal("incomplete report")
	}
	var peak uint64
	var builds, copies, missed int
	var record []float64
	for i, f := range run.Frames {
		s, g := report.Samples[i], f.GPU
		if s.Frame != i+1 || s.Sequence <= 0 || s.Sequence != report.Samples[0].Sequence+i ||
			s.RecordMS != g.RecordMS || s.GPUMS != g.GPUMS || s.RayBuildMS != g.RayBuildMS ||
			s.RayEffectsMS != g.RayEffectsMS || s.RayIndirectMS != g.RayIndirectMS {
			t.Fatalf("incorrect timings for pose %d", i)
		}
		var r rendering.RayTracingStats
		if f.RayTracing != nil {
			r = *f.RayTracing
		}
		if s.RayTracing == nil || *s.RayTracing != r {
			t.Fatalf("pose %d diagnostics %+v, expected %+v", i, s.RayTracing, r)
		}
		peak = max(peak, r.AccelerationBytes)
		builds += r.BLASBuilds
		copies += r.BLASCompactions
		if !r.Dispatched {
			missed++
		}
		record = append(record, g.RecordMS)
	}
	slices.Sort(record)
	m := report.Metrics
	if m.RecordP95MS != record[136] || m.RecordMaxMS != record[143] || m.AccelerationBytes != peak ||
		m.Builds != builds || m.Compactions != copies || m.MissedDispatches != missed {
		t.Fatalf("incorrect totals or percentiles %+v", m)
	}
}
