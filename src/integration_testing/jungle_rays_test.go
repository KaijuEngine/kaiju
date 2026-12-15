//go:build debug && editor

package integration_testing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func readJungleRayRun(t *testing.T, dir string) *jungleWalkReport {
	t.Helper()
	if dir == "" {
		t.Fatal("missing Jungle traversal directory")
	}
	data, err := os.ReadFile(filepath.Join(dir, "traversal-report.json"))
	if err != nil {
		t.Fatal(err)
	}
	r := new(jungleWalkReport)
	if err = json.Unmarshal(data, r); err != nil {
		t.Fatal(err)
	}
	if !r.Complete || len(r.Frames) != 144 || len(r.Checks) != 5 || len(r.MovingPoses) != 0 || r.ReturnImage == nil || r.ReturnImage.failed() || r.PacingBudgetMS != 0 {
		t.Fatalf("%s: expected a complete unpaced traversal with a recovered opening image", dir)
	}
	if r.Idle == nil || r.Idle.Frames != 360 || r.Idle.TotalMallocs != 0 || r.Idle.TotalBytes != 0 || r.Idle.GCs != 0 {
		t.Fatalf("%s: expected zero idle allocations and collections, got %+v", dir, r.Idle)
	}
	return r
}

func checkJungleRaySettings(t *testing.T, a, b *jungleWalkReport) {
	t.Helper()
	if a.SceneSHA256 == "" || a.SceneSHA256 != b.SceneSHA256 || a.CameraSHA256 == "" || a.CameraSHA256 != b.CameraSHA256 ||
		a.Width != b.Width || a.Height != b.Height || a.GPUName != b.GPUName || a.DriverVersion != b.DriverVersion ||
		a.Validation != b.Validation || a.TemporalAA != b.TemporalAA || a.RenderThread != b.RenderThread || a.OcclusionMode != b.OcclusionMode {
		t.Fatal("mismatched benchmark settings")
	}
}

// Replay two finished, unpaced traversal reports. Image comparisons against
// the pre-feature renderer belong in junglecheck. The medium run deliberately
// changes the lighting, so compare scene coverage and resource use here.
func TestJungleRayReports(t *testing.T) {
	off, medium := os.Getenv("KAIJU_JUNGLE_RASTER_RUN"), os.Getenv("KAIJU_JUNGLE_MEDIUM_RUN")
	if off == "" && medium == "" {
		t.Skip("set KAIJU_JUNGLE_RASTER_RUN and KAIJU_JUNGLE_MEDIUM_RUN to traversal directories")
	}
	a, b := readJungleRayRun(t, off), readJungleRayRun(t, medium)
	checkJungleRaySettings(t, a, b)
	var active, masked, empty int
	var effects, build float64
	for i := range a.Frames {
		x, y := &a.Frames[i], &b.Frames[i]
		if x.Pose != i || y.Pose != i || x.GPU.Pose != i || y.GPU.Pose != i || x.GPU.GPUMS <= 0 || y.GPU.GPUMS <= 0 {
			t.Fatalf("incomplete timing at %d", i)
		}
		if x.RayTracing != nil || x.GPU.RayBuildMS != 0 || x.GPU.RayEffectsMS != 0 || x.GPU.RayIndirectMS != 0 {
			t.Fatalf("disabled pose %d used ray tracing", i)
		}
		s := y.RayTracing
		if s == nil {
			t.Fatalf("missing ray device at %d", i)
		}
		if s.Reflections || s.GlobalIllumination || s.DedicatedPipeline || s.Materials != 0 || s.MaterialBytes != 0 ||
			s.IndirectHistoryBytes != 0 || s.IndirectOutputBytes != 0 || y.GPU.RayIndirectMS != 0 {
			t.Fatalf("medium unexpectedly used indirect lighting at %d", i)
		}
		if s.Instances == 0 {
			empty++
			if s.Dispatched || y.GPU.RayEffectsMS != 0 {
				t.Fatalf("empty scene dispatched at %d", i)
			}
			continue
		}
		if !s.Dispatched || !s.DirectionalShadows || s.ContactShadows || !s.AmbientOcclusion || !s.Denoised ||
			s.HistoryBytes != uint64(b.Width*b.Height*20) || s.OutputBytes != uint64(b.Width*b.Height*8) ||
			s.AccelerationBytes == 0 || s.BLASCount == 0 || s.MaskedInstances > s.Instances || y.GPU.RayEffectsMS <= 0 {
			t.Fatalf("unexpected medium pose %d: %+v", i, s)
		}
		if s.MaskedInstances > 0 {
			if s.MaskBytes <= 4 {
				t.Fatalf("missing foliage data at %d", i)
			}
			masked++
		}
		active++
		effects += y.GPU.RayEffectsMS
		build += y.GPU.RayBuildMS
	}
	if masked == 0 || empty == 0 || !b.Frames[0].RayTracing.Dispatched || !b.Frames[143].RayTracing.Dispatched {
		t.Fatalf("expected a masked scene, an empty aerial leg and recovery, got %d active, %d masked, %d empty", active, masked, empty)
	}
	t.Logf("%d active, %d masked, %d empty, active mean %.3f ms build and %.3f ms shading", active, masked, empty, build/float64(active), effects/float64(active))
}

// Both reports must use the advanced preset. A fallback to compute in the
// dedicated run is useful in games but would invalidate this comparison.
func TestJungleAdvancedReports(t *testing.T) {
	query := os.Getenv("KAIJU_JUNGLE_QUERY_RUN")
	pipeline := os.Getenv("KAIJU_JUNGLE_PIPELINE_RUN")
	if query == "" && pipeline == "" {
		t.Skip("set KAIJU_JUNGLE_QUERY_RUN and KAIJU_JUNGLE_PIPELINE_RUN to traversal directories")
	}
	a, b := readJungleRayRun(t, query), readJungleRayRun(t, pipeline)
	checkJungleRaySettings(t, a, b)
	pixels := uint64(a.Width * a.Height)
	var active, empty, masked int
	var ms [2]float64
	for i := range a.Frames {
		for backend, report := range [2]*jungleWalkReport{a, b} {
			f := &report.Frames[i]
			s := f.RayTracing
			if f.Pose != i || f.GPU.Pose != i || f.GPU.GPUMS <= 0 || s == nil {
				t.Fatalf("incomplete pose %d on backend %d", i, backend)
			}
			if s.Instances == 0 {
				if s.Dispatched || s.Materials != 0 || s.DedicatedPipeline || f.GPU.RayIndirectMS != 0 || f.GPU.RayEffectsMS != 0 {
					t.Fatalf("empty scene dispatched at pose %d on backend %d", i, backend)
				}
				continue
			}
			if !s.Dispatched || !s.Reflections || !s.GlobalIllumination || s.DedicatedPipeline != (backend == 1) ||
				!s.DirectionalShadows || !s.AmbientOcclusion || !s.Denoised || f.GPU.RayIndirectMS <= 0 || f.GPU.RayEffectsMS <= 0 ||
				s.IndirectHistoryBytes != pixels*20 || s.IndirectOutputBytes != pixels*8 || s.HistoryBytes != pixels*20 ||
				s.Materials <= 0 || s.Materials > s.Instances || s.MaterialBytes == 0 || s.AccelerationBytes == 0 {
				t.Fatalf("advanced pose %d backend %d: %+v", i, backend, s)
			}
			ms[backend] += f.GPU.RayIndirectMS
		}
		x, y := a.Frames[i].RayTracing, b.Frames[i].RayTracing
		if x.Instances != y.Instances || x.MaskedInstances != y.MaskedInstances || x.Materials != y.Materials || x.MaterialBytes != y.MaterialBytes {
			t.Fatalf("material or scene coverage differed at pose %d: %+v, %+v", i, x, y)
		}
		if x.Dispatched {
			active++
			if x.MaskedInstances > 0 {
				masked++
			}
		} else {
			empty++
		}
	}
	if masked == 0 || empty == 0 || !a.Frames[0].RayTracing.Dispatched || !a.Frames[143].RayTracing.Dispatched {
		t.Fatal("expected foliage, aerial fallback and recovery")
	}
	t.Logf("%d active, %d masked, %d empty, mean indirect %.3f ms queries, %.3f ms dedicated", active, masked, empty, ms[0]/float64(active), ms[1]/float64(active))
}
