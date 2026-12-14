package rendering

import (
	"bytes"
	"slices"
	"testing"

	vg "kaijuengine.com/rendering/virtual_geometry"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestGeometryStagedOffsets(t *testing.T) {
	vertices := []Vertex{{}, {}, {}}
	vertices[0].Position[1] = 42
	indices := []uint32{2, 1, 0}
	size := geometryPageSize(len(vertices), len(indices))
	transfer := geometryTransfer{arena: &geometryBlock{mapped: make([]byte, 3*size)}}
	gpu := &geometryBlock{}
	host := geometryBlock{mapped: make([]byte, 9*size)}
	for i, dst := range []int{3 * size, 4 * size, size} {
		src := i * size
		want := host.upload(dst, vertices, indices)
		got := transfer.stage(gpu, src, dst, size, vertices, indices)
		if got != want || !bytes.Equal(host.mapped[dst:dst+size], transfer.arena.mapped[src:src+size]) {
			t.Fatalf("stage %d, first index %d want %d", i, got, want)
		}
	}
	step := vk.DeviceSize(size)
	want := []vk.BufferCopy{{SrcOffset: 0, DstOffset: 3 * step, Size: 2 * step}, {SrcOffset: 2 * step, DstOffset: step, Size: step}}
	if !slices.Equal(transfer.regions, want) {
		t.Fatalf("got regions %v want %v", transfer.regions, want)
	}
	n := testing.AllocsPerRun(100, func() {
		transfer.regions = transfer.regions[:0]
		transfer.stage(gpu, 0, size, size, vertices, indices)
		transfer.stage(gpu, size, 3*size, size, vertices, indices)
	})
	if n != 0 {
		t.Fatalf("staging allocations %g", n)
	}
}

func TestGeometryStagingBudget(t *testing.T) {
	const indices = vg.ClustersPerGroup * vg.MaxClusterTriangles * 3
	page := geometryPageSize(indices, indices)
	for _, tc := range []struct{ budget, requests, want int }{
		{page * 6, 0, 0},
		{page * 6, 3, 3 * page},
		{page*6 - 4, 6, 6*page - 4},
		{page * 6, 1 << 30, 6 * page},
	} {
		if got := geometryStagingCapacity(tc.budget, tc.requests); got != tc.want {
			t.Fatalf("staging budget %+v got %d", tc, got)
		}
	}
}

func TestGeometryDiscardFailedTransfer(t *testing.T) {
	b := &geometryBlock{}
	old := &geometryPage{block: b, offset: 0, size: 100, uploaded: 2}
	a := &geometryPage{block: b, offset: 100, size: 100, uploaded: 3}
	c := &geometryPage{block: b, offset: 200, size: 100, uploaded: 3}
	host := &geometryPage{block: &geometryBlock{mapped: make([]byte, 80)}, size: 80, uploaded: 3}
	p := geometryPool{frame: 3, uploaded: 280, stagedBytes: 200, resident: map[*geometryPage]struct{}{old: {}, a: {}, c: {}, host: {}}}
	p.discardStagedPages()
	if len(p.resident) != 2 || a.block != nil || c.block != nil || old.block != b || host.block == nil ||
		p.uploaded != 80 || p.stagedBytes != 0 || !slices.Equal(b.free, []geometrySpan{{100, 200}}) {
		t.Fatalf("unexpected rollback: %d resident, %d bytes, %v free", len(p.resident), p.uploaded, b.free)
	}
}

func TestGeometryDelayedRequestSkipsResidentPage(t *testing.T) {
	a := &virtualMesh{pages: []geometryPage{{block: &geometryBlock{}}, {failed: true}, {}}}
	var p geometryPool
	for i := range a.pages {
		p.request(a, i, 1)
	}
	if len(p.queue) != 1 || p.queue[0].group != 2 {
		t.Fatalf("queued stale page requests: %+v", p.queue)
	}
}

func TestGeometryMappedFallbackIsMeshLocal(t *testing.T) {
	a := selectionFixture(t).virtual
	b := selectionFixture(t).virtual
	a.pages[0].block = &geometryBlock{mapped: make([]byte, 256)}
	b.pages[0].block = &geometryBlock{}
	if !a.hasMappedDetail() || b.hasMappedDetail() {
		t.Fatal("only the mesh using mapped pages needs CPU lifetime tracking")
	}
	a.pages[0] = geometryPage{}
	if a.hasMappedDetail() {
		t.Fatal("evicted mapped pages kept the GPU path disabled")
	}
}

func TestGeometryIdleTransferSlot(t *testing.T) {
	g := &GPUDevice{}
	p := &g.geometry
	p.allocated, p.deviceLocalBytes = 4096, 4096
	p.uploaded, p.stagedBytes = 1024, 1024
	settings := vg.DefaultSettings()
	settings.UploadBudgetMiB = 1
	// Only slot zero has passed its fence. A budget shrink must leave the
	// larger in-flight arena in slot one intact.
	active := &geometryBlock{mapped: make([]byte, 4096)}
	inflight := &geometryBlock{mapped: make([]byte, 2<<20)}
	p.transfers[0].arena = active
	p.transfers[1].arena = inflight
	n := testing.AllocsPerRun(100, func() { p.beginFrame(g, settings) })
	if n != 0 || len(g.Painter.writtenCommands) != 0 {
		t.Fatalf("idle uploads used %g allocations and %d commands", n, len(g.Painter.writtenCommands))
	}
	if p.transfers[0].arena != active || p.transfers[1].arena != inflight ||
		p.stagedBytes != 0 || p.uploaded != 0 || p.deviceLocalBytes != p.allocated {
		t.Fatal("idle frame changed residency or reused another frame's arena")
	}
}
