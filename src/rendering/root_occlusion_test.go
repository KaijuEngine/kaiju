// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"math"
	"math/bits"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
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
	f := geometryCommands{words: make([]uint32, prefix, start+4*5+2*rootJobWords)}
	f.words[0] = 42
	r.pack(&f, &state, clip, 4)
	if len(f.words) != start+4*5 || len(r.jobs) != 2*rootJobWords || f.words[0] != 42 || cap(f.words) != len(f.words)+len(r.jobs) ||
		!slices.Equal(state.indirect, []geometryIndirect{{page: &page, offset: start, runs: 4}}) {
		t.Fatalf("invalid frame packing: %d words, %d job words, draws %+v", len(f.words), len(r.jobs), state.indirect)
	}
	for i := range 2 {
		instance := uint32(1 + i)
		out := uint32(start + i*10)
		if got := [6]uint32(r.jobs[i*rootJobWords:]); got != [6]uint32{out, matrices + 16*instance, prefix + 6, size + 3, step, instance} {
			t.Fatalf("job %d: got %v", i, got)
		}
	}
	if f.words[matrices+16*2+12] != floatWord(21) || f.words[prefix+6] != floatWord(2) || f.words[prefix+11] != floatWord(3) {
		t.Fatal("incorrect clip transform or box")
	}
}

func TestRootOcclusionPartialJob(t *testing.T) {
	const step = skyClusterIndices * rootTile
	const prefix = 6*(rootJobLanes+1) + 16
	s := geometryDrawState{
		rootCut: &rootCutCache{surface: &skySurface{clusters: make([]geometry.AABB, rootJobLanes+1)}},
		models:  []matrix.Mat4{matrix.Mat4Identity()},
		ranges:  []geometryRange{{count: 2*step + 3, instances: 1}},
	}
	var r rootOcclusion
	f := geometryCommands{words: make([]uint32, 0, prefix+3*5+2*rootJobWords)}
	r.pack(&f, &s, matrix.Mat4Identity(), 3)
	want := []uint32{
		prefix, prefix - 16, 0, 2 * step, 0, 0,
		prefix + 10, prefix - 16, 6 * rootJobLanes, 3, 2 * step, 0,
	}
	if !slices.Equal(r.jobs, want) || len(f.words) != prefix+15 ||
		!slices.Equal(s.indirect, []geometryIndirect{{offset: prefix, runs: 3}}) {
		t.Fatalf("partial job must reserve a single draw: %v, %v", r.jobs, s.indirect)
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
	r := rootOcclusion{jobs: []uint32{5, 6, 7, 8, 9, 10}}
	const capacity = 6 + 2*16 + 2*(5+rootJobWords) + rootJobWords
	for _, test := range []struct {
		size  int
		limit uint32
	}{{capacity - 1, 2}, {capacity, 1}} {
		f := geometryCommands{words: make([]uint32, 0, test.size)}
		r.pack(&f, &s, matrix.Mat4Identity(), test.limit)
		if len(f.words) != 0 || len(r.jobs) != rootJobWords || !slices.Equal(s.indirect, []geometryIndirect{original}) {
			t.Fatal("fallback changed pending jobs or original draw")
		}
	}
}

// Exercise every visibility pattern, including a short last triangle,
// with the same packed jobs the renderer uses. The offscreen helper has
// no multiword push constants, so pass the dispatch header at binding 1.
func TestRootOcclusionVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for the indirect command readback")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("glslc unavailable")
	}
	const dir = "../editor/editor_embedded_content/editor_content/renderer/src"
	source, err := os.ReadFile(dir + "/root_occlusion.comp")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(compiler, "-I", dir, "-fshader-stage=compute", "-O", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(strings.Replace(string(source), "layout(push_constant) uniform", "layout(std430,binding=1) readonly buffer", 1))
	cmd.Stderr = os.Stderr
	spv, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("forward", func(t *testing.T) { checkRootOcclusion(t, spv, false) })
	t.Run("reversed", func(t *testing.T) { checkRootOcclusion(t, spv, true) })
}

func checkRootOcclusion(t *testing.T, spv []byte, reversed bool) {
	var r rootOcclusion
	f := geometryCommands{words: make([]uint32, 0, 65536)}
	surface := &skySurface{clusters: make([]geometry.AABB, rootJobLanes)}
	state := geometryDrawState{
		rootCut: &rootCutCache{surface: surface},
		models:  []matrix.Mat4{{}, matrix.Mat4Identity()},
		ranges:  []geometryRange{{instance: 1, instances: 1}},
	}
	type trial struct {
		mask, n int
		draw    geometryIndirect
	}
	var cases []trial
	for n := 1; n <= rootJobLanes; n++ {
		state.ranges[0].count = uint32((n-1)*skyClusterIndices + 3)
		for mask := 0; mask < 1<<n; mask++ {
			for j := range n {
				// A visible box is between the two depths. Choosing the
				// wrong end of the interval would incorrectly discard it.
				box := &surface.clusters[j]
				box.Extent = matrix.Vec3{.75, .75, 0}
				box.Center[2] = .5
				if mask&(1<<j) == 0 {
					box.Center[2] = .75
					if reversed {
						box.Center[2] = .25
					}
				}
			}
			state.indirect = state.indirect[:0]
			r.pack(&f, &state, matrix.Mat4Identity(), 2)
			if len(state.indirect) != 1 {
				t.Fatal("missing draw")
			}
			cases = append(cases, trial{mask, n, state.indirect[0]})
		}
	}
	// Odd dimensions and a wide projected box exercise the second level.
	key := depthKey{width: 31, height: 23, reversedZ: reversed}
	header := []uint32{key.packedWidth(), uint32(key.height), uint32(len(f.words)), uint32(len(cases)), skyClusterIndices}
	f.words = append(f.words, r.jobs...)
	pixels := make([]float32, key.width*key.height)
	for i := range pixels {
		pixels[i] = .4
		if i%2 != 0 {
			pixels[i] = .6
		}
	}
	var depth []uint32
	for _, d := range referenceDepth(key.width, key.height, pixels) {
		depth = append(depth, math.Float32bits(d.low), math.Float32bits(d.high))
	}
	groups := uint32((len(cases)*rootJobLanes + 63) / 64)
	if err := offscreen.RunBindings(spv, [][]uint32{f.words, header, depth}, groups, 1); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		var covered, end uint32
		limit := uint32((tc.n-1)*skyClusterIndices + 3)
		for i := range tc.draw.runs {
			c := [5]uint32(f.words[tc.draw.offset+i*5:])
			first, last := c[2], c[2]+c[0]
			if c[1] != 1 || c[3] != 0 || c[4] != 1 || first < end || last > limit || last < first ||
				(first != limit && first%skyClusterIndices != 0) || (last != limit && last%skyClusterIndices != 0) {
				t.Fatalf("mask %08b invalid or unordered command %v", tc.mask, c)
			}
			end = last
			for j := first; j < last; j += skyClusterIndices {
				covered |= 1 << (j / skyClusterIndices)
			}
		}
		// Compare with independently trimming each fixed-width half.
		var original uint32
		for base := 0; base < tc.n; base += rootTile {
			lo, hi := base, base+rootTile
			for lo < hi && tc.mask&(1<<lo) == 0 {
				lo++
			}
			for hi > lo && tc.mask&(1<<(hi-1)) == 0 {
				hi--
			}
			original += uint32(hi - lo)
		}
		if covered&uint32(tc.mask) != uint32(tc.mask) || uint32(bits.OnesCount32(covered)) > original {
			t.Fatalf("mask %08b covered %08b, previous budget %d", tc.mask, covered, original)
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

func TestStageRootDepthFeedback(t *testing.T) {
	g := &GPUDevice{}
	p := &g.geometry.depthPyramid
	f := &p.frames[0]
	s := &p.schedule
	var stats StaticInstanceStats
	key := depthKey{view: &RenderView{}, width: 725, height: 503}
	// One short job then a pair of commands. Missing the second output
	// would make a completely open view look like a high rejection rate.
	const step = skyClusterIndices * rootTile
	jobs := []uint32{0, 0, 0, 3, 0, 0, 5, 0, 0, 2 * step, 0, 0}
	words := make([]uint32, 15)
	words[0], words[5], words[10] = 3, step, step
	g.geometry.compute.frames[0].words = words
	sample := func(submit bool) {
		t.Helper()
		if s.bypass(key) {
			t.Fatal("unexpected bypass")
		}
		s.trackRoots(f, jobs, &stats)
		f.key, f.recorded = key, true
		if submit {
			p.submitted(g)
		}
		p.beginFrame(g)
		if len(f.feedback.roots) != 0 {
			t.Fatal("retained feedback from a previous frame")
		}
	}
	sample(false)
	if s.poor != 0 {
		t.Fatal("unsubmitted commands changed the schedule")
	}
	for range poorSamples {
		sample(true)
	}
	for range probeDelay {
		if !s.bypass(key) {
			t.Fatal("unproductive Stage split did not back off")
		}
	}
	words[10] = 0
	sample(true)
	if s.cooling || stats.DepthProbes != 1 || s.bypass(key) {
		t.Fatal("strong occlusion did not restore Stage depth testing")
	}
}
