//go:build debug && editor

package integration_testing

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Compare the same preset and backend against a build with idle compaction
// already enabled. For the disabled control use two raster-only traversals.
// Timings are diagnostic by default. Set KAIJU_JUNGLE_RECORD_TARGET_MS
// for an exclusive upper bound on the candidate's entire aerial leg.
func TestJungleRayRecordingReports(t *testing.T) {
	base := os.Getenv("KAIJU_JUNGLE_RECORD_BASELINE")
	run := os.Getenv("KAIJU_JUNGLE_RECORD_RUN")
	if base == "" && run == "" {
		t.Skip("set KAIJU_JUNGLE_RECORD_BASELINE and KAIJU_JUNGLE_RECORD_RUN to traversal directories")
	}
	var target float64
	if value := os.Getenv("KAIJU_JUNGLE_RECORD_TARGET_MS"); value != "" {
		var err error
		target, err = strconv.ParseFloat(value, 64)
		if err != nil || !(target > 0) || matrix.IsInf(target, 0) {
			t.Fatal("KAIJU_JUNGLE_RECORD_TARGET_MS must be a positive finite number")
		}
	}
	checkJungleRecording(t, readJungleRayRun(t, base), readJungleRayRun(t, run), target)
}

// KAIJU_JUNGLE_RECORD_SERIES is a native path list containing one control
// followed by at least two launches of the same candidate. No launch or
// individual frame may be hidden by averaging or taking the median.
func TestJungleRayRecordingSeries(t *testing.T) {
	dirs := filepath.SplitList(os.Getenv("KAIJU_JUNGLE_RECORD_SERIES"))
	if len(dirs) == 0 {
		t.Skip("set KAIJU_JUNGLE_RECORD_SERIES to the control and candidate traversal directories")
	}
	if len(dirs) < 3 {
		t.Fatal("expected a control and at least two independent candidate launches")
	}
	control := readJungleRayRun(t, dirs[0])
	// Reject duplicate reports even if they were copied to separate paths.
	timings := func(r *jungleWalkReport) (record [144]float64) {
		for i := range r.Frames {
			record[i] = r.Frames[i].GPU.RecordMS
		}
		return record
	}
	seen := map[[144]float64]string{timings(control): dirs[0]}
	for _, dir := range dirs[1:] {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			run := readJungleRayRun(t, dir)
			record := timings(run)
			if other, ok := seen[record]; ok {
				t.Fatalf("repeated recording timings in %q and %q", dir, other)
			}
			seen[record] = dir
			checkJungleRecording(t, control, run, 6)
		})
	}
}

func checkJungleRecording(t *testing.T, a, b *jungleWalkReport, target float64) {
	t.Helper()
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
		frames := r.Frames[aerial:revisit]
		logJungleRecording(t, k, r.Frames[aerial-1].RayTracing, frames)
		if k == 1 && target > 0 {
			for _, i := range jungleRecordingOverruns(frames, target) {
				f := &frames[i]
				t.Errorf("candidate pose %d recorded in %g ms, expected under %g ms (fence %.3f, submit %.3f, GPU %.3f, wall %.3f)",
					f.Pose, f.GPU.RecordMS, target, f.GPU.FenceMS, f.GPU.SubmitMS, f.GPU.GPUMS, f.WallMS)
				if s := f.RayTracing; s != nil {
					t.Logf("pose %d: %d copies, %d pending copy bytes, %d retirement bytes, %d acceleration bytes",
						f.Pose, s.BLASCompactions, s.CompactionBytes, s.RetirementBytes, s.AccelerationBytes)
				}
			}
		}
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

// Retirement starts after presentation, so include the frame immediately
// following any copy or pending release. Keep this subset diagnostic only.
func jungleMaintenancePeak(previous *rendering.RayTracingStats, frames []jungleTraversalFrame) *jungleTraversalFrame {
	active := func(s *rendering.RayTracingStats) bool {
		return s != nil && (s.BLASCompactions > 0 || s.CompactionBytes != 0 || s.RetirementBytes != 0)
	}
	var peak *jungleTraversalFrame
	for i := range frames {
		f := &frames[i]
		if (active(previous) || active(f.RayTracing)) && (peak == nil || f.GPU.RecordMS > peak.GPU.RecordMS) {
			peak = f
		}
		previous = f.RayTracing
	}
	return peak
}

func jungleRecordingOverruns(frames []jungleTraversalFrame, target float64) []int {
	var over []int
	for i := range frames {
		if frames[i].GPU.RecordMS >= target {
			over = append(over, i)
		}
	}
	return over
}

func logJungleRecording(t *testing.T, run int, previous *rendering.RayTracingStats, frames []jungleTraversalFrame) {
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
	logPeak := func(label string, f *jungleTraversalFrame) {
		g := &f.GPU
		t.Logf("run %d %s pose %d: record %.4f ms, fence %.3f, setup %.3f, submit %.3f, present %.3f, GPU %.3f, wall %.3f",
			run, label, f.Pose, g.RecordMS, g.FenceMS, g.SetupMS, g.SubmitMS, g.PresentMS, g.GPUMS, f.WallMS)
	}
	logPeak("recording peak", &frames[peakRecord])
	if peakWall != peakRecord {
		logPeak("wall peak", &frames[peakWall])
	}
	if peak := jungleMaintenancePeak(previous, frames); peak != nil {
		logPeak("maintenance or following frame recording peak", peak)
	}
}

func TestJungleRecordingOverruns(t *testing.T) {
	var frames [40]jungleTraversalFrame
	for i := range frames {
		frames[i].GPU.RecordMS = 5.999999
	}
	if over := jungleRecordingOverruns(frames[:], 6); len(over) != 0 {
		t.Fatal("rounded a passing time up to the limit", over)
	}
	frames[0].GPU.RecordMS = 6
	frames[4].GPU.RecordMS = 6.000001
	frames[39].GPU.RecordMS = 6.5
	if over := jungleRecordingOverruns(frames[:], 6); !slices.Equal(over, []int{0, 4, 39}) {
		t.Fatal("expected every overrun including the cut, equality and the final idle pose", over)
	}
}

func TestJungleMaintenancePeak(t *testing.T) {
	var frames [4]jungleTraversalFrame
	for i := range frames {
		frames[i].GPU.RecordMS = float64(i + 1)
	}
	if jungleMaintenancePeak(nil, frames[:]) != nil {
		t.Fatal("disabled frames reported maintenance")
	}
	last := &rendering.RayTracingStats{RetirementBytes: 1024}
	if jungleMaintenancePeak(last, frames[:]) != &frames[0] {
		t.Fatal("lost the first frame after a release at the end of the preceding leg")
	}
	for _, stats := range []rendering.RayTracingStats{{BLASCompactions: 1}, {CompactionBytes: 512}, *last} {
		frames[1].RayTracing = &stats
		if jungleMaintenancePeak(nil, frames[:2]) != &frames[1] || jungleMaintenancePeak(nil, frames[:]) != &frames[2] {
			t.Fatalf("expected the active frame and exactly one following frame for %+v", stats)
		}
	}
}
