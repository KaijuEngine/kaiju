package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestSkylightUpdates(t *testing.T) {
	var world skyWorld
	s := lighting.SkyPreset("balanced")
	s.Interval = 3
	// A huge sloped surface should not fill its entire bounds.
	verts := []Vertex{{Position: matrix.Vec3{-100, -50, -100}}, {Position: matrix.Vec3{100, 50, -100}}, {Position: matrix.Vec3{0, 0, 100}}}
	var ids []uint32
	for range 4097 {
		ids = append(ids, 0, 1, 2)
	}
	m := NewMesh("roof", verts, ids)
	o := skyObject{m, matrix.Mat4Identity(), m.bounds, false}
	scene := skyScene{objects: []skyObject{o}}
	update := func(frame uint64) { world.update(&scene, matrix.Vec3Zero(), s, frame, 0) }
	update(1)
	count := func() int {
		n := 0
		for _, d := range world.combined[0].Density {
			if d != 0 {
				n++
			}
		}
		return n
	}
	if n := count(); n == 0 || n > 32*32 {
		t.Fatalf("bad surface coverage %d", n)
	}
	scene.objects = nil
	update(2)
	if count() == 0 {
		t.Fatal("interval ignored")
	}
	update(4)
	if count() != 0 {
		t.Fatal("stale occupancy")
	}
	rev := world.revision
	if a := testing.AllocsPerRun(20, func() { update(world.last + 3) }); a != 0 || world.revision != rev {
		t.Fatal("idle update", a)
	}
	s.Mode = "static"
	update(100)
	scene.objects = []skyObject{o}
	update(110)
	if count() != 0 {
		t.Fatal("frozen field changed")
	}
	world.update(&scene, matrix.Vec3Zero(), s, 111, 1)
	if count() == 0 {
		t.Fatal("invalidation ignored")
	}
}

func TestSkyPatchAndRecenter(t *testing.T) {
	s := lighting.SkyPreset("balanced")
	var cache skyCache
	scene := skyScene{}
	object := func(x float32) skyObject {
		return skyObject{mesh: &Mesh{}, box: geometry.AABB{Center: matrix.NewVec3(x, 2, 0), Extent: matrix.Vec3One()}}
	}
	scene.objects = append(scene.objects, object(0), object(.5))
	scene.objects[1].thin = true
	cache.update(&scene, matrix.Vec3{}, s, 1, 0)
	scene.objects[0] = object(4)
	cache.update(&scene, matrix.Vec3{}, s, 2, 0)
	var fresh skyWorld
	fresh.update(&scene, matrix.Vec3{}, s, 2, 0)
	for i := range cache.combined {
		if !slices.Equal(cache.combined[i].Density, fresh.combined[i].Density) {
			t.Fatal("patch did not match full rebuild")
		}
	}
	for range 32 {
		scene.objects = append(scene.objects, object(10))
	}
	eye := matrix.Vec3{8, 0, 0}
	cache.update(&scene, eye, s, 3, 0)
	if !cache.pending {
		t.Fatal("cut blocked renderer")
	}
	scene.begin()
	cache.update(&scene, eye, s, 4, 1)
	if cache.pending || cache.combined[0].Grid != s.Grid(eye, 0) || slices.Max(cache.combined[0].Density) != 0 {
		t.Fatal("obsolete work survived explicit invalidation")
	}
}
