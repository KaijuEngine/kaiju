package main

import (
	"bytes"
	"log"
	"slices"
	"strings"
	"testing"
)

func scheduleFor(t *testing.T, mode string) map[string][]string {
	t.Helper()
	trials := map[string][]string{}
	for _, j := range jobs(mode) {
		key := j.size + j.probe
		if slices.Contains(trials[key], j.trial) {
			t.Fatalf("duplicate %s", j.name())
		}
		trials[key] = append(trials[key], j.trial)
	}
	return trials
}

func TestFoliageSchedule(t *testing.T) {
	trials := scheduleFor(t, "foliage")
	for _, name := range foliageProbes {
		if !slices.Equal(trials[uhd+name], []string{"r1", "r2", "r3", "stats"}) {
			t.Errorf("wrong %s trials", name)
		}
	}
	for _, size := range sizes {
		if !slices.Contains(trials[size+"control"], "stats") {
			t.Errorf("missing control for %s", size)
		}
	}
}

func TestGeometrySchedule(t *testing.T) {
	trials := scheduleFor(t, "geometry")
	for _, name := range geometryBuilds {
		want := []string{"stats", "r1", "r2"}
		switch name {
		case "control", "cut":
			want = append(want, "r3")
		case "attrib", "cutattrib":
			want = []string{"stats"}
		}
		if got := trials[uhd+name]; !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestResolutionSchedule(t *testing.T) {
	trials := scheduleFor(t, "resolutions")
	for _, size := range sizes {
		if !slices.Equal(trials[size], []string{"r1", "stats", "r2", "r3"}) {
			t.Errorf("unexpected %s trials", size)
		}
	}
}

func TestCounterAttribution(t *testing.T) {
	s := statistics{PreciseOcclusion: true}
	for i, c := range []*counts{&s.EarlyMasked, &s.LateMasked, &s.EarlySolid, &s.LateSolid, &s.ShadowMasked, &s.ShadowSolid} {
		*c = counts{Vertex: 1 << i, Clipping: 2 << i, Fragment: 3 << i, SamplesPassed: 4 << i}
	}
	r := &report{Frames: []frame{{GPU: gpuFrame{Statistics: &s}}}}
	check := func(name string, want any) {
		t.Helper()
		rows, err := counterRows(r, job{})
		if err != nil {
			t.Fatal(err)
		}
		if got := rows[0][slices.Index(invocationColumns(), name)]; got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	check("CameraMaskedSamplesPassed", uint64(12))
	check("CameraMaskedFragment", uint64(9))
	check("CameraSolidClipping", uint64(24))
	check("ShadowMaskedSamplesPassed", uint64(64))
	s.PreciseOcclusion = false
	check("CameraMaskedSamplesPassed", "")
	check("CameraMaskedFragment", uint64(9))
}

func TestWorkload(t *testing.T) {
	a := &report{CameraSHA256: "camera", Frames: []frame{{Staged: 12, GPU: gpuFrame{FullCascades: 1, Pages: 24, ShadowDispatches: 12, OpaqueMS: 12}}}}
	b := *a
	b.Frames = slices.Clone(a.Frames)
	f := &b.Frames[0]
	f.GPU.OpaqueMS = 10
	if !sameWorkload(a, &b, false) {
		t.Error("timing must not change workload identity")
	}
	f.Placements.ArenaBytes++
	f.Placements.SharedDispatches++
	f.Placements.VisibilityDispatches++
	if sameWorkload(a, &b, false) || !sameWorkload(a, &b, true) {
		t.Error("only geometry probes may change arena or visibility dispatches")
	}
	f.Streaming.UploadedBytes++
	if sameWorkload(a, &b, true) || sameWorkload(a, &b, false) {
		t.Error("accepted changed streaming")
	}
}

func TestRejectIncompleteOcclusion(t *testing.T) {
	c := counts{Vertex: 4, Clipping: 2, Fragment: 12}
	s := statistics{EarlyMasked: c, LateMasked: c, EarlySolid: c, LateSolid: c, ShadowMasked: c, ShadowSolid: c}
	r := &report{Frames: []frame{{Pose: 12, GPU: gpuFrame{Statistics: &s}}}}
	if _, err := missingSamples(r, true); err == nil {
		t.Error("accepted unsupported occlusion")
	}
	s.PreciseOcclusion = true
	if got, err := missingSamples(r, true); err != nil || !slices.Equal(got, []int{12}) {
		t.Fatalf("missing %v, %v", got, err)
	}
	s.LateMasked.SamplesPassed = 5
	if got, err := missingSamples(r, true); err != nil || len(got) != 0 {
		t.Errorf("unexpected missing samples %v, %v", got, err)
	}
	bad := s
	bad.LateMasked.SamplesPassed = 0
	r.Frames = append(r.Frames, frame{Pose: 13, GPU: gpuFrame{Statistics: &bad}})
	var warnings bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&warnings)
	t.Cleanup(func() { log.SetOutput(previous) })
	rows, err := counterRows(r, job{uhd, "control", "stats"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnings.String(), "missing samples at poses [13]") {
		t.Errorf("expected warning identifying the incomplete pose, got %q", warnings.String())
	}
	for _, row := range rows {
		for i, key := range invocationColumns() {
			if strings.HasSuffix(key, "SamplesPassed") && row[i] != "" {
				t.Errorf("retained partial %s", key)
			}
			if key == "CameraMaskedFragment" && row[i] != uint64(24) {
				t.Error("lost valid fragment count")
			}
		}
	}
}

func probeReport(c counts, late bool) *report {
	s := &statistics{ShadowMasked: counts{InputPrimitives: 20, Fragment: 100}, EarlySolid: counts{InputPrimitives: 30}}
	if late {
		s.LateMasked = c
	} else {
		s.EarlyMasked = c
	}
	return &report{Frames: []frame{{Pose: 24, GPU: gpuFrame{Statistics: s}}}}
}

func TestExpectedCounts(t *testing.T) {
	for name, c := range map[string]counts{
		"control": {InputPrimitives: 9, Vertex: 12, Clipping: 6, Fragment: 8},
		"tiny":    {InputPrimitives: 9, Vertex: 12, Clipping: 6},
		"discard": {InputPrimitives: 9, Vertex: 12}, "skip": {},
	} {
		for _, late := range []bool{true, false} {
			if err := checkCounters(name, probeReport(c, late), nil); err != nil {
				t.Error(err)
			}
		}
	}
}

func TestRejectUnexpectedWork(t *testing.T) {
	for _, name := range []string{"tiny", "discard", "skip"} {
		if err := checkCounters(name, probeReport(counts{InputPrimitives: 9, Vertex: 12, Clipping: 6, Fragment: 8}, true), nil); err == nil {
			t.Errorf("%s accepted shading", name)
		}
	}
	for _, name := range []string{"tiny", "discard", "control"} {
		if err := checkCounters(name, probeReport(counts{InputPrimitives: 9}, true), nil); err == nil {
			t.Errorf("%s accepted elided vertex work", name)
		}
	}
	if err := checkCounters("skip", probeReport(counts{InputPrimitives: 9, Vertex: 12}, true), nil); err == nil {
		t.Error("skip retained geometry")
	}
}

func TestRequireShadowDraws(t *testing.T) {
	r := probeReport(counts{}, true)
	r.Frames[0].GPU.Statistics.ShadowMasked.Fragment = 0
	if err := checkCounters("skip", r, nil); err == nil {
		t.Error("accepted missing shadow workload")
	}
}

func TestInputAssemblyGuard(t *testing.T) {
	ref := probeReport(counts{InputPrimitives: 9, Vertex: 12, Clipping: 6, Fragment: 8}, true)
	check := func(name string, r *report, ok bool) {
		t.Helper()
		if err := checkCounters(name, r, ref); (err == nil) != ok {
			t.Errorf("%s: want accepted=%t, got %v", name, ok, err)
		}
	}
	check("skip", probeReport(counts{}, true), true)
	check("discard", probeReport(counts{InputPrimitives: 9, Vertex: 12}, true), true)
	check("tiny", probeReport(counts{InputPrimitives: 5, Vertex: 8, Clipping: 4}, true), false)
	check("tiny", probeReport(counts{InputPrimitives: 9, Vertex: 12, Clipping: 4}, true), false)
	check("discard", probeReport(counts{InputPrimitives: 9, Vertex: 12, Clipping: 4}, true), false)
	r := probeReport(counts{InputPrimitives: 5, Vertex: 8, Clipping: 4, Fragment: 3}, true)
	s := r.Frames[0].GPU.Statistics
	s.EarlySolid.InputPrimitives++
	check("cut", r, true)
	check("cutattrib", r, true)
	check("attrib", r, false)
	s.ShadowMasked.InputPrimitives++
	check("cut", r, false)
	check("cutattrib", r, false)
}

func TestPerDrawWeightingAndNonpagedRemainder(t *testing.T) {
	makeRow := func(pose int, n, misses uint64) drawSample {
		return drawSample{Pose: pose, band: band{Name: "plant", Prototype: 5, Section: 1, Band: 2, MinPixels: 40, MaxPixels: 128},
			counts: counts{InputPrimitives: n, Vertex: 2 * n, Fragment: 1, Clipping: 1}, Placements: n / 10, Triangles: n, Vertices: n * 2,
			Sampled: 10, NoCenter: misses, UnderPixel: 3, UnderQuarterPixel: 2}
	}
	rows := []drawSample{makeRow(0, 10, 0), makeRow(1, 1000, 10)}
	var frames []frame
	for i, n := range []uint64{13, 1000} {
		frames = append(frames, frame{Pose: i, GPU: gpuFrame{Statistics: &statistics{LateMasked: counts{InputPrimitives: n, Vertex: n * 2, Clipping: 1, Fragment: 1}}}})
	}
	totals, other, err := attribution(rows, frames)
	if err != nil {
		t.Fatal(err)
	}
	got := totals[rows[0].band]
	if len(totals) != 1 || got.noCenter != 1000 || got.pixel != 303 || other[0].InputPrimitives != 3 || other[1].InputPrimitives != 0 {
		t.Fatalf("totals %+v residuals %+v", got, other)
	}
	for _, bad := range [][]drawSample{rows[:1], slices.Concat(rows, rows)} {
		if _, _, err := attribution(bad, frames); err == nil {
			t.Error("accepted missing or duplicate samples")
		}
	}
	for _, mutate := range []func(*drawSample){
		func(r *drawSample) { r.Sampled = 0 }, func(r *drawSample) { r.UnderQuarterPixel = 4 },
		func(r *drawSample) { r.ClippedAway = 1 }, func(r *drawSample) { r.Triangles-- }, func(r *drawSample) { r.NoCenter = 11 },
	} {
		bad := rows[1]
		mutate(&bad)
		if _, err := bad.estimate(); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
