//go:build debug && editor

package integration_testing

import (
	"os"
	"slices"
	"testing"
)

// Compare the same preset and backend against a build with idle compaction
// already enabled. For the disabled control use two raster-only traversals.
// Report timings for repeated comparisons, but gate on work and retention
// because a single scheduling delay can dominate the maximum recording time.
func TestJungleRayRecordingReports(t *testing.T) {
	base := os.Getenv("KAIJU_JUNGLE_RECORD_BASELINE")
	run := os.Getenv("KAIJU_JUNGLE_RECORD_RUN")
	if base == "" && run == "" {
		t.Skip("set KAIJU_JUNGLE_RECORD_BASELINE and KAIJU_JUNGLE_RECORD_RUN to traversal directories")
	}
	a, b := readJungleRayRun(t, base), readJungleRayRun(t, run)
	checkJungleRaySettings(t, a, b)
	if a.SourceSHA256 == "" || a.SourceSHA256 != b.SourceSHA256 || a.Lighting != b.Lighting ||
		a.ShadowMode != b.ShadowMode || a.ClusteredLighting != b.ClusteredLighting || a.Warmup != b.Warmup ||
		a.GoVersion != b.GoVersion || a.GOMAXPROCS != b.GOMAXPROCS || a.PoolMiB != b.PoolMiB || a.UploadMiB != b.UploadMiB ||
		a.GrassShadowLOD != b.GrassShadowLOD || a.ReceiverCulling != b.ReceiverCulling || a.PipelineStatistics != b.PipelineStatistics ||
		a.Ranges != b.Ranges || a.SplitInstances != b.SplitInstances || a.PageSize != b.PageSize || a.PlacementUploadBudgetBytes != b.PlacementUploadBudgetBytes {
		t.Fatal("incompatible traversal settings")
	}

	const aerial, tail, revisit = 96, 116, 136
	enabled := a.Frames[0].RayTracing != nil
	var tailBytes [2]uint64
	for k, r := range [2]*jungleWalkReport{a, b} {
		names := [...]string{"turn", "canopy", "foliage", "aerial", "return"}
		cuts := [...]int{0, 32, 72, aerial, revisit, 144}
		if len(r.Legs) != len(names) {
			t.Fatal("expected the built-in traversal")
		}
		for j, leg := range r.Legs {
			if leg.Name != names[j] || leg.Start != cuts[j] || leg.End != cuts[j+1] {
				t.Fatalf("run %d: unexpected %s leg", k, names[j])
			}
		}
		var peak uint64
		var copies, builds int
		for i := range r.Frames {
			f := &r.Frames[i]
			g, s := &f.GPU, f.RayTracing
			if f.Pose != i || g.Pose != i || g.RecordMS <= 0 || g.GPUMS <= 0 || f.WallMS <= 0 {
				t.Fatalf("run %d pose %d: incomplete timing", k, i)
			}
			if !enabled {
				if s != nil || g.RayBuildMS != 0 || g.RayEffectsMS != 0 || g.RayIndirectMS != 0 {
					t.Fatalf("run %d pose %d: ray work on disabled path", k, i)
				}
				continue
			}
			if s == nil || s.AccelerationBytes == 0 || s.WarmBytes > s.AccelerationBytes ||
				s.CompactionBytes > s.AccelerationBytes-s.WarmBytes ||
				s.RetirementBytes > s.AccelerationBytes-s.WarmBytes-s.CompactionBytes || s.BLASCompactions < 0 ||
				s.BLASBuilds < 0 || s.BLASRefits < 0 || s.WarmHits < 0 || s.BLASBuilds+s.WarmHits > s.BLASCount ||
				(s.BLASBuilds+s.BLASRefits > 0 && (g.RayBuildMS <= 0 || s.BLASCompactions > 0)) {
				t.Fatalf("run %d pose %d: invalid acceleration stats %+v", k, i, s)
			}
			peak = max(peak, s.AccelerationBytes)
			copies += s.BLASCompactions
			builds += s.BLASBuilds
			if i >= aerial && i < revisit {
				if s.Instances != 0 || s.BLASCount != 0 || s.Dispatched || g.RayEffectsMS != 0 || g.RayIndirectMS != 0 {
					t.Fatalf("run %d pose %d: unexpected aerial work %+v", k, i, s)
				}
				if i >= tail {
					tailBytes[k] += s.AccelerationBytes
				}
			} else if !s.Dispatched || !s.DirectionalShadows || !s.AmbientOcclusion || !s.Denoised || s.BLASCount <= 0 ||
				s.MaskedInstances <= 0 || s.MaskedInstances > s.Instances || g.RayEffectsMS <= 0 ||
				s.Reflections != s.GlobalIllumination || s.Reflections != (g.RayIndirectMS > 0) {
				t.Fatalf("run %d pose %d: incomplete ray coverage %+v", k, i, s)
			}
			if i >= revisit && (s.BLASBuilds != 0 || s.BLASCount != r.Frames[0].RayTracing.BLASCount ||
				i == revisit && s.WarmHits != s.BLASCount) {
				t.Fatalf("run %d pose %d: incomplete warm return %+v", k, i, s)
			}
		}
		logJungleRecording(t, k, r.Frames[aerial:revisit])
		if enabled {
			last := r.Frames[revisit-1].RayTracing
			if copies == 0 || last.CompactionBytes != 0 || last.RetirementBytes != 0 || last.WarmBytes != last.AccelerationBytes {
				t.Fatalf("run %d: expected only compacted idle geometry at pose %d, got %+v", k, revisit-1, last)
			}
			const mib = 1 << 20
			t.Logf("run %d: %d builds, %d copies, peak %.2f MiB, mean poses %d–%d %.2f MiB, final idle %.2f MiB",
				k, builds, copies, float64(peak)/mib, tail, revisit-1, float64(tailBytes[k])/mib/(revisit-tail), float64(last.WarmBytes)/mib)
		}
	}
	if enabled {
		before, after := a.Frames[revisit-1].RayTracing, b.Frames[revisit-1].RayTracing
		if tailBytes[1] > tailBytes[0] || after.WarmBytes > before.WarmBytes {
			t.Fatalf("idle memory increased across poses %d–%d", tail, revisit-1)
		}
		for i := range a.Frames {
			x, y := a.Frames[i].RayTracing, b.Frames[i].RayTracing
			if y.BLASBuilds > x.BLASBuilds || y.BLASRefits > x.BLASRefits || y.WarmHits < x.WarmHits ||
				x.Instances != y.Instances || x.BLASCount != y.BLASCount || x.AnimatedInstances != y.AnimatedInstances ||
				x.MaskedInstances != y.MaskedInstances || x.Materials != y.Materials || x.MaterialBytes != y.MaterialBytes ||
				x.ContactShadows != y.ContactShadows || x.DirectionalShadows != y.DirectionalShadows ||
				x.LocalShadows != y.LocalShadows || x.LocalLights != y.LocalLights || x.Reflections != y.Reflections ||
				x.GlobalIllumination != y.GlobalIllumination || x.DedicatedPipeline != y.DedicatedPipeline {
				t.Fatalf("pose %d: changed lighting, geometry or cache reuse, %+v vs %+v", i, x, y)
			}
		}
	}
	for _, leg := range a.Legs[1:] {
		x, y := &a.Frames[leg.Start], &b.Frames[leg.Start]
		t.Logf("%s pose %d: record %.3f -> %.3f ms, wall %.3f -> %.3f ms, build %.3f -> %.3f ms, GPU %.3f -> %.3f ms",
			leg.Name, leg.Start, x.GPU.RecordMS, y.GPU.RecordMS, x.WallMS, y.WallMS, x.GPU.RayBuildMS, y.GPU.RayBuildMS, x.GPU.GPUMS, y.GPU.GPUMS)
	}
}

func logJungleRecording(t *testing.T, run int, frames []jungleTraversalFrame) {
	n := len(frames)
	record, wall := make([]float64, n), make([]float64, n)
	var peakRecord, peakWall int
	var sum float64
	for i := range frames {
		record[i], wall[i] = frames[i].GPU.RecordMS, frames[i].WallMS
		sum += record[i]
		if record[i] > record[peakRecord] {
			peakRecord = i
		}
		if wall[i] > wall[peakWall] {
			peakWall = i
		}
	}
	slices.Sort(record)
	slices.Sort(wall)
	p50, p95 := (n-1)/2, (95*n-1)/100
	t.Logf("run %d aerial CPU record: mean %.3f ms, p50 %.3f ms, p95 %.3f ms, peak %.3f ms at pose %d",
		run, sum/float64(n), record[p50], record[p95], record[n-1], frames[peakRecord].Pose)
	t.Logf("run %d aerial wall: p50 %.3f ms, p95 %.3f ms, peak %.3f ms at pose %d",
		run, wall[p50], wall[p95], wall[n-1], frames[peakWall].Pose)
}
