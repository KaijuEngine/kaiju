//go:build debug && editor

package integration_testing

import (
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

func TestJungleRayTimers(t *testing.T) {
	frames := []rendering.GPUFrameTiming{{Sequence: 1}, {Sequence: 2, Count: 4}}
	frames[1].Passes[0] = rendering.GPUPassTiming{Name: "ray_build", Duration: 250 * time.Microsecond}
	frames[1].Passes[1] = rendering.GPUPassTiming{Name: "ray_effects", Duration: 1500 * time.Microsecond}
	frames[1].Passes[2] = rendering.GPUPassTiming{Name: "combine", Duration: time.Millisecond}
	frames[1].Passes[3] = rendering.GPUPassTiming{Name: "ray_indirect", Duration: 3 * time.Millisecond}
	rows := junglePoseTimings([]time.Duration{0, 0}, frames)
	if rows[0].RayBuildMS != 0 || rows[0].RayEffectsMS != 0 || rows[0].RayIndirectMS != 0 || rows[1].RayIndirectMS != 3 || rows[1].RayBuildMS != .25 || rows[1].RayEffectsMS != 1.5 || rows[1].CombineMS != 1 {
		t.Fatalf("incorrect ray pass timings: %+v", rows)
	}
}

func TestJungleShadowLODSelection(t *testing.T) {
	// The alternate cards are authored only for the two grass families.
	// A second section would need its own matching material slot.
	for _, tc := range []struct {
		name     string
		sections int
		eligible bool
	}{
		{"Grass_A_01", 1, true},
		{"Grass_B_05", 1, true},
		{"Grass_A_01", 2, false},
		{"RiverForest_01_Animated_Translucent", 1, false},
		{"Moss_01", 1, false},
		{"Grass_C_01", 1, false},
	} {
		mesh := jungle.Mesh{Name: tc.name, Triangles: 1024, Placements: 2, Sections: make([]jungle.Section, tc.sections)}
		for _, enabled := range []bool{true, false} {
			w := jungleWalk{grassShadows: enabled}
			w.initScene([]jungle.Mesh{mesh}, [][]matrix.Mat4{{matrix.Mat4Identity(), matrix.Mat4Identity()}})
			p := &w.prototypes[0]
			if p.grass != (enabled && tc.eligible) || len(p.fields) != len(jungle.InstanceTiers(mesh)) {
				t.Fatalf("%s with %d sections and LOD enabled=%v selected grass=%v, bands=%d", tc.name, tc.sections, enabled, p.grass, len(p.fields))
			}
			if p.grass && p.shadowScale() != rendering.ShadowDetailScale || !p.grass && p.shadowScale() != 0 {
				t.Fatalf("unexpected shadow scale %g for %s", p.shadowScale(), tc.name)
			}
			for cascade, want := range [3][6]int{{0, 1, 2, 3, 4, 5}, {0, 1, 1, 2, 3, 4}, {0, 0, 1, 2, 3, 4}} {
				for i, expected := range want {
					if !p.grass {
						expected = i
					}
					if p.shadowTier(i, cascade, true) != expected || p.shadowTier(i, cascade, false) != i {
						t.Fatalf("%s cascade %d band %d must select masked tier %d and preserve solids", tc.name, cascade, i, expected)
					}
				}
			}
		}
	}
}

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
		"retirement grew":       func(f *jungleTraversalFrame) { f.Streaming.RetiringBytes = 4096 },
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
