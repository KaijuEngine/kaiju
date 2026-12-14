//go:build debug && editor

package integration_testing

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

func TestJungleOpaqueStages(t *testing.T) {
	timing := rendering.GPUFrameTiming{Sequence: 1}
	for i, name := range []string{"opaque", "opaque-prepare", "opaque-virtual", "opaque-early", "opaque-depth", "opaque-cull", "opaque-late"} {
		timing.Passes[i] = rendering.GPUPassTiming{Name: name, Duration: time.Millisecond << i}
		timing.Count++
	}
	got := junglePoseTimings(make([]time.Duration, 2), []rendering.GPUFrameTiming{timing, {Sequence: 2}})
	if got[0].OpaqueMS != 1 || got[0].OpaqueStages == nil ||
		*got[0].OpaqueStages != (jungleOpaqueStages{2, 4, 8, 16, 32, 64}) || got[1].OpaqueStages != nil {
		t.Fatalf("unexpected nested opaque timings %+v", got)
	}
}

func TestJunglePoseTimings(t *testing.T) {
	wall := []time.Duration{8 * time.Millisecond, 2 * time.Millisecond}
	gpu := []rendering.GPUFrameTiming{{Sequence: 6, Count: 4, ShadowPagesUpdated: 32}, {Sequence: 7}}
	gpu[0].Passes[0] = rendering.GPUPassTiming{Name: "light_offscreen_csm2", Duration: time.Millisecond}
	gpu[0].ShadowCache[2] = rendering.ShadowCacheCounters{Partial: 1, XY: 1}
	gpu[0].Passes[1] = rendering.GPUPassTiming{Name: "opaque", Duration: time.Millisecond}
	gpu[0].Passes[2] = gpu[0].Passes[1]
	gpu[0].Passes[3] = rendering.GPUPassTiming{Name: "temporal", Duration: 750 * time.Microsecond}
	gpu[1].CPU = rendering.RenderCPUTiming{
		Between: time.Millisecond, Fence: 500 * time.Microsecond, Acquire: 2 * time.Millisecond,
		Setup: 3 * time.Millisecond, Record: 4 * time.Millisecond, Submit: 5 * time.Millisecond, Present: 6 * time.Millisecond, Pacing: 7 * time.Millisecond,
	}
	got := junglePoseTimings(wall, gpu)
	if got[0].ShadowCache != gpu[0].ShadowCache || got[1].ShadowCache != gpu[1].ShadowCache ||
		got[0].WallMS != 8 || got[0].Pages != 32 || got[0].OpaqueMS != 2 ||
		got[0].TemporalMS != .75 || got[1].TemporalMS != 0 ||
		got[0].ShadowMS != [3]float64{0, 0, 1} || got[1].Pose != 1 || got[1].FenceMS != .5 ||
		got[1].BetweenMS != 1 || got[1].AcquireMS != 2 || got[1].SetupMS != 3 ||
		got[1].RecordMS != 4 || got[1].SubmitMS != 5 || got[1].PresentMS != 6 || got[1].PacingMS != 7 {
		t.Fatalf("wrong pose attribution %+v", got)
	}
	for _, bad := range []rendering.GPUFrameTiming{{}, {Sequence: 6}, {Sequence: 8}, {Sequence: 7, Dropped: 1}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted invalid sample sequence %d, dropped %d", bad.Sequence, bad.Dropped)
				}
			}()
			gpu[1] = bad
			junglePoseTimings(wall, gpu)
		}()
	}
}

func TestJungleCPUStageSamples(t *testing.T) {
	frame := func(seq uint64, ms time.Duration) rendering.GPUFrameTiming {
		return rendering.GPUFrameTiming{Sequence: seq, CPU: rendering.RenderCPUTiming{Record: ms * time.Millisecond}}
	}
	frames := []rendering.GPUFrameTiming{frame(0, 0), frame(1, 3), frame(1, 3), frame(2, 1), frame(3, 2)}
	main := []engine.FramePreparationTiming{{Wait: time.Millisecond, Capture: 200 * time.Microsecond}}
	got := summarizeJungleCPU(frames, main)
	if got["record"] != (jungleCPUStage{3, 2, 3}) || got["hostWait"].Samples != 1 || got["capture"].MedianMS != .2 {
		t.Fatalf("unexpected frame timings: %+v", got)
	}
	if got := summarizeJungleCPU(nil, nil); len(got) != 0 {
		t.Fatalf("reported missing timings as zero: %+v", got)
	}
}

func TestJungleOcclusionMode(t *testing.T) {
	t.Setenv("KAIJU_HIZ_CURRENT", "0")
	t.Setenv("KAIJU_HIZ", "1")
	t.Setenv("KAIJU_HIZ_STATIC", "0")
	if jungleOcclusionMode() != "off" {
		t.Fatal("pyramid construction alone should not cull instances")
	}
	t.Setenv("KAIJU_HIZ_STATIC", "1")
	if jungleOcclusionMode() != "static" {
		t.Fatal("expected matching-camera history")
	}
	t.Setenv("KAIJU_HIZ_CURRENT", "1")
	if jungleOcclusionMode() != "current" {
		t.Fatal("current-frame occlusion must take priority over static history")
	}
	t.Setenv("KAIJU_HIZ_CURRENT", "adaptive")
	if jungleOcclusionMode() != "adaptive" {
		t.Fatal("adaptive occlusion must take priority over static history")
	}
	t.Setenv("KAIJU_HIZ_CURRENT", "1")
	t.Setenv("KAIJU_HIZ", "0")
	t.Setenv("KAIJU_HIZ_STATIC", "0")
	if jungleOcclusionMode() != "current" {
		t.Fatal("current-frame occlusion should work independently")
	}
}

func TestAdaptiveJungleOcclusionFeedback(t *testing.T) {
	r := jungleSceneReport{OcclusionMode: "adaptive", OpeningSectionInstances: 10,
		IdleDepth: jungleDepth{Bypasses: 32}, PathDepth: jungleDepth{Splits: 9, Probes: 1}}
	r.IdleGeometry.Static.Visible = 10
	if err := r.checkOcclusion(); err != nil {
		t.Fatal(err)
	}
	for _, d := range []jungleDepth{{}, {Splits: 1, Probes: 2}} {
		r.PathDepth = d
		if r.checkOcclusion() == nil {
			t.Errorf("accepted bad scheduling counters %+v", d)
		}
	}
}

func TestJungleOcclusionFeedback(t *testing.T) {
	for _, tt := range []struct {
		mode                  string
		visible, idle, moving int
		valid                 bool
	}{
		{"off", 10, 0, 0, true},
		{"off", 6, 4, 0, false},
		{"static", 6, 4, 0, true},
		{"static", 6, 4, 1, false},
		{"current", 6, 4, 3, true},
		{"current", 5, 4, 3, false},
		{"current", 10, 0, 3, false},
		{"current", 6, 4, 0, false},
	} {
		r := jungleSceneReport{OcclusionMode: tt.mode, OpeningSectionInstances: 10, TemporalAA: tt.mode != "static"}
		r.IdleGeometry.Static.Visible = tt.visible
		r.IdleGeometry.Static.Occluded = tt.idle
		r.PathGeometry.Static.Occluded = tt.moving
		if err := r.checkOcclusion(); (err == nil) != tt.valid {
			t.Errorf("unexpected validation for %+v: %v", tt, err)
		}
	}
}

func TestJungleOpaqueComparison(t *testing.T) {
	rect := image.Rect(0, 0, 2, 2)
	a, b := image.NewRGBA(rect), image.NewRGBA(rect)
	if d := compareJungleOpaque(30, a, b); d != (jungleOpaqueDiff{Pose: 30, Pixels: 4}) || d.failed() {
		t.Fatalf("identical frame differed: %+v", d)
	}
	a.SetRGBA(0, 0, color.RGBA{R: 8, A: 255})
	b.SetRGBA(1, 1, color.RGBA{G: 9, B: 12, A: 255})
	want := jungleOpaqueDiff{Pose: 60, Pixels: 4, Different: 2, LargeErrors: 1, MaxError: 12, RMSE: math.Sqrt((64 + 81 + 144) / 12.0)}
	if got := compareJungleOpaque(60, a, b); got != want || !got.failed() {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestJungleOpaqueThresholds(t *testing.T) {
	d := jungleOpaqueDiff{Pixels: 1000, LargeErrors: 1, RMSE: 1}
	if d.failed() {
		t.Fatal("rejected frame at tolerance limits")
	}
	d.LargeErrors, d.RMSE = 2, 0.5
	if !d.failed() {
		t.Fatal("missed localized errors")
	}
	d.LargeErrors, d.RMSE = 0, 1.01
	if !d.failed() {
		t.Fatal("missed overall error")
	}
}
