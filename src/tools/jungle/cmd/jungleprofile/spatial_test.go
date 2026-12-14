package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/tools/jungle"
)

func TestSpatialSchedule(t *testing.T) {
	var got []string
	for _, j := range jobs("spatial") {
		if j.size != uhd {
			t.Fatalf("unexpected spatial resolution %s", j.size)
		}
		got = append(got, j.name())
	}
	want := []string{"base-stats", "spatial-stats", "base-r1", "spatial-r1",
		"spatial-r2", "base-r2", "base-r3", "spatial-r3"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSpatialContentIsolation(t *testing.T) {
	root := t.TempDir()
	var protected []string
	for _, name := range []string{"base", "spatial"} {
		src := filepath.Join(root, name, "src")
		protected = append(protected, src)
		spv := filepath.Join(src, renderer, "spv")
		if err := os.MkdirAll(spv, 0755); err != nil {
			t.Fatal(err)
		}
		cwd := filepath.Join(root, "sweep", name)
		if err := copySpatialContent(src, cwd); err == nil {
			t.Fatal("accepted missing compute shaders")
		}
		for _, shader := range []string{"scene_cells_ids.comp.spv", "scene_cells_ids_hiz.comp.spv"} {
			if err := os.WriteFile(filepath.Join(spv, shader), []byte(name), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := copySpatialContent(src, cwd); err != nil {
			t.Fatal(err)
		}
		copy := filepath.Join(cwd, "src", renderer, "spv", "scene_cells_ids.comp.spv")
		if err := os.WriteFile(copy, []byte("changed"), 0644); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(filepath.Join(spv, "scene_cells_ids.comp.spv")); err != nil || string(got) != name {
			t.Fatalf("unexpected source content %q, %v", got, err)
		}
	}
	for _, src := range protected {
		if err := freshDir(filepath.Join(src, "sweep"), protected...); err == nil {
			t.Fatalf("accepted output under %s", src)
		}
	}
}

func TestSpatialTables(t *testing.T) {
	root := t.TempDir()
	r := report{
		Complete: true, Width: 3840, Height: 2160, CameraSHA256: "camera",
		Validation: new(bool), PacingBudgetMS: new(float64),
		configuration: configuration{
			SourceSHA256: "source", SceneSHA256: "scene",
			OcclusionMode: "adaptive", ShadowMode: "incremental",
			TemporalAA: true, GrassShadowLOD: true, ReceiverCulling: true,
		},
		Frames: make([]frame, 144),
	}
	r.ReturnImage.Pixels = r.Width * r.Height
	r.Idle.Frames = 360
	r.Idle.TotalMallocs, r.Idle.TotalBytes, r.Idle.GCs = new(uint64), new(uint64), new(uint64)
	_, r.Legs = (jungle.Camera{Path: []jungle.Pose{{}}}).Traversal()
	for _, leg := range r.Legs {
		r.Checks = append(r.Checks, struct{ Pose, Expected, Visible, Occluded int }{leg.Start, 1, 1, 0})
	}
	for i, probe := range []string{"base", "spatial"} {
		for j, trial := range []string{"stats", "r1", "r2", "r3"} {
			ms := []float64{500, 4, 20, 6}[j]
			dir := filepath.Join(root, probe+"-"+trial)
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			r.PipelineStatistics = "disabled"
			for pose := range r.Frames {
				g := gpuFrame{Pose: pose, GPUMS: ms, OpaqueMS: 3, ShadowMS: [3]float64{1, 2, 3}}
				if pose == 143 {
					g.GPUMS += 144
				}
				if trial == "stats" {
					r.PipelineStatistics = "enabled"
					g.Statistics = &statistics{
						Supported: true, Queries: 1, ShadowMasked: counts{Fragment: 5},
						EarlyMasked: counts{InputPrimitives: uint64(3 - i), Vertex: 1, Clipping: 1, Fragment: 2},
						LateMasked:  counts{InputPrimitives: 2, Vertex: 3, Clipping: 2, Fragment: 4},
					}
				}
				r.Frames[pose] = frame{Pose: pose, WallMS: 10, GPU: g}
				r.Frames[pose].Placements.ListBytes = i
			}
			if err := writeJSON(filepath.Join(dir, "traversal-report.json"), r); err != nil {
				t.Fatal(err)
			}
		}
	}
	tables, err := spatialTables(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, count := range map[string]int{"runs": 36, "summary": 12, "counters": 288} {
		if got := len(tables[name].rows); got != count {
			t.Errorf("%s got %d rows, want %d", name, got, count)
		}
	}
	rows := tables["summary"].rows
	for i, want := range map[int]string{
		0:  "base,all,144,7,3,6,10,5,4,3,6",
		11: "spatial,return,8,24,3,6,10,4,4,3,6",
	} {
		if strings.Join(rows[i], ",") != want {
			t.Errorf("row %d got %v, want %s", i, rows[i], want)
		}
	}
	statsPath := filepath.Join(root, "spatial-stats", "traversal-report.json")
	var stats report
	if err := readJSON(statsPath, &stats); err != nil {
		t.Fatal(err)
	}
	bad := stats.Frames[42].GPU.Statistics
	bad.LateMasked.Clipping--
	if err := writeJSON(statsPath, stats); err != nil {
		t.Fatal(err)
	}
	if _, err := spatialTables(root); err == nil || !strings.Contains(err.Error(), "clipping output at pose 42") {
		t.Fatalf("expected a changed clipping count to fail, got %v", err)
	}
	bad.LateMasked.Clipping++
	if err := writeJSON(statsPath, stats); err != nil {
		t.Fatal(err)
	}
	for _, trial := range []string{"stats", "r1", "r2", "r3"} {
		manifest := filepath.Join(root, "spatial-"+trial, "launch.json")
		if err := writeJSON(manifest, launchInfo{ExeSHA256: "candidate"}); err != nil {
			t.Fatal(err)
		}
	}
	r.CameraSHA256 = "other"
	if err := writeJSON(filepath.Join(root, "spatial-r3", "traversal-report.json"), r); err != nil {
		t.Fatal(err)
	}
	if _, err := spatialTables(root); err == nil || !strings.Contains(err.Error(), "mixed configuration") {
		t.Fatalf("expected incompatible camera, got %v", err)
	}
	if err := writeJSON(filepath.Join(root, "spatial-r2", "launch.json"), launchInfo{ExeSHA256: "old"}); err != nil {
		t.Fatal(err)
	}
	if _, err := spatialTables(root); err == nil || !strings.Contains(err.Error(), "mixed executables") {
		t.Fatalf("expected mixed executables, got %v", err)
	}
}
