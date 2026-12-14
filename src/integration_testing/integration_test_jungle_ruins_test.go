//go:build debug && editor

package integration_testing

import (
	"testing"
	"time"

	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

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
	counts := rendering.GPUInvocationCounts{Vertex: 5, Clipping: 3, Fragment: 21}
	idle := rendering.GPUFrameTiming{Sequence: 8, Statistics: rendering.GPUPipelineStatistics{
		Supported: true, Queries: 2, EarlySolid: counts, LateMasked: counts,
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
	if err := checkJunglePipeline(capture, 1, false); err != nil {
		t.Fatal(err)
	}
	report := summarizeGPU([]rendering.GPUFrameTiming{{}, idle, idle, moving})
	p := report.PipelineTotals
	if p == nil || p.Samples != 2 || p.Queries != 6 || p.Dropped != 0 ||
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
		if err := checkJunglePipeline([]rendering.GPUFrameTiming{bad, moving}, 1, false); err == nil {
			t.Fatalf("accepted invalid frame %+v", bad.Statistics)
		}
	}
	if err := checkJunglePipeline(capture, 1, true); err == nil {
		t.Fatal("accepted missing depth queries")
	}
	for i := range capture {
		capture[i].Statistics.MaskedDepth = counts
	}
	if err := checkJunglePipeline(capture, 1, false); err == nil {
		t.Fatal("accepted depth replay in the control")
	}
	if err := checkJunglePipeline(capture, 1, true); err != nil {
		t.Fatal(err)
	}
	if p := summarizeGPU(capture).PipelineTotals; p.MaskedDepth != counts.Add(counts) || p.LateMasked != counts.Add(counts) {
		t.Fatalf("masked color and depth work must be separate: %+v", p)
	}
}

func TestJungleMaskedPrepass(t *testing.T) {
	for _, tier := range []jungle.InstanceTier{
		{MaxPixels: 12}, {MinPixels: 40, MaxPixels: 128}, {MinPixels: 128, MaxPixels: 420},
		{MinPixels: 420, MaxPixels: 1000}, {MinPixels: 1000},
	} {
		selected := tier.MinPixels == 128 || tier.MinPixels == 420
		if jungleMaskedPrepass("off", true, tier) || jungleMaskedPrepass("all", false, tier) ||
			jungleMaskedPrepass("selective", false, tier) || !jungleMaskedPrepass("all", true, tier) ||
			jungleMaskedPrepass("selective", true, tier) != selected {
			t.Fatalf("wrong masked prepass policy for %+v", tier)
		}
	}
}

func TestJungleVegetationDraws(t *testing.T) {
	// Require the requested features to have run. Falling back to the
	// baseline would make a comparison pass without exercising the variant.
	for mode := range 4 {
		r := jungleSceneReport{MaskedShading: mode&1 != 0, VegetationOrdering: mode&2 != 0}
		for draws := range 4 {
			s := rendering.StaticInstanceStats{MaskedSpecializedDraws: draws & 1, MaskedOrderedDraws: draws & 2, MaskedReorderedDraws: (draws & 2) >> 1}
			if err := r.checkVegetation(s); (err == nil) != (mode == draws) {
				t.Fatalf("requested %d, recorded %d: %v", mode, draws, err)
			}
		}
	}
	r := jungleSceneReport{VegetationOrdering: true}
	if err := r.checkVegetation(rendering.StaticInstanceStats{MaskedOrderedDraws: 12}); err == nil {
		t.Fatal("accepted unchanged vegetation order")
	}
}
