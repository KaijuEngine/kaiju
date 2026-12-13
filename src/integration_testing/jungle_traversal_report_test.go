//go:build debug && editor

package integration_testing

import (
	"slices"
	"testing"

	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

func traversalSamples() ([]jungleTraversalFrame, []jungle.TraversalLeg) {
	frames := make([]jungleTraversalFrame, 21)
	for i := range frames {
		frames[i] = jungleTraversalFrame{
			Pose: i, WallMS: float64(21 - i), Staged: 50 + i,
			GPU:       junglePoseTiming{Pose: i, GPUMS: float64(i + 1)},
			Streaming: rendering.GeometryStreamingStats{Frame: uint64(31 + i), PoolBytes: 2 << 20, ResidentPages: 2},
		}
	}
	frames[0].Streaming = rendering.GeometryStreamingStats{Frame: 31, Flushed: true, FlushedPages: 5}
	frames[1].Streaming.UploadedBytes, frames[1].Streaming.UploadedPages = 1<<20, 2
	frames[1].Restaged, frames[1].RestageMS = true, 6
	s := &frames[20].Streaming
	s.UploadedBytes, s.UploadedPages, s.EvictedPages = 65536, 1, 1
	return frames, []jungle.TraversalLeg{{Name: "turn", Start: 0, End: 20}, {Name: "return", Start: 20, End: 21}}
}

func TestSummarizeTraversal(t *testing.T) {
	frames, legs := traversalSamples()
	before := slices.Clone(frames)
	got, err := summarizeTraversal(frames, legs, 2, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, frames) {
		t.Fatal("summary reordered samples")
	}
	want := []jungleTraversalSummary{
		{Name: "turn", Start: 0, End: 20, Frames: 20,
			WallMedianMS: 11, WallP95MS: 20, WallMaxMS: 21, GPUMedianMS: 10, GPUP95MS: 19, GPUMaxMS: 20,
			Restages: 1, RestageMS: 6, PeakStaged: 69, PeakPoolBytes: 2 << 20, PeakResidentPages: 2,
			UploadedBytes: 1 << 20, UploadedPages: 2, FlushedPages: 5},
		{Name: "return", Start: 20, End: 21, Frames: 1,
			WallMedianMS: 1, WallP95MS: 1, WallMaxMS: 1, GPUMedianMS: 21, GPUP95MS: 21, GPUMaxMS: 21,
			PeakStaged: 70, PeakPoolBytes: 2 << 20, PeakResidentPages: 2,
			UploadedBytes: 65536, UploadedPages: 1, EvictedPages: 1},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	// A cold reset alone cannot satisfy the built-in pressure test.
	if _, err := summarizeTraversal(frames[:20], legs[:1], 2, 1, true); err == nil {
		t.Fatal("flushed pages counted as pressure evictions")
	}
	if _, err := summarizeTraversal(frames[:1], []jungle.TraversalLeg{{Name: "custom", End: 1}}, 2, 1, false); err != nil {
		t.Fatal("valid one-pose custom route without uploads:", err)
	}
}

func TestTraversalInvalidSamples(t *testing.T) {
	for name, mutate := range map[string]func(*jungleTraversalFrame){
		"host gap":              func(f *jungleTraversalFrame) { f.Pose++ },
		"GPU gap":               func(f *jungleTraversalFrame) { f.GPU.Pose++ },
		"pool gap":              func(f *jungleTraversalFrame) { f.Streaming.Frame++ },
		"missing GPU":           func(f *jungleTraversalFrame) { f.GPU.GPUMS = 0 },
		"extra flush":           func(f *jungleTraversalFrame) { f.Streaming.Flushed = true },
		"over pool":             func(f *jungleTraversalFrame) { f.Streaming.PoolBytes++ },
		"over upload":           func(f *jungleTraversalFrame) { f.Streaming.UploadedBytes++ },
		"over placement budget": func(f *jungleTraversalFrame) { f.Placements.UploadedBytes = rendering.StaticPageUploadBudget + 1 },
		"missing page":          func(f *jungleTraversalFrame) { f.Streaming.UploadedPages-- },
		"empty upload":          func(f *jungleTraversalFrame) { f.Streaming.UploadedBytes = 0 },
	} {
		frames, legs := traversalSamples()
		mutate(&frames[1])
		if _, err := summarizeTraversal(frames, legs, 2, 1, true); err == nil {
			t.Error("accepted", name)
		}
	}
	frames, legs := traversalSamples()
	frames[0].Streaming.Flushed = false
	if _, err := summarizeTraversal(frames, legs, 2, 1, true); err == nil {
		t.Fatal("accepted missing cold start")
	}
	frames[0].Streaming.Flushed = true
	frames[0].Streaming.ResidentPages = 1
	if _, err := summarizeTraversal(frames[:1], []jungle.TraversalLeg{{Name: "custom", End: 1}}, 2, 1, false); err == nil {
		t.Fatal("accepted a cold frame containing detail")
	}
	frames[0].Streaming.ResidentPages = 0
	for _, invalid := range [][]jungle.TraversalLeg{
		nil, legs[:1], legs[1:], {legs[0], legs[0]}, {{Name: "empty"}}, {{Name: "too far", End: len(frames) + 1}},
	} {
		if _, err := summarizeTraversal(frames, invalid, 2, 1, true); err == nil {
			t.Errorf("accepted invalid legs %+v", invalid)
		}
	}
}
