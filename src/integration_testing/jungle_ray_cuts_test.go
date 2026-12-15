//go:build debug && editor

package integration_testing

import (
	"os"
	"testing"
)

// Compare two unpaced Advanced runs on the built-in Jungle route. Run
// junglecheck on the same pair for pixel comparisons. Gate on actual builds
// and cache reuse, since GPU timestamps also include synchronization.
func TestJungleRayCutReports(t *testing.T) {
	base, run := os.Getenv("KAIJU_JUNGLE_CUT_BASELINE"), os.Getenv("KAIJU_JUNGLE_CUT_RUN")
	if base == "" && run == "" {
		t.Skip("set KAIJU_JUNGLE_CUT_BASELINE and KAIJU_JUNGLE_CUT_RUN to traversal directories")
	}
	a, b := readJungleRayRun(t, base), readJungleRayRun(t, run)
	checkJungleRaySettings(t, a, b)
	if a.SourceSHA256 == "" || a.SourceSHA256 != b.SourceSHA256 || a.Lighting != b.Lighting ||
		a.ShadowMode != b.ShadowMode || a.ClusteredLighting != b.ClusteredLighting || a.Warmup != b.Warmup ||
		a.GoVersion != b.GoVersion || a.GOMAXPROCS != b.GOMAXPROCS || a.PoolMiB != b.PoolMiB || a.UploadMiB != b.UploadMiB {
		t.Fatal("incompatible traversal settings")
	}
	legs := [...]string{"turn", "canopy", "foliage", "aerial", "return"}
	if len(a.Legs) != len(legs) || len(b.Legs) != len(legs) {
		t.Fatal("expected the built-in traversal")
	}
	next := 0
	for i, name := range legs {
		x, y := a.Legs[i], b.Legs[i]
		if x.Name != name || y.Name != name || x.Start != next || x.End <= next || x.End > len(a.Frames) ||
			x.Start != y.Start || x.End != y.End {
			t.Fatalf("invalid or mismatched %s leg", name)
		}
		next = x.End
	}
	if next != len(a.Frames) {
		t.Fatal("missing camera poses")
	}
	aerial, revisit := a.Legs[3].Start, a.Legs[4].Start
	var builds, peakPose [2]int
	var peakMS [2]float64
	var warmBytes uint64
	pixels := uint64(a.Width * a.Height)
	for i := range a.Frames {
		for k, report := range [2]*jungleWalkReport{a, b} {
			f := report.Frames[i]
			s := f.RayTracing
			if f.Pose != i || f.GPU.Pose != i || f.GPU.GPUMS <= 0 || f.WallMS <= 0 || s == nil ||
				s.BLASBuilds < 0 || s.WarmHits < 0 || s.BLASBuilds+s.WarmHits > s.BLASCount || s.WarmBytes > s.AccelerationBytes ||
				s.BLASBuilds > 0 && f.GPU.RayBuildMS <= 0 {
				t.Fatalf("run %d pose %d: incomplete timing or invalid BLAS data", k, i)
			}
			builds[k] += s.BLASBuilds
			if f.GPU.RayBuildMS > peakMS[k] {
				peakMS[k], peakPose[k] = f.GPU.RayBuildMS, i
			}
			if i >= aerial && i < revisit {
				if s.Instances != 0 || s.BLASCount != 0 || s.Dispatched || s.Materials != 0 || f.GPU.RayEffectsMS != 0 || f.GPU.RayIndirectMS != 0 {
					t.Fatalf("run %d aerial pose %d: unexpected work %+v", k, i, s)
				}
				if k == 1 {
					warmBytes = max(warmBytes, s.WarmBytes)
				}
				continue
			}
			if !s.Dispatched || !s.DirectionalShadows || !s.AmbientOcclusion || !s.Reflections || !s.GlobalIllumination ||
				!s.Denoised || s.DedicatedPipeline != a.Frames[0].RayTracing.DedicatedPipeline || s.HistoryBytes != pixels*20 ||
				s.IndirectHistoryBytes != pixels*20 || s.OutputBytes != pixels*8 || s.IndirectOutputBytes != pixels*8 ||
				f.GPU.RayEffectsMS <= 0 || f.GPU.RayIndirectMS <= 0 || s.BLASCount <= 0 || s.AccelerationBytes == 0 ||
				s.MaskedInstances <= 0 || s.MaskedInstances > s.Instances || s.MaskBytes <= 4 || s.Materials <= 0 || s.MaterialBytes == 0 {
				t.Fatalf("run %d pose %d: missing Advanced coverage %+v", k, i, s)
			}
		}
		x, y := a.Frames[i].RayTracing, b.Frames[i].RayTracing
		if x.Instances != y.Instances || x.BLASCount != y.BLASCount || x.MaskedInstances != y.MaskedInstances ||
			x.MaskBytes != y.MaskBytes || x.Materials != y.Materials || x.MaterialBytes != y.MaterialBytes {
			t.Fatalf("pose %d changed scene coverage: %+v vs %+v", i, x, y)
		}
		// Do not trade the return spike for a rebuild elsewhere in the walk.
		if y.BLASBuilds > x.BLASBuilds {
			t.Fatalf("pose %d BLAS builds increased from %d to %d", i, x.BLASBuilds, y.BLASBuilds)
		}
	}
	for _, leg := range a.Legs[1:] {
		x, y := a.Frames[leg.Start], b.Frames[leg.Start]
		t.Logf("%s pose %d: %d -> %d BLAS builds, %d warm hits, build %.3f -> %.3f ms, GPU %.3f -> %.3f ms, wall %.3f -> %.3f ms",
			leg.Name, leg.Start, x.RayTracing.BLASBuilds, y.RayTracing.BLASBuilds, y.RayTracing.WarmHits,
			x.GPU.RayBuildMS, y.GPU.RayBuildMS, x.GPU.GPUMS, y.GPU.GPUMS, x.WallMS, y.WallMS)
	}
	t.Logf("total builds %d -> %d, peak build %.3f ms at %d -> %.3f ms at %d, peak idle BLAS %d bytes",
		builds[0], builds[1], peakMS[0], peakPose[0], peakMS[1], peakPose[1], warmBytes)
	x, y := a.Frames[revisit].RayTracing, b.Frames[revisit].RayTracing
	if x.BLASBuilds != x.BLASCount || x.BLASCount != a.Frames[0].RayTracing.BLASCount {
		t.Fatal("baseline must rebuild the entire opening view after the aerial leg")
	}
	if warmBytes == 0 || y.WarmHits+y.BLASBuilds != y.BLASCount || y.WarmHits*2 < y.BLASCount {
		t.Fatalf("expected at least half the opening BLAS to survive the aerial leg, got %+v", y)
	}
}
