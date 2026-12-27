//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/scene_visibility"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type indexedPageDB struct {
	*assets.MockDatabase
	files map[string][]byte
	reads int
}

func (d *indexedPageDB) AssetSize(key string) (int, bool) {
	data, ok := d.files[key]
	return len(data), ok
}

func (d *indexedPageDB) Read(key string) ([]byte, error) {
	d.reads++
	return d.MockDatabase.Read(key)
}

func TestDirectGeometryPreflight(t *testing.T) {
	a := selectionFixture(t).virtual
	files := map[string][]byte{}
	a.h.ArchiveEntries("test", 0, a.vertices, func(key string, page []byte) { files[key] = page })
	db := &indexedPageDB{MockDatabase: assets.NewMockDB(files), files: files}
	archive, err := vg.OpenArchiveMesh(db, "test")
	if err != nil || archive == nil {
		t.Fatal("opening test mesh", err)
	}
	a.archive = archive
	var g directGeometry
	g.begin(new(GPUDevice), 0, vg.DefaultSettings())
	payload := 4*int(unsafe.Sizeof(d3d12.Vertex{})) + 6*4
	g.remaining = payload - 1
	db.reads = 0
	if page, err := g.page(nil, a, 0); err != nil || page != nil || db.reads != 0 || g.blocked {
		t.Fatal("read an over-budget page or blocked later uploads")
	}
	// Once a page fits, a bad index must be reported by the decoder.
	data := files[".vg/test/0/0"]
	data[len(data)-1] = 255
	g.remaining = payload
	if page, err := g.page(nil, a, 0); err == nil || page != nil || db.reads != 1 {
		t.Fatal("payload validation was skipped for an eligible page")
	}
}

func TestDirectCutReuse(t *testing.T) {
	key := directCutKey{asset: &virtualMesh{}, roots: &d3d12.Mesh{}, stride: mat4Size + vec4Size, limit: 1, instance: true}
	records := make([]byte, key.stride*2)
	c := directCut{key: key, generation: 3, models: make([]matrix.Mat4, 2)}
	for i := range c.models {
		model := matrix.Mat4Identity()
		model[12] = matrix.Float(i)
		c.models[i] = model
		m := packMat4(model)
		copy(records[i*key.stride:], unsafe.Slice((*byte)(unsafe.Pointer(&m)), mat4Size))
	}
	records[mat4Size] = 3
	if !c.matches(key, 3, records) {
		t.Fatal("material change should retain the cut")
	}
	if testing.AllocsPerRun(100, func() {
		if !c.matches(key, 3, records) {
			t.Fatal("cache miss")
		}
	}) != 0 {
		t.Fatal("reusing a cut allocated")
	}
	for _, edit := range []func(*directCutKey){
		func(k *directCutKey) { k.roots = &d3d12.Mesh{} },
		func(k *directCutKey) { k.asset = &virtualMesh{} },
		func(k *directCutKey) { k.limit++ },
		func(k *directCutKey) { k.proj.eye[0]++ },
		func(k *directCutKey) { k.proj.frustum.Planes[1].Dot++ },
		func(k *directCutKey) { k.instance = false },
		func(k *directCutKey) { k.stride++ },
	} {
		changed := key
		edit(&changed)
		if c.matches(changed, 3, records) {
			t.Fatal("reused a changed selection")
		}
	}
	if c.matches(key, 4, records) || c.matches(key, 3, records[:key.stride]) {
		t.Fatal("accepted stale geometry addresses or instance count")
	}
	c.pending = 1
	if c.matches(key, 3, records) {
		t.Fatal("suppressed pending page retry")
	}
	c.pending = 0
	clear(records[key.stride:])
	if c.matches(key, 3, records) {
		t.Fatal("ignored changed model")
	}
}

func TestDirectGeometryLRU(t *testing.T) {
	device := new(GPUDevice)
	g := directGeometry{pages: make(map[*geometryPage]*directPage)}
	s := vg.Settings{MemoryBudgetMiB: 3, UploadBudgetMiB: 1}
	g.begin(device, 0, s)
	add := func() *directPage {
		p := &directPage{mesh: &d3d12.Mesh{}, key: &geometryPage{}, size: 1 << 20, last: g.frame}
		p.node = g.lru.PushBack(p)
		g.pages[p.key] = p
		g.used += p.size
		return p
	}
	first, second, third := add(), add(), add()
	g.begin(device, 1, s)
	g.touch(first)
	g.touch(first)
	if g.pinned != first.size {
		t.Fatal("duplicate references charged against budget")
	}
	s.MemoryBudgetMiB = 2
	g.begin(device, 0, s)
	if g.pages[second.key] != nil || g.pages[first.key] != first || g.pages[third.key] != third || g.used != 2<<20 || g.generation != 1 || g.evictions != 1 {
		t.Fatal("budget reduction did not evict the oldest page")
	}
	for range 120 {
		g.begin(device, int(g.frame%2), s)
		g.touch(first)
	}
	if g.pages[first.key] != first || len(g.pages) != 1 || g.lru.Len() != 1 || g.evictions != 2 {
		t.Fatal("unused pages failed to expire")
	}
	g.close()
}

func TestDirectGeometryFlushAndRetirement(t *testing.T) {
	device := new(GPUDevice)
	var g directGeometry
	s := vg.Settings{MemoryBudgetMiB: 2, UploadBudgetMiB: 1}
	a := selectionFixture(t).virtual
	root := a.pages[1]
	g.begin(device, 0, s)
	p := g.install(&a.pages[0], new(d3d12.Mesh), 1000, 65536)
	g.cuts = []directCut{{pins: []*directPage{p}}}
	g.nextCut = 1
	g.publish(device)
	if got := device.GeometryStreamingStats(); got != (GeometryStreamingStats{Frame: 1, ResidentPages: 1, UploadedPages: 1, UploadedBytes: 1000, PoolBytes: 65536}) {
		t.Fatalf("unexpected upload stats: %+v", got)
	}
	device.passes.shadowCache[0].frame = 1
	device.RequestGeometryFlush()
	if len(g.pages) != 1 {
		t.Fatal("immediate flush")
	}
	g.begin(device, 1, s)
	if p, err := g.page(nil, a, 0); p != nil || err != nil {
		t.Fatal("cold frame admitted detail")
	}
	g.publish(device)
	if got := device.GeometryStreamingStats(); got != (GeometryStreamingStats{Frame: 2, Flushed: true, FlushedPages: 1, RetiringBytes: 65536}) ||
		device.geometry.flushRequested || g.nextCut != 0 || len(g.cuts) != 0 || device.passes.shadowCache[0].frame != 0 || root != a.pages[1] {
		t.Fatalf("stale detail or changed roots: %+v", got)
	}
	g.begin(device, 0, s)
	g.publish(device)
	if got := device.GeometryStreamingStats(); got != (GeometryStreamingStats{Frame: 3, RetiringBytes: 65536}) || !g.blocked {
		t.Fatalf("released on other slot's fence: %+v", got)
	}
	g.begin(device, 1, s)
	g.publish(device)
	if got := device.GeometryStreamingStats(); got != (GeometryStreamingStats{Frame: 4}) || g.blocked {
		t.Fatalf("did not reclaim flushed detail: %+v", got)
	}
}

func TestDirectGeometryPressure(t *testing.T) {
	device := new(GPUDevice)
	var g directGeometry
	s := vg.Settings{MemoryBudgetMiB: 2, UploadBudgetMiB: 1}
	a := selectionFixture(t).virtual
	g.begin(device, 0, s)
	old := g.install(new(geometryPage), new(d3d12.Mesh), 1<<20, 1<<20)
	g.begin(device, 1, s)
	pinned := g.install(new(geometryPage), new(d3d12.Mesh), 1<<20, 1<<20)
	g.begin(device, 0, s)
	g.touch(pinned)
	if p, err := g.page(nil, a, 0); p != nil || err != nil {
		t.Fatal("reused memory before its fence")
	}
	g.publish(device)
	if got := device.GeometryStreamingStats(); got != (GeometryStreamingStats{Frame: 3, ResidentPages: 1, EvictedPages: 1, PoolBytes: 2 << 20}) ||
		g.pages[old.key] != nil || g.pages[pinned.key] != pinned {
		t.Fatalf("pressure stats: %+v", got)
	}
	g.begin(device, 1, s)
	g.publish(device)
	if got := device.GeometryStreamingStats(); got.PoolBytes != 2<<20 || got.EvictedPages != 0 {
		t.Fatal("premature reuse", got)
	}
	g.begin(device, 0, s)
	g.publish(device)
	if got := device.GeometryStreamingStats(); got.PoolBytes != 1<<20 || got.ResidentPages != 1 {
		t.Fatal("failed to reclaim page", got)
	}
	g.close()
}

func TestDirectStaticCache(t *testing.T) {
	models := []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity()}
	models[1][12] = 10
	mesh := NewMesh("static", testVerts(), []uint32{0, 1})
	field, err := NewStaticInstanceLOD(mesh, models, geometry.AABB{Extent: matrix.Vec3One()}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	proto := make([]byte, mat4Size+vec4Size)
	cache := directStatic{field: field, stride: len(proto)}
	key := directVisibilityKey{}
	if got := cache.placements(key, proto); len(got) != len(proto)*2 {
		t.Fatal("missing placement")
	}
	key.frustum.Planes[0] = geometry.Plane{Normal: matrix.Vec3{1}, Dot: -5}
	if got := cache.placements(key, proto); len(got) != len(proto) || readMat4(got) != models[1] {
		t.Fatal("stale frustum selection")
	}
	proto[mat4Size] = 7
	if got := cache.placements(key, proto); got[mat4Size] != 7 {
		t.Fatal("stale material data")
	}
	if testing.AllocsPerRun(100, func() { cache.placements(key, proto) }) != 0 {
		t.Fatal("cache hit allocated")
	}
	key.detail = scene_visibility.DetailBand{PixelScale: 1, MinPixels: 1}
	if got := cache.placements(key, proto); len(got) != 0 {
		t.Fatal("ignored the radial LOD band")
	}
	key.detail.Eye = matrix.Vec3{10}
	if got := cache.placements(key, proto); len(got) != len(proto) {
		t.Fatal("empty cached result did not refresh")
	}
}
