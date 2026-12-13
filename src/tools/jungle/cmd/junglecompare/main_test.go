package main

import (
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/tools/jungle"
)

func TestPyramidMasks(t *testing.T) {
	a, b := image.NewNRGBA(image.Rect(0, 0, 4, 1)), image.NewNRGBA(image.Rect(0, 0, 4, 1))
	a.SetNRGBA(0, 0, color.NRGBA{10, 10, 10, 255})
	b.SetNRGBA(0, 0, color.NRGBA{20, 20, 20, 255})
	a.SetNRGBA(1, 0, color.NRGBA{14, 10, 10, 255})
	b.SetNRGBA(1, 0, color.NRGBA{20, 20, 16, 255})
	a.SetNRGBA(2, 0, color.NRGBA{15, 10, 10, 255})
	b.SetNRGBA(2, 0, color.NRGBA{20, 20, 20, 255})
	a.SetNRGBA(3, 0, color.NRGBA{100, 80, 60, 255})
	b.SetNRGBA(3, 0, color.NRGBA{103, 83, 57, 255})
	if got := compareMasks(a, b); got != (silhouette{2, 1, 1, 3}) {
		t.Fatalf("unexpected foreground difference %+v", got)
	}
}

func TestLaunchOrder(t *testing.T) {
	order := occlusion.launchOrder()
	if len(order) != 9 {
		t.Fatal(order)
	}
	for i := range 3 {
		round, position := map[string]bool{}, map[string]bool{}
		for j := range 3 {
			round[order[3*i+j]] = true
			position[order[i+3*j]] = true
		}
		for _, mode := range []string{"off", "current", "adaptive"} {
			if !round[mode] || !position[mode] {
				t.Fatalf("unbalanced launch order %v", order)
			}
		}
	}
}

func fixture(mode string, ms float64) report {
	w := jungle.Measurement{Frames: 360, MedianMS: ms, P95MS: ms + 1, P99MS: ms + 2, P999MS: ms + 3}
	g := gpu{Supported: true, Samples: 344, MedianMS: ms, P95MS: ms + 1, PassMedianMS: map[string]float64{"opaque": ms / 2, "temporal": .1}}
	r := report{
		setup: setup{SourceSHA256: "zip", SceneSHA256: "manifest", CameraSHA256: "path", GPUName: "gpu",
			Width: 1280, Height: 720, Warmup: 180, TemporalAA: true, MaskedSections: 13, OpeningSectionInstances: 30},
		OcclusionMode: mode, Idle: w, Path: w, IdleGPU: g, PathGPU: g,
	}
	r.Path.Frames, r.PathGPU.Samples = 120, 104
	r.IdleGeometry.Static.Visible = 30
	switch mode {
	case "current":
		r.IdleGeometry.Static.Visible, r.IdleGeometry.Static.Occluded = 10, 20
		r.IdleDepth.Splits, r.PathDepth.Splits = 360, 120
	case "adaptive":
		r.IdleDepth = decisions{Splits: 10, Bypasses: 350, Probes: 3}
		r.PathDepth.Splits = 120
	}
	return r
}

func save(t *testing.T, value any) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "scene-report.json")
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestComparison(t *testing.T) {
	a := fixture("adaptive", 4)
	a.Path.TotalMallocs, a.Path.TotalBytes = 2, 32
	a.PathGPU.Samples = 102
	got, err := occlusion.compare([]string{save(t, a), save(t, fixture("off", 10)), save(t, fixture("current", 8)),
		save(t, fixture("current", 4)), save(t, fixture("adaptive", 8)), save(t, fixture("off", 6))})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Modes) != 3 || got.Modes["off"].Idle.GPUMedian.DeltaPercent != 0 ||
		got.Modes["current"].Path.OpaqueMedian != (metric{2, 3, 4, -25}) {
		t.Fatalf("wrong mode summaries %+v", got.Modes)
	}
	m := got.Modes["adaptive"]
	if len(m.Runs) != 2 || m.Path.MinGPUSamples != 102 || m.Path.MaxGPUSamples != 104 ||
		m.Path.MaxMallocs != 2 || m.Path.MaxBytes != 32 || m.Idle.DepthTotals != (decisions{20, 700, 6}) {
		t.Fatalf("wrong interval accounting %+v", m)
	}
	if median := summarize([]float64{20, 4, 6}, metric{}).MedianMS; median != 6 {
		t.Fatal(median)
	}
}

func TestMaskedComparison(t *testing.T) {
	control := fixture("adaptive", 4)
	r := fixture("adaptive", 5)
	r.MaskedPrepass, r.MaskedPrepassSections = "selective", 7
	r.IdleGeometry.Static.MaskedDepthDraws, r.PathGeometry.Static.MaskedDepthDraws = 4, 3
	if _, err := masked.compare([]string{save(t, control), save(t, r)}); err == nil {
		t.Fatal("accepted missing opening masked geometry")
	}
	for _, run := range []*report{&control, &r} {
		s := &run.IdleGeometry.Static
		s.Triangles, s.MaskedTriangles, s.MaskedInstances = 90, 50, 15
	}
	paths := []string{save(t, control), save(t, r)}
	got, err := masked.compare(paths)
	if err != nil || got.Modes["selective"].Path.GPUMedian.DeltaPercent != 25 {
		t.Fatalf("wrong masked comparison %+v, %v", got, err)
	}
	if _, err := occlusion.mode(r); err == nil {
		t.Fatal("mixed masked and occlusion experiments")
	}
	if _, err := masked.mode(fixture("current", 4)); err == nil {
		t.Fatal("accepted non-adaptive occlusion")
	}
	r.Path.TotalBytes++
	if _, err := masked.mode(r); err == nil {
		t.Fatal("accepted allocations on the moving path")
	}
	r.Path.TotalBytes = 0
	r.IdleGeometry.Static.MaskedTriangles++
	if _, err := masked.compare([]string{paths[0], save(t, r)}); err == nil {
		t.Fatal("accepted a change in submitted geometry")
	}
	r.PathGeometry.Static.MaskedDepthDraws = 0
	if _, err := masked.mode(r); err == nil {
		t.Fatal("accepted missing prepass")
	}
}

func TestIncompatibleCaptures(t *testing.T) {
	off, current := save(t, fixture("off", 4)), save(t, fixture("current", 3))
	for _, paths := range [][]string{{current}, {off}, {off, current, off}, {off, current, save(t, fixture("off", 5))}} {
		if _, err := occlusion.compare(paths); err == nil {
			t.Fatalf("accepted invalid group %v", paths)
		}
	}
	for _, mutate := range []func(*report){
		func(r *report) { r.DriverVersion++ },
		func(r *report) { r.CameraSHA256 = "changed" },
		func(r *report) { r.Width++ },
		func(r *report) { r.Validation = true },
		func(r *report) { r.PipelineStatistics = "enabled" },
		func(r *report) { r.Sky.Exposure++ },
		func(r *report) { r.Idle.TotalMallocs++ },
		func(r *report) { r.IdleGeometry.Static.Visible-- },
		func(r *report) { r.PathGPU.Samples = 0 },
		func(r *report) { r.PathGPU.Samples = 20 },
		func(r *report) { r.IdleGPU.DroppedPasses++ },
		func(r *report) { delete(r.PathGPU.PassMedianMS, "opaque") },
		func(r *report) { r.IdleDepth.Splits = 0 },
		func(r *report) { r.PathDepth.Splits-- },
		func(r *report) { r.OcclusionMode = "unknown" },
	} {
		r := fixture("current", 3)
		mutate(&r)
		if _, err := occlusion.compare([]string{off, save(t, r)}); err == nil {
			t.Fatalf("accepted incompatible capture %+v", r)
		}
	}
	data, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	legacy := strings.Replace(string(data), `"Validation":false,`, "", 1)
	if _, err := occlusion.compare([]string{off, save(t, json.RawMessage(legacy))}); err == nil || !strings.Contains(err.Error(), "Validation") {
		t.Fatalf("expected missing Validation, got %v", err)
	}
	partial := strings.Replace(string(data), `"TotalMallocs":0,`, "", 1)
	if _, err := occlusion.compare([]string{off, save(t, json.RawMessage(partial))}); err == nil || !strings.Contains(err.Error(), "heap counters") {
		t.Fatalf("expected missing allocation data, got %v", err)
	}
}
