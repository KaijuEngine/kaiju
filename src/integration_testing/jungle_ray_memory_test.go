//go:build debug && editor

package integration_testing

import (
	"os"
	"testing"
)

// Compare two warm-cache runs of the built-in Medium or Advanced traversal.
// Use junglecheck separately for images. Gate on memory and actual build work,
// since timestamps also include synchronization with other GPU work.
func TestJungleRayMemoryReports(t *testing.T) {
	base := os.Getenv("KAIJU_JUNGLE_MEMORY_BASELINE")
	run := os.Getenv("KAIJU_JUNGLE_MEMORY_RUN")
	if base == "" && run == "" {
		t.Skip("set KAIJU_JUNGLE_MEMORY_BASELINE and KAIJU_JUNGLE_MEMORY_RUN to traversal directories")
	}
	a, b := readJungleRayRun(t, base), readJungleRayRun(t, run)
	checkJungleRaySettings(t, a, b)
	if a.SourceSHA256 == "" || a.SourceSHA256 != b.SourceSHA256 || a.Lighting != b.Lighting ||
		a.ShadowMode != b.ShadowMode || a.ClusteredLighting != b.ClusteredLighting || a.Warmup != b.Warmup ||
		a.GoVersion != b.GoVersion || a.GOMAXPROCS != b.GOMAXPROCS || a.PoolMiB != b.PoolMiB || a.UploadMiB != b.UploadMiB ||
		a.GrassShadowLOD != b.GrassShadowLOD || a.ReceiverCulling != b.ReceiverCulling || a.PipelineStatistics != b.PipelineStatistics {
		t.Fatal("incompatible traversal settings")
	}
	const (
		mib     = 1 << 20
		aerial  = 96
		revisit = 136
		tail    = (aerial + revisit) / 2
	)
	for k, report := range [2]*jungleWalkReport{a, b} {
		if len(report.Legs) != 5 || report.Legs[3].Name != "aerial" || report.Legs[3].Start != aerial ||
			report.Legs[3].End != revisit || report.Legs[4].Name != "return" || report.Legs[4].Start != revisit {
			t.Fatal("expected the built-in aerial cut and return")
		}
		var peak, warm, pending, tailBytes, tailWarm uint64
		var builds, copies, peakPose int
		var buildMS, peakMS float64
		for i := range report.Frames {
			f := &report.Frames[i]
			s := f.RayTracing
			if s == nil || f.Pose != i || f.GPU.Pose != i || f.GPU.GPUMS <= 0 || f.WallMS <= 0 ||
				s.BLASBuilds < 0 || s.WarmHits < 0 || s.BLASBuilds+s.WarmHits > s.BLASCount ||
				s.WarmBytes > s.AccelerationBytes || s.CompactionBytes > s.AccelerationBytes-s.WarmBytes || s.BLASCompactions < 0 ||
				s.AccelerationBytes == 0 || s.BLASBuilds > 0 && f.GPU.RayBuildMS <= 0 {
				t.Fatalf("run %d pose %d: missing timing or invalid acceleration stats %+v", k, i, s)
			}
			if s.BLASCompactions > 0 && (s.BLASCompactions > 12 || s.BLASBuilds+s.BLASRefits > 0 || s.CompactionBytes == 0) {
				t.Fatalf("run %d pose %d: unbounded or unaccounted copy work %+v", k, i, s)
			}
			peak = max(peak, s.AccelerationBytes)
			warm = max(warm, s.WarmBytes)
			pending = max(pending, s.CompactionBytes)
			builds += s.BLASBuilds
			copies += s.BLASCompactions
			buildMS += f.GPU.RayBuildMS
			if f.GPU.RayBuildMS > peakMS {
				peakMS, peakPose = f.GPU.RayBuildMS, i
			}
			if i >= aerial && i < revisit {
				if s.Instances != 0 || s.BLASCount != 0 || s.Dispatched || f.GPU.RayEffectsMS != 0 || f.GPU.RayIndirectMS != 0 {
					t.Fatalf("run %d pose %d: expected no nearby geometry or shading", k, i)
				}
				// Copies can span frames. Report the tail including old backing
				// storage and compare the last aerial pose after retirement.
				if i >= tail {
					tailBytes += s.AccelerationBytes
					tailWarm += s.WarmBytes
				}
				continue
			}
			if !s.Dispatched || !s.DirectionalShadows || !s.AmbientOcclusion || !s.Denoised ||
				s.BLASCount <= 0 || s.Instances <= 0 || s.MaskedInstances <= 0 || s.MaskedInstances > s.Instances ||
				f.GPU.RayEffectsMS <= 0 || s.Reflections != s.GlobalIllumination || s.Reflections != (f.GPU.RayIndirectMS > 0) {
				t.Fatalf("run %d pose %d: incomplete ray coverage %+v", k, i, s)
			}
			if i >= revisit && (s.BLASBuilds != 0 || s.BLASCount != report.Frames[0].RayTracing.BLASCount ||
				i == revisit && s.WarmHits != s.BLASCount) {
				t.Fatalf("run %d pose %d: expected full warm return without rebuilds, got %+v", k, i, s)
			}
		}
		last := report.Frames[revisit-1].RayTracing
		if k == 1 && (copies == 0 || last.CompactionBytes != 0 || last.AccelerationBytes != last.WarmBytes) {
			t.Fatalf("expected only the idle cache after compaction, got %d copies, %+v", copies, last)
		}
		t.Logf("run %d: %d builds, %d compactions, %.3f ms total, peak %.3f ms at pose %d, peak storage %.2f MiB (peak warm %.2f, peak pending %.2f)",
			k, builds, copies, buildMS, peakMS, peakPose, float64(peak)/mib, float64(warm)/mib, float64(pending)/mib)
		t.Logf("run %d: mean poses %d–%d %.2f MiB (warm %.2f), pose %d %.2f MiB (warm %.2f, pending %.2f)",
			k, tail, revisit-1, float64(tailBytes)/mib/(revisit-tail), float64(tailWarm)/mib/(revisit-tail),
			revisit-1, float64(last.AccelerationBytes)/mib, float64(last.WarmBytes)/mib, float64(last.CompactionBytes)/mib)
	}
	before, after := a.Frames[revisit-1].RayTracing, b.Frames[revisit-1].RayTracing
	if after.WarmBytes == 0 || after.WarmBytes >= before.WarmBytes || after.AccelerationBytes >= before.AccelerationBytes {
		t.Fatalf("pose %d: expected smaller idle and total storage, warm %d -> %d, total %d -> %d",
			revisit-1, before.WarmBytes, after.WarmBytes, before.AccelerationBytes, after.AccelerationBytes)
	}
	for i := range a.Frames {
		x, y := a.Frames[i].RayTracing, b.Frames[i].RayTracing
		if y.BLASBuilds > x.BLASBuilds || y.BLASRefits > x.BLASRefits {
			t.Fatalf("pose %d: BLAS builds %d -> %d, refits %d -> %d", i, x.BLASBuilds, y.BLASBuilds, x.BLASRefits, y.BLASRefits)
		}
		if x.Instances != y.Instances || x.BLASCount != y.BLASCount || x.AnimatedInstances != y.AnimatedInstances ||
			x.MaskedInstances != y.MaskedInstances || x.Materials != y.Materials || x.Dispatched != y.Dispatched ||
			x.ContactShadows != y.ContactShadows || x.AmbientOcclusion != y.AmbientOcclusion || x.Denoised != y.Denoised ||
			x.DirectionalShadows != y.DirectionalShadows || x.LocalShadows != y.LocalShadows || x.LocalLights != y.LocalLights ||
			x.Reflections != y.Reflections || x.GlobalIllumination != y.GlobalIllumination || x.DedicatedPipeline != y.DedicatedPipeline {
			t.Fatalf("pose %d: lighting or geometry changed, %+v vs %+v", i, x, y)
		}
	}
	for _, i := range []int{32, 72, revisit} {
		x, y := a.Frames[i], b.Frames[i]
		t.Logf("pose %d: %d warm hits, build %.3f -> %.3f ms, GPU %.3f -> %.3f ms, wall %.3f -> %.3f ms",
			i, y.RayTracing.WarmHits, x.GPU.RayBuildMS, y.GPU.RayBuildMS, x.GPU.GPUMS, y.GPU.GPUMS, x.WallMS, y.WallMS)
	}
}
