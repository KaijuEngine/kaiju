package rendering

import (
	"encoding/binary"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestGeometryBlockRelativeIndices(t *testing.T) {
	verts := []Vertex{{}, {}, {}}
	indices := []uint32{2, 0, 1}
	size := geometryPageSize(len(verts), len(indices))
	block := geometryBlock{mapped: make([]byte, 2*size)}
	for _, at := range []int{0, size} {
		first := int(block.upload(at, verts, indices))
		if first*4 != at+len(verts)*geometryStride || at%geometryStride != 0 {
			t.Fatal("page is not addressable from the start of the block")
		}
		for i, want := range []uint32{2, 0, 1} {
			got := binary.LittleEndian.Uint32(block.mapped[(first+i)*4:])
			if got != uint32(at/geometryStride)+want || indices[i] != want {
				t.Fatalf("bad upload at %d index %d", at, i)
			}
		}
	}
}

func TestGeometryCommandPacking(t *testing.T) {
	a := selectionFixture(t).virtual
	// Three pinned groups with two leaf clusters each. Limit a batch to
	// two commands so the last group starts a second batch.
	a.h = &vg.Hierarchy{}
	for i := range 3 {
		first := uint32(i * 6)
		a.h.Indices = append(a.h.Indices, 0, 1, 2, 2, 3, 0)
		a.h.Groups = append(a.h.Groups, vg.Group{Clusters: []vg.Cluster{
			{First: first, Count: 3, Refined: -1}, {First: first + 3, Count: 3, Refined: -1},
		}})
	}
	if err := a.h.Validate(4); err != nil {
		t.Fatal(err)
	}
	a.pages = []geometryPage{{}, {first: 6}, {first: 12}}
	s := geometryDrawState{models: []matrix.Mat4{matrix.Mat4Identity()}}
	p := geometryProjection{ortho: true, pixelScale: 1}
	pool := geometryPool{settings: vg.DefaultSettings()}
	s.selectRanges(&pool, a, p, GeometryShaded, false)
	const table = geometryHeaderWords + 3
	const out = table + 3*geometryGroupWords
	const words = out + 3*5
	f := geometryCommands{words: make([]uint32, 0, words+1)}
	c := geometryCompute{verify: true, heap: &geometryBlock{free: []geometrySpan{{0, 256}}}, nodes: make([]uint32, 64)}
	if !c.cacheHierarchy(a) || !c.cacheHierarchy(a) || len(c.spans) != 1 {
		t.Fatal("hierarchy not reused")
	}
	run := func() {
		s.indirect, s.indirectPages = s.indirect[:0], 0
		f.jobs, f.words, f.expected = f.jobs[:0], f.words[:0], f.expected[:0]
		f.feedback = f.feedback[:0]
		c.pack(&f, &s, a, p, 1, 2, nil)
	}
	run()
	if s.indirectPages != 3 || len(s.indirect) != 2 || s.indirect[0].runs != 2 || s.indirect[1].runs != 1 || len(f.expected) != 3 || len(f.words) != words {
		t.Fatalf("unexpected batch layout %+v, checks %+v", s.indirect, f.expected)
	}
	for i, check := range f.expected {
		at := uint32(table + i*geometryGroupWords)
		if check.at != uint32(out+5*i) || check.command != [5]uint32{6, 1, uint32(i * 6), 0, 0} || f.words[at+1] != check.at ||
			c.nodes[i*hierarchyGroupWords+8] != 1 || c.nodes[c.nodes[i*hierarchyGroupWords+7]+1] != 6 {
			t.Fatalf("incorrect leaf or output offsets at %d", i)
		}
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("packing allocated %g times", n)
	}
	f.words = f.words[:0:words]
	run()
	if len(s.indirect) != 0 || len(f.jobs) != 0 || len(f.words) != 0 {
		t.Fatal("must leave space for the job index or fall back to direct draws")
	}
	s.mergeDirectRanges()
	if len(s.ranges) != 1 || s.ranges[0].count != 18 {
		t.Fatal("contiguous root indices did not merge")
	}
}

func TestGeometryBatchBoundaries(t *testing.T) {
	block := &geometryBlock{}
	a, b, c := &geometryPage{}, &geometryPage{block: block}, &geometryPage{block: block}
	var s geometryDrawState
	other := &geometryPage{block: &geometryBlock{slot: 2}}
	s.ranges = []geometryRange{{page: b, count: 3, instances: 1}, {page: a, count: 6, instances: 2}, {page: other, count: 9, instances: 1}, {page: c, first: 9, count: 12, instances: 3, instance: 4}}
	var compute geometryCompute
	f := geometryCommands{words: make([]uint32, 1, 21)}
	run := func() {
		f.words = f.words[:1]
		s.indirect = s.indirect[:0]
		compute.packShadow(&f, &s, 8)
	}
	run()
	if !slices.Equal(s.indirect, []geometryIndirect{{a, 1, 1}, {c, 6, 2}, {other, 16, 1}}) ||
		!slices.Equal(f.words[1:], []uint32{6, 2, 0, 0, 0, 3, 1, 0, 0, 0, 12, 3, 9, 0, 4, 9, 1, 0, 0, 0}) {
		t.Fatalf("invalid shadow batch %+v: %v", s.indirect, f.words)
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("shadow packing allocated %g times", n)
	}
	s.ranges = []geometryRange{{page: a, count: 3}, {page: b, first: 3, count: 3}, {page: c, first: 6, count: 3, instance: 1}, {page: c, first: 9, count: 3, instance: 1, instances: 2}}
	s.mergeDirectRanges()
	if len(s.ranges) != 4 {
		t.Fatal("merged incompatible direct draws")
	}
}

func TestGeometryBatchesSharePageAddresses(t *testing.T) {
	a := selectionFixture(t).virtual
	a.pages[0] = geometryPage{block: &geometryBlock{slot: 1}, first: 21}
	s := geometryDrawState{reference: true, models: []matrix.Mat4{
		matrix.Mat4Identity(), matrix.Mat4Identity(), matrix.Mat4Identity(),
	}}
	s.models[1][14] = -100
	p := geometryProjection{pixelScale: 2, forward: matrix.Vec3{0, 0, -1}}
	s.selectRanges(&geometryPool{settings: vg.DefaultSettings()}, a, p, GeometryShaded, true)
	var c geometryCompute
	c.verify = true
	f := geometryCommands{words: make([]uint32, 1, 512)}
	run := func() {
		f.words, f.jobs, f.feedback, f.expected = f.words[:1], f.jobs[:0], f.feedback[:0], f.expected[:0]
		s.indirect = s.indirect[:0]
		if !c.pack(&f, &s, a, p, 1, 3, nil) {
			t.Fatal("batch fell back")
		}
	}
	run()
	// Three placements alternate detail, root, detail. All root commands
	// precede all detail commands even though the CPU cut is in instance order.
	table := uint32(1 + 3*(geometryHeaderWords+2))
	output := table + 2*geometryGroupWords
	if !slices.Equal(s.indirect, []geometryIndirect{{&a.pages[1], output, 3}, {&a.pages[0], output + 15, 3}}) {
		t.Fatalf("expected one multi-draw per block: %+v", s.indirect)
	}
	if len(f.expected) != 6 || len(f.jobs) != 3 || len(f.words) != int(output)+30 {
		t.Fatal("unexpected command, job or storage count")
	}
	for i, base := range f.jobs {
		if f.words[base+18] != table || f.words[base+19] != 3 {
			t.Fatal("placements did not share a table")
		}
		for j := range 2 {
			page := table + uint32(j)*geometryGroupWords
			off := output + uint32(5*i+(1-j)*15)
			check := f.expected[2*i+j]
			if check.at != off || f.words[page+1]+uint32(i)*f.words[page+2] != off {
				t.Fatalf("placement %d page %d command not at %d", i, j, off)
			}
			var want [5]uint32
			if i%2 == j {
				want = [5]uint32{uint32(6 - 3*j), 1, a.pages[j].first, 0, uint32(i)}
			}
			if check.command != want {
				t.Fatalf("placement %d page %d: got %v want %v", i, j, check.command, want)
			}
		}
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("packing placements allocated %g times", n)
	}
}

func TestGeometryArenaGrowth(t *testing.T) {
	f := geometryCommands{words: make([]uint32, 0, geometryCommandBytes/4)}
	for _, tc := range []struct {
		words  uint64
		limit  uint32
		failed bool
		want   int
	}{
		{geometryCommandBytes / 4, 16 << 20, false, geometryCommandBytes},
		{geometryCommandBytes/4 + 1, 16 << 20, false, 2 * geometryCommandBytes},
		{1 << 30, 12 << 20, false, 12 << 20},
		{1 << 30, 256 << 20, false, maxGeometryCommandBytes},
		{1 << 30, 256 << 20, true, geometryCommandBytes},
	} {
		f.growthFailed, f.demandWords = tc.failed, tc.words
		f.planCapacity(tc.limit)
		if f.growBytes != tc.want || f.demandWords != 0 || cap(f.words)*4 != geometryCommandBytes {
			t.Fatalf("demand %+v produced growth target %d", tc, f.growBytes)
		}
	}
}
