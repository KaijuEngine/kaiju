//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/scene_visibility"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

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
	g := directGeometry{pages: make(map[*geometryPage]*directPage)}
	s := vg.Settings{MemoryBudgetMiB: 3, UploadBudgetMiB: 1}
	g.begin(s)
	add := func() *directPage {
		p := &directPage{mesh: &d3d12.Mesh{}, key: &geometryPage{}, size: 1 << 20, last: g.frame}
		p.node = g.lru.PushBack(p)
		g.pages[p.key] = p
		g.used += p.size
		return p
	}
	first, second, third := add(), add(), add()
	g.begin(s)
	g.touch(first)
	g.touch(first)
	if g.pinned != first.size {
		t.Fatal("duplicate references charged against budget")
	}
	s.MemoryBudgetMiB = 2
	g.begin(s)
	if g.pages[second.key] != nil || g.pages[first.key] != first || g.pages[third.key] != third || g.used != 2<<20 || g.generation != 1 || g.evictions != 1 {
		t.Fatal("budget reduction did not evict the oldest page")
	}
	for range 120 {
		g.begin(s)
		g.touch(first)
	}
	if g.pages[first.key] != first || len(g.pages) != 1 || g.lru.Len() != 1 || g.evictions != 2 {
		t.Fatal("unused pages failed to expire")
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
