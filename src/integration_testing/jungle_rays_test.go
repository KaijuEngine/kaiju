//go:build debug && editor

package integration_testing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Replay two finished, unpaced traversal reports. Image comparisons against
// the pre-feature renderer belong in junglecheck. The medium run deliberately
// changes the lighting, so compare scene coverage and resource use here.
func TestJungleRayReports(t *testing.T) {
	off, medium := os.Getenv("KAIJU_JUNGLE_RASTER_RUN"), os.Getenv("KAIJU_JUNGLE_MEDIUM_RUN")
	if off == "" && medium == "" {
		t.Skip("set KAIJU_JUNGLE_RASTER_RUN and KAIJU_JUNGLE_MEDIUM_RUN to traversal directories")
	}
	read := func(dir string) *jungleWalkReport {
		t.Helper()
		if dir == "" {
			t.Fatal("both Jungle traversal directories are required")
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
	a, b := read(off), read(medium)
	if a.SceneSHA256 == "" || a.SceneSHA256 != b.SceneSHA256 || a.CameraSHA256 == "" || a.CameraSHA256 != b.CameraSHA256 ||
		a.Width != b.Width || a.Height != b.Height || a.GPUName != b.GPUName || a.DriverVersion != b.DriverVersion ||
		a.Validation != b.Validation || a.TemporalAA != b.TemporalAA || a.RenderThread != b.RenderThread || a.OcclusionMode != b.OcclusionMode {
		t.Fatal("mismatched benchmark settings")
	}
	var active, masked, empty int
	var effects, build float64
	for i := range a.Frames {
		x, y := &a.Frames[i], &b.Frames[i]
		if x.Pose != i || y.Pose != i || x.GPU.Pose != i || y.GPU.Pose != i || x.GPU.GPUMS <= 0 || y.GPU.GPUMS <= 0 {
			t.Fatalf("incomplete timing at %d", i)
		}
		if x.RayTracing != nil || x.GPU.RayBuildMS != 0 || x.GPU.RayEffectsMS != 0 {
			t.Fatalf("disabled pose %d used ray tracing", i)
		}
		s := y.RayTracing
		if s == nil {
			t.Fatalf("missing ray device at %d", i)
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
