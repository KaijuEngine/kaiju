package rendering

import (
	"encoding/binary"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestGeometryIndirectCountPolicy(t *testing.T) {
	for _, tc := range []struct {
		version                          uint32
		multi, first, extension, compact bool
	}{
		{vulkan_const.ApiVersion12 - 1, true, true, true, false},
		{vulkan_const.ApiVersion12, true, true, true, true},
		{vulkan_const.ApiVersion12 + 1, true, true, true, true},
		{vulkan_const.ApiVersion12, false, true, true, false},
		{vulkan_const.ApiVersion12, true, false, true, false},
		{vulkan_const.ApiVersion12, true, true, false, false},
	} {
		var device GPUPhysicalDevice
		device.Properties.ApiVersion = tc.version
		device.Features.MultiDrawIndirect = tc.multi
		device.Features.DrawIndirectFirstInstance = tc.first
		if tc.extension {
			device.Extensions = []GPUPhysicalDeviceExtension{{Name: vulkan_const.KhrDrawIndirectCountExtensionName}}
		}
		if device.drawCountEligible() != tc.compact {
			t.Fatalf("wrong count draw eligibility for %+v", tc)
		}
	}
}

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

func TestGeometryNewShadowBlockKeepsWarmTables(t *testing.T) {
	// Simulate an extra detail block entering the cut as a page scrolls.
	// Other meshes have already warmed the device's block directory.
	h := &vg.Hierarchy{}
	for i := range 17 {
		h.Indices = append(h.Indices, 0, 1, 2)
		h.Groups = append(h.Groups, vg.Group{Clusters: []vg.Cluster{
			{First: uint32(3 * i), Count: 3, Refined: -1},
		}})
	}
	if err := h.Validate(3); err != nil {
		t.Fatal(err)
	}
	a := &virtualMesh{h: h, pages: make([]geometryPage, len(h.Groups))}
	for i := range 16 {
		a.pages[i].block = &geometryBlock{slot: i}
	}
	a.pages[16].block = a.pages[0].block
	c := geometryCompute{compact: true, outputs: make([]geometryOutput, 18)}
	f := geometryCommands{words: make([]uint32, 0, 512)}
	s := geometryDrawState{models: []matrix.Mat4{matrix.Mat4Identity()}}
	pack := func() {
		f.words, f.jobs, f.counts, f.feedback = f.words[:0], f.jobs[:0], f.counts[:0], f.feedback[:0]
		s.indirect = s.indirect[:0]
		if !c.pack(&f, &s, a, geometryProjection{ortho: true}, 1, 100, nil) {
			t.Fatal("unexpected direct fallback")
		}
	}
	pack()
	spans, counts := cap(s.indirect), cap(f.counts)
	a.pages[16].block = &geometryBlock{slot: 16}
	c.pageRevision++
	pack()
	if len(f.counts) != 17 || len(s.indirect) != 17 || cap(s.indirect) != spans || cap(f.counts) != counts {
		t.Fatal("new block reallocated a warmed shadow command table")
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
	if !slices.Equal(s.indirect, []geometryIndirect{{a, 1, 1, 0}, {c, 6, 2, 0}, {other, 16, 1, 0}}) ||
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
	if !slices.Equal(s.indirect, []geometryIndirect{{&a.pages[1], output, 3, 0}, {&a.pages[0], output + 15, 3, 0}}) {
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

func TestGeometryCompactedDraws(t *testing.T) {
	a := selectionFixture(t).virtual
	a.pages[0] = geometryPage{block: &geometryBlock{slot: 2}, first: 21}
	s := geometryDrawState{reference: true, models: []matrix.Mat4{
		matrix.Mat4Identity(), matrix.Mat4Identity(), matrix.Mat4Identity(),
	}}
	s.models[1][14] = -100
	p := geometryProjection{pixelScale: 2, forward: matrix.Vec3{0, 0, -1}}
	pool := geometryPool{settings: vg.DefaultSettings()}
	c := &pool.compute
	c.compact, c.verify = true, true
	f := &c.frames[0]
	f.words = make([]uint32, 0, 512)
	s.selectRanges(&pool, a, p, GeometryShaded, true)
	const table = 3 * (geometryHeaderWords + 2)
	const root = table + 2*geometryGroupWords
	const detail = root + 1 + 3*5
	run := func() {
		s.indirect = s.indirect[:0]
		if !c.pack(f, &s, a, p, 1, 3, nil) {
			t.Fatal("compacted job fell back")
		}
		if len(s.indirect) != 2 || s.indirect[0].countAt != root || s.indirect[1].countAt != detail ||
			f.words[table+1] != detail || f.words[table+2] != 0 || f.words[table+geometryGroupWords+1] != root ||
			f.words[root] != 0 || f.words[detail] != 0 || len(f.words) != detail+16 {
			t.Fatal("incorrect counter layout or counter not reset before reusing frame")
		}
		// Simulate completion in reverse placement order. The first instance
		// and last instance use detail, the middle one uses the pinned root.
		f.words[root], f.words[detail] = 1, 2
		copy(f.words[root+1:], []uint32{3, 1, 0, 0, 1})
		copy(f.words[detail+1:], []uint32{6, 1, 21, 0, 2, 6, 1, 21, 0, 0})
		f.submitted = true
		c.feedback(&pool, 0)
		c.beginFrame(0, maxGeometryCommandBytes)
		if s.gpuStats.CompactCommands != 3 || s.gpuStats.CompactCapacity != 6 || s.gpuStats.CompactBatches != 2 {
			t.Fatal("wrong compacted draw counts")
		}
	}
	run()
	if c.verified != 1 {
		t.Fatal("compacted commands skipped verification")
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("compacted draws allocated %g times", n)
	}
	// Only one counter fits after allowing for the three job indices.
	f.words = f.words[: 0 : root+30+1+3]
	s.indirect = s.indirect[:0]
	if !c.pack(f, &s, a, p, 1, 3, nil) || len(f.counts) != 1 || len(f.expected) != 3 ||
		len(f.compactExpected) != 1 || s.indirect[1].countAt != 0 || len(f.words)+len(f.jobs) != cap(f.words) {
		t.Fatal("mixed compacted and fixed-output jobs must fit without exceeding the arena")
	}
	c.feedback(&pool, 0)
	c.beginFrame(0, maxGeometryCommandBytes)
	s.indirect = s.indirect[:0]
	if !c.pack(f, &s, a, p, 1, 2, nil) || len(f.counts) != 0 || len(s.indirect) != 4 || len(f.expected) != 6 {
		t.Fatal("expected split fixed draws at a two-command device limit")
	}
}

func TestGeometryCompactionRejectsBadCommands(t *testing.T) {
	for _, tc := range []struct {
		name         string
		count, index uint32
	}{
		{"missing", 0, 10}, {"overflow", 2, 10}, {"wrong index", 1, 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := geometryCommands{
				words:           []uint32{0, tc.count, 3, 1, tc.index, 0, 0},
				counts:          []geometryCount{{at: 1, capacity: 1}},
				compactExpected: []geometryCheck{{1, [5]uint32{3, 1, 10, 0, 0}}},
			}
			defer func() {
				if recover() == nil {
					t.Fatal("accepted invalid commands")
				}
			}()
			f.verifyCompact()
		})
	}
}
