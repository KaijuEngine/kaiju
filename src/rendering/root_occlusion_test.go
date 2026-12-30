// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestRootOcclusionPacking(t *testing.T) {
	// Start after a frustum gap and include a partial last cluster. Each
	// placement needs its own transform even for a merged source span.
	const step = skyClusterIndices
	const size = step * rootTile
	var page geometryPage
	surface := &skySurface{clusters: make([]geometry.AABB, rootTile+2)}
	surface.clusters[1] = geometry.AABB{Center: matrix.Vec3{2, 4, 6}, Extent: matrix.Vec3{1, 2, 3}}
	state := geometryDrawState{
		rootCut: &rootCutCache{surface: surface},
		models:  []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity(), matrix.Mat4Identity()},
		ranges:  []geometryRange{{page: &page, first: step, count: size + 3, instance: 1, instances: 2}},
	}
	state.models[2][12] = 7
	clip := matrix.Mat4Identity()
	clip[0] = 3
	const prefix = 7
	const matrices = prefix + 6*(rootTile+2)
	const start = matrices + 3*16
	var r rootOcclusion
	f := geometryCommands{words: make([]uint32, prefix, start+4*9)}
	f.words[0] = 42
	r.pack(&f, &state, clip, 4)
	if len(f.words) != start+4*5 || len(r.jobs) != 16 || f.words[0] != 42 || cap(f.words) != len(f.words)+len(r.jobs) ||
		!slices.Equal(state.indirect, []geometryIndirect{{page: &page, offset: start, runs: 4}}) {
		t.Fatalf("invalid frame packing: %d words, %d job words, draws %+v", len(f.words), len(r.jobs), state.indirect)
	}
	for i := range 4 {
		instance := uint32(1 + i/2)
		first, count := uint32(step), uint32(size)
		if i%2 == 1 {
			first += size
			count = 3
		}
		out := uint32(start + i*5)
		if got := [5]uint32(f.words[out:]); got != [5]uint32{count, 1, first, 0, instance} {
			t.Fatalf("command %d: got %v", i, got)
		}
		if got := [4]uint32(r.jobs[4*i:]); got != [4]uint32{out, matrices + 16*instance, prefix + 6*(first/step), count} {
			t.Fatalf("job %d: got %v", i, got)
		}
	}
	if f.words[matrices+16*2+12] != floatWord(21) || f.words[prefix+6] != floatWord(2) || f.words[prefix+11] != floatWord(3) {
		t.Fatal("incorrect clip transform or box")
	}
}

func TestRootOcclusionFallback(t *testing.T) {
	original := geometryIndirect{offset: 13, runs: 1}
	s := geometryDrawState{
		rootCut:  &rootCutCache{surface: &skySurface{clusters: make([]geometry.AABB, 1)}},
		models:   []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity()},
		ranges:   []geometryRange{{count: 3, instances: 2}},
		indirect: []geometryIndirect{original},
	}
	// Include jobs already assigned to earlier groups. Never grow or
	// partially overwrite the mapped buffer on a failed reservation.
	r := rootOcclusion{jobs: []uint32{5, 6, 7, 8}}
	const capacity = 6 + 2*16 + 2*9 + 4
	for _, test := range []struct {
		size  int
		limit uint32
	}{{capacity - 1, 2}, {capacity, 1}} {
		f := geometryCommands{words: make([]uint32, 0, test.size)}
		r.pack(&f, &s, matrix.Mat4Identity(), test.limit)
		if len(f.words) != 0 || len(r.jobs) != 4 || !slices.Equal(s.indirect, []geometryIndirect{original}) {
			t.Fatal("fallback changed pending jobs or original draw")
		}
	}
}

func TestRootOcclusionWorkload(t *testing.T) {
	s := geometryDrawState{ranges: []geometryRange{{count: 3 * 115200, instances: 2}}}
	r := rootOcclusion{candidates: []*geometryDrawState{&s}}
	if r.worthwhile(1280, 720) {
		t.Fatal("no occluders")
	}
	r.hasDepth = true
	if !r.worthwhile(1280, 720) || r.worthwhile(0, 720) || r.worthwhile(3840, 2160) {
		t.Fatal("unexpected depth reduction policy")
	}
	s.ranges[0].instances = 1
	if r.worthwhile(1280, 720) {
		t.Fatal("small cut should use ordinary draws")
	}
}
