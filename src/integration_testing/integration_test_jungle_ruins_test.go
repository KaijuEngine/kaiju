//go:build debug && editor

package integration_testing

import (
	"testing"
	"time"

	"kaijuengine.com/rendering"
)

func TestJungleWindowGeometry(t *testing.T) {
	for _, size := range []struct {
		name          string
		width, height int
	}{{"", 0, 0}, {"1280x720", 1280, 720}, {"1920x1080", 1920, 1080}, {"2560x1440", 2560, 1440}, {"3840x2160", 3840, 2160}} {
		t.Setenv("KAIJU_JUNGLE_RESOLUTION", size.name)
		for _, name := range []string{"jungle-traversal", "jungle-scene"} {
			g, err := IntegrationTestGame(name)
			if err != nil {
				t.Fatal(err)
			}
			if w, h, x, y := g.WindowGeometry(); w != size.width || h != size.height || x != -1 || y != -1 || g.AutomaticWindowScaling() {
				t.Fatalf("%s %q requested %dx%d at %d,%d", name, size.name, w, h, x, y)
			}
		}
	}
	t.Setenv("KAIJU_JUNGLE_RESOLUTION", "4k")
	if _, err := IntegrationTestGame("jungle-traversal"); err == nil {
		t.Fatal("expected an explicit pixel size")
	}
	if g, err := IntegrationTestGame("display-scale"); err != nil || !g.AutomaticWindowScaling() {
		t.Fatal("Jungle settings affected an unrelated integration test")
	}
}

func TestJungleGPUReportUsesCompletedSamplesOnce(t *testing.T) {
	var slots [6]rendering.GPUFrameTiming
	for i, sequence := range []uint64{0, 1, 1, 2, 2, 4} {
		s := &slots[i]
		s.Supported = true
		s.Sequence = sequence
		s.Duration = time.Duration(sequence) * time.Millisecond
		s.Dropped = 1
		s.Count = 1
		s.Passes[0] = rendering.GPUPassTiming{Name: "opaque", Duration: s.Duration / 2}
	}
	r := summarizeGPU(slots[:])
	if !r.Supported || r.Samples != 3 || r.DroppedPasses != 3 || r.MedianMS != 2 || r.P95MS != 4 || r.PassMedianMS["opaque"] != 1 {
		t.Fatalf("incorrect completed timings %+v", r)
	}
	if r := summarizeGPU(slots[:1]); !r.Supported || r.Samples != 0 || len(r.PassMedianMS) != 0 {
		t.Fatalf("unavailable sample contributed timings %+v", r)
	}
}

func TestJunglePipelineCapture(t *testing.T) {
	counts := rendering.GPUInvocationCounts{Vertex: 5, Clipping: 3, Fragment: 21, SamplesPassed: 7}
	idle := rendering.GPUFrameTiming{Sequence: 8, Statistics: rendering.GPUPipelineStatistics{
		Supported: true, PreciseOcclusion: true, Queries: 2, EarlySolid: counts, LateMasked: counts,
	}}
	moving := idle
	moving.Sequence++
	moving.Statistics.Queries += 2
	moving.Statistics.ShadowMasked = counts
	moving.Statistics.ShadowSolid.Vertex = 7
	moving.Statistics.Cascades[2].Masked = counts
	moving.Statistics.Cascades[0].Solid.Vertex = 7
	if err := checkCascadeStatistics(&moving.Statistics); err != nil {
		t.Fatal(err)
	}
	bad := moving.Statistics
	bad.Cascades[1].Solid.Vertex++
	if checkCascadeStatistics(&bad) == nil || checkCascadeStatistics(nil) == nil {
		t.Fatal("accepted missing or misattributed shadow counters")
	}
	bad = moving.Statistics
	bad.Dropped++
	if checkCascadeStatistics(&bad) == nil {
		t.Fatal("accepted dropped query")
	}
	capture := []rendering.GPUFrameTiming{idle, moving}
	if err := checkJunglePipeline(capture, 1); err != nil {
		t.Fatal(err)
	}
	report := summarizeGPU([]rendering.GPUFrameTiming{{}, idle, idle, moving})
	p := report.PipelineTotals
	if p == nil || p.Samples != 2 || p.Queries != 6 || p.Dropped != 0 ||
		!p.PreciseOcclusion || p.LateMasked.SamplesPassed != 14 ||
		p.EarlySolid.Fragment != 42 || p.LateMasked.Clipping != 6 || p.ShadowMasked != counts ||
		p.ShadowSolid.Vertex != 7 || p.EarlyMasked.Fragment != 0 || p.Cascades != moving.Statistics.Cascades {
		t.Fatalf("wrong pipeline totals %+v", p)
	}
	poses := junglePoseTimings([]time.Duration{0, 0}, capture)
	if poses[1].Statistics == nil || *poses[1].Statistics != moving.Statistics {
		t.Fatalf("missing per-pose counters %+v", poses[1])
	}
	if p := summarizeGPU([]rendering.GPUFrameTiming{{Sequence: 1}}).PipelineTotals; p != nil {
		t.Fatalf("unavailable counters reported as measured: %+v", p)
	}
	for _, mutate := range []func(*rendering.GPUFrameTiming){
		func(f *rendering.GPUFrameTiming) { f.Sequence = 0 },
		func(f *rendering.GPUFrameTiming) { f.Statistics.Supported = false },
		func(f *rendering.GPUFrameTiming) { f.Statistics.Dropped++ },
		func(f *rendering.GPUFrameTiming) { f.Statistics.Queries = 0 },
		func(f *rendering.GPUFrameTiming) { f.Statistics.LateMasked.Fragment = 0 },
		func(f *rendering.GPUFrameTiming) { f.Statistics.ShadowSolid.Vertex++ },
	} {
		bad := idle
		mutate(&bad)
		if err := checkJunglePipeline([]rendering.GPUFrameTiming{bad, moving}, 1); err == nil {
			t.Fatalf("accepted invalid frame %+v", bad.Statistics)
		}
	}
}
