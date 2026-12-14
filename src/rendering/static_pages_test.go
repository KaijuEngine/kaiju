package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
	vk "kaijuengine.com/rendering/vulkan"
)

func pageFixture(t *testing.T, count int) *StaticInstances {
	t.Helper()
	mesh := NewMesh("paged", testVerts(), []uint32{0, 1})
	models := make([]matrix.Mat4, count)
	for i := range models {
		models[i] = matrix.Mat4Identity()
		models[i][12] = matrix.Float(i + 1)
	}
	bounds := geometry.NewAABB(matrix.Vec3Zero(), matrix.Vec3{3, 4, 0})
	base, err := NewSpatiallyOrderedLOD(mesh, models, bounds, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return base
}

func TestStaticCasterTestInvalidation(t *testing.T) {
	base := pageFixture(t, 65)
	cut := staticCasterCut{light: matrix.Mat4Identity(), area: shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}}
	var test staticCasterTest
	test.resolve(base.index, cut)
	if test.culled {
		t.Fatal("full shadow map rejected intersecting placements")
	}
	cut.light[12] = 100
	test.resolve(base.index, cut)
	test.resolve(base.index, cut)
	if !test.culled {
		t.Fatal("translated map reused the previous result")
	}
	other, err := scene_visibility.Build([]scene_visibility.Placement{{Center: matrix.Vec3{-100, 0, 0}, Extent: matrix.Vec3One()}})
	if err != nil {
		t.Fatal(err)
	}
	test.resolve(other, cut)
	if test.culled {
		t.Fatal("a different index reused the previous rejection")
	}
}

func TestStaticPageTransfers(t *testing.T) {
	var local, headers [2]geometryBlock
	var transfers staticPageTransfers
	var leaders [3]staticInstanceFrame
	for i := range leaders {
		f := &leaders[i]
		f.block = &headers[0]
		f.header.offset = vk.DeviceSize(512 * i)
		f.chunk = &staticInstanceChunk{resident: &local[i%2]}
		f.chunk.output.offset = vk.DeviceSize(4096 * i)
		f.chunk.template.Words = []uint32{8, 80, 80, 41, 1}
		if i > 0 {
			f.chunk.latest = f
		}
		f.relist = i == 2
	}
	queueHeaders := func() {
		transfers = transfers[:0]
		for i := range leaders {
			transfers.header(&leaders[i])
		}
	}
	queueHeaders()
	if len(transfers) != 2 || transfers[0].src != &headers[0] || transfers[0].dst != &local[0] ||
		!slices.Equal(transfers[0].regions, []vk.BufferCopy{
			{Size: 352}, {SrcOffset: 1024, DstOffset: 8192, Size: 352},
		}) || !slices.Equal(transfers[1].regions, []vk.BufferCopy{
		{SrcOffset: 512, DstOffset: 4096, Size: 320},
	}) {
		t.Fatalf("incorrect initial, persistent or changed header upload: %+v", transfers)
	}
	follower := staticInstanceFrame{block: &headers[1], header: staticSlice{offset: 256}}
	other := staticInstanceFrame{block: &headers[0], header: staticSlice{offset: 1536}}
	queueCounts := func() {
		transfers = transfers[:0]
		leaders[2].follower, follower.follower = &follower, &other
		for i := range leaders {
			transfers.counts(&leaders[i])
		}
	}
	queueCounts()
	const at = 42 * 4
	if len(transfers) != 3 || transfers[0].src != &local[0] || transfers[0].dst != &headers[0] ||
		!slices.Equal(transfers[0].regions, []vk.BufferCopy{
			{SrcOffset: at, DstOffset: at, Size: 20},
			{SrcOffset: 8192 + at, DstOffset: 1024 + at, Size: 20},
			{SrcOffset: 8192 + at, DstOffset: 1536 + at, Size: 20},
		}) || transfers[2].dst != &headers[1] ||
		!slices.Equal(transfers[2].regions, []vk.BufferCopy{
			{SrcOffset: 8192 + at, DstOffset: 256 + at, Size: 20},
		}) || leaders[2].follower != nil || follower.follower != nil {
		t.Fatalf("wrong readback order, fan-out or offsets: %+v", transfers)
	}
	if n := testing.AllocsPerRun(100, func() {
		queueHeaders()
		queueCounts()
	}); n != 0 {
		t.Fatalf("warm transfers allocated %g times", n)
	}
}

func TestStaticArenaReuseAfterFence(t *testing.T) {
	g := &GPUDevice{}
	g.PhysicalDevice.Properties.Limits.MinStorageBufferOffsetAlignment = 256
	a := &g.static.pages.arena
	device := &geometryBlock{free: []geometrySpan{{0, 4096}}}
	header := &geometryBlock{free: []geometrySpan{{0, 4096}}}
	a.local, a.mapped = []*geometryBlock{device}, []*geometryBlock{header}
	first, second := a.reserve(g, 270, false), a.reserve(g, 8, false)
	h := a.reserve(g, 8, true)
	if first.size != 512 || second.offset != 512 || second.block != device || h.offset != 0 || h.block != header {
		t.Fatalf("bad placement suballocation %+v %+v %+v", first, second, h)
	}
	a.retire(first)
	a.retire(h)
	for range maxFramesInFlight - 1 {
		a.advance(g)
	}
	if device.free[0].start != 768 || header.free[0].start != 256 {
		t.Fatal("range reused before fence")
	}
	a.advance(g)
	if a.reserve(g, 270, false) != first || a.reserve(g, 8, true) != h {
		t.Fatal("retired ranges were not reused")
	}
	if n := testing.AllocsPerRun(100, func() {
		a.retire(first)
		for range maxFramesInFlight {
			a.advance(g)
		}
		first = a.reserve(g, 270, false)
	}); n != 0 {
		t.Fatalf("warmed arena allocated %g", n)
	}
}

func TestStaticArenaReclaimsInBatches(t *testing.T) {
	g := &GPUDevice{}
	a := &g.static.pages.arena
	// Two fully consumed slabs. Return the first one to the device only
	// after the final range is safe. Keep the second slab available.
	const n = 300
	b := &geometryBlock{capacity: n * 64}
	spare := &geometryBlock{capacity: 64}
	a.local = []*geometryBlock{b, spare}
	g.static.pages.stats.ArenaBytes = b.capacity + spare.capacity
	for i := range n {
		a.retire(staticSlice{block: b, offset: 64 * vk.DeviceSize(i), size: 64})
	}
	for range maxFramesInFlight {
		a.advance(g)
	}
	if len(a.local) != 2 || len(b.free) != 1 || b.free[0].size != 256*64 {
		t.Fatal("unbounded or premature reclamation")
	}
	for range maxFramesInFlight {
		a.advance(g)
	}
	if len(a.local) != 1 || a.local[0] != spare || g.static.pages.stats.ArenaBytes != 64 {
		t.Fatal("unused slab retained")
	}
}

func TestPagedOutputSize(t *testing.T) {
	for _, stride := range []uint32{16, 18, 32} {
		const capacity, header = 4096, 256
		words := []uint32{0, 0, 0, 0, 0, 0, 0, 0, header, stride}
		v := staticPageView{}
		if v.outputBytes(words, capacity) != 4*(header+capacity*int(stride)) {
			t.Fatal("legacy stream must reserve its full record stride")
		}
		v.compact = true
		if v.outputBytes(words, capacity) != 4*(header+capacity) || words[9] != stride {
			t.Fatal("compact output must reserve one word per candidate without changing the header stride")
		}
	}
}

func TestStaticPageBandSelection(t *testing.T) {
	base := pageFixture(t, 131)
	far, err := base.NewPagedBand(0, 5)
	if err != nil {
		t.Fatal(err)
	}
	near, err := base.NewPagedBand(5, 0)
	if err != nil {
		t.Fatal(err)
	}
	part := PrepareStaticSection(NewMesh("leaves", testVerts(), []uint32{0, 1}), false).Place(far)
	part.mesh.pendingIndexes = slices.Repeat([]uint32{0, 1, 0}, 4096)
	if part.EnableRangeCulling() {
		t.Fatal("paged GPU output cannot hold CPU range commands")
	}
	if part.pages != far.pages || part.pages == near.pages || part.mesh == base.mesh ||
		part.index != base.index || &part.models[0] != &near.models[0] || &part.packed[0].Words[0] != &near.packed[0].Words[0] {
		t.Fatal("expected one source, independent bands, and shared selection across sections")
	}
	selectPages := func() {
		near.ResetPages()
		near.IncludePages(0, 96, true)
		far.ResetPages()
		far.IncludePages(32, 32, true)
		far.IncludePages(64, 32, true)
		far.IncludePages(96, 32, false)
		far.IncludePages(128, 3, true)
	}
	selectPages()
	p := &part.pages.chunks[0]
	if p.camera.count != 99 || !slices.Equal(p.camera.spans, []scene_visibility.Range{{First: 1, Count: 4}}) ||
		p.shadow.count != 67 || !slices.Equal(p.shadow.spans, []scene_visibility.Range{{First: 1, Count: 2}, {First: 4, Count: 1}}) {
		t.Fatalf("unexpected camera or caster selection %+v", p)
	}
	// Both candidate lists include distances 33 through 96. The exact LOD
	// test assigns distance 64 (five pixels) to the near band alone.
	hits := make([]int, len(base.models))
	for _, band := range []*StaticInstances{part, near} {
		d := scene_visibility.DetailBand{PixelScale: 64, MinPixels: band.minPixels, MaxPixels: band.maxPixels}
		for _, span := range band.pages.chunks[0].camera.spans {
			for i := int(span.First) * 32; i < min(len(hits), int(span.First+span.Count)*32); i++ {
				if band.index.InBand(uint32(i), d) {
					hits[i]++
					if (band == near) != (i < 64) {
						t.Fatalf("wrong detail band at distance %d", i+1)
					}
				}
			}
		}
	}
	for i, n := range hits {
		if n != 1 {
			t.Fatalf("placement %d selected %d times", i, n)
		}
	}
	if got := testing.AllocsPerRun(100, selectPages); got != 0 {
		t.Fatalf("reselecting pages allocated %g objects", got)
	}
	version := p.camera.version
	far.ResetPages()
	if p.camera.version == version || p.camera.count != 0 || len(p.camera.spans)+len(p.shadow.spans) != 0 ||
		p.shadow.count != 0 || near.pages.chunks[0].camera.count != 96 {
		t.Fatal("reset failed to invalidate the shared section or changed another band")
	}
}

func TestStaticPageChunkBoundary(t *testing.T) {
	// Reproduce a storage split without allocating a full 96 MiB batch.
	base := pageFixture(t, 99)
	for _, n := range []int{64, 35} {
		chunk := pageFixture(t, n)
		if err := chunk.packStaticSource(); err != nil {
			t.Fatal(err)
		}
		base.packed = append(base.packed, chunk.packed...)
	}
	band, err := base.NewPagedBand(0, 12)
	if err != nil {
		t.Fatal(err)
	}
	band.ResetPages()
	band.IncludePages(32, 67, true)
	a, b := band.pages.chunks[0], band.pages.chunks[1]
	if a.camera.count != 32 || a.shadow.count != 32 || b.camera.count != 35 || b.shadow.count != 35 ||
		!slices.Equal(a.camera.spans, []scene_visibility.Range{{First: 1, Count: 1}}) ||
		!slices.Equal(b.camera.spans, []scene_visibility.Range{{First: 0, Count: 2}}) {
		t.Fatalf("incorrect local leaf offsets after chunk split: %+v %+v", a, b)
	}
	for _, r := range [][2]int{{0, 0}, {33, 32}, {32, 31}, {32, 68}, {0, 32}} {
		band.ResetPages()
		band.IncludePages(0, 32, false)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted invalid range %v", r)
				}
			}()
			band.IncludePages(r[0], r[1], false)
		}()
	}
}

func TestStaticPagePromotionBudget(t *testing.T) {
	base := pageFixture(t, 131)
	band, err := base.NewPagedBand(0, 12)
	if err != nil {
		t.Fatal(err)
	}
	band.ResetPages()
	band.IncludePages(0, 131, true)
	list := &band.pages.chunks[0]
	p := &staticPageSource{batch: base.packed[0], loaded: make([]bool, 5)}
	c := staticPageCache{}
	var ids [5]uint32
	const full = 4 * (10 + 32*(6+16))
	const partial = 4 * (10 + 3*(6+16))
	// Simulate a submitted transfer and the next frame without a device.
	next := func() {
		p.copies = p.copies[:0]
		c.pending = c.pending[:0]
		c.stats = StaticPageStats{ResidentBytes: c.stats.ResidentBytes}
	}
	// A previous view populated the middle of the requested range.
	var previous staticLeafList
	previous.include(64, 32)
	if n, retry := c.selectLeaves(p, &previous, ids[:]); n != 1 || retry || ids[0] != 2 || c.stats.UploadedBytes != full {
		t.Fatalf("unexpected initial promotion: %+v", c.stats)
	}
	next()
	// Two full leaves and the short tail fit. Leaf 3 uses host memory.
	c.stats.UploadedBytes = StaticPageUploadBudget - 2*full - partial
	want := [5]uint32{0, 1, 2, 3 | (1 << 31), 4}
	for _, view := range []*staticLeafList{&list.camera, &list.shadow} {
		n, retry := c.selectLeaves(p, view, ids[:])
		if n != len(ids) || !retry || ids != want {
			t.Fatalf("wrong mixed-source selection %x, n=%d retry=%v", ids, n, retry)
		}
		if c.stats.UploadedBytes != StaticPageUploadBudget || p.bytes != 3*full+partial || c.stats.ResidentBytes != p.bytes ||
			len(c.pending) != 1 || c.pending[0] != p || len(p.copies) != 6 {
			t.Fatalf("budget exceeded or duplicate camera/shadow copies: %+v, %d commands", c.stats, len(p.copies))
		}
	}
	if c.stats.ListBytes != 2*len(ids)*4 || c.stats.FallbackLeaves != 2 {
		t.Fatalf("missing per-view traffic: %+v", c.stats)
	}
	// Device and host use identical word offsets. Never copy a resident
	// or budget-deferred leaf, nor padding at the end of the final one.
	w := p.batch.Words
	records, boxes, matrices := w[1], w[w[1]], w[7]
	for i, pair := range [][2]uint32{
		{records, 20}, {boxes, 64 * 6}, {matrices, 64 * 16},
		{records + 40, 10}, {boxes + 128*6, 3 * 6}, {matrices + 128*16, 3 * 16},
	} {
		r := p.copies[i]
		if r.SrcOffset != r.DstOffset || uint64(r.SrcOffset) != uint64(pair[0])*4 || uint64(r.Size) != uint64(pair[1])*4 {
			t.Fatalf("region %d = %+v, want word offset and count %v", i, r, pair)
		}
	}
	next()
	want[3] = 3
	n, retry := c.selectLeaves(p, &list.camera, ids[:])
	if n != len(ids) || retry || ids != want || len(p.copies) != 3 || c.stats.UploadedBytes != full || c.stats.ResidentBytes != 4*full+partial {
		t.Fatalf("retry did not promote only the deferred leaf: %x %+v", ids, c.stats)
	}
	next()
	if allocs := testing.AllocsPerRun(100, func() { c.selectLeaves(p, &list.camera, ids[:]) }); allocs != 0 {
		t.Fatalf("resident selection allocated %g objects", allocs)
	}
	if c.stats.UploadedBytes != 0 || c.stats.FallbackLeaves != 0 || len(c.pending) != 0 || len(p.copies) != 0 {
		t.Fatalf("resident leaves uploaded again: %+v", c.stats)
	}
}
