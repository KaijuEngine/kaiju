// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"runtime"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestShiftResidentPlacements(t *testing.T) {
	prev := runtime.GOMAXPROCS(4)
	defer runtime.GOMAXPROCS(prev)
	var points []matrix.Vec3
	const n = rangeFaces*2 + 3
	for i := range n {
		a := matrix.Vec3{matrix.Float(i%17)*.05 - .4, matrix.Float(i%5) * .02, matrix.Float(i/17) * .12}
		points = append(points, a, a.Add(matrix.Vec3{0, 0, .2}), a.Add(matrix.Vec3{.3, 0, 0}))
	}
	mesh, err := tinybvh.New(points, nil, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ps := make([]tinybvh.Instance, 17)
	tile := &Tile{1, 1, []uint32{0xff102030}}
	mats := make([]Material, len(ps))
	for i := range ps {
		m := matrix.Mat4Identity()
		m.Translate(matrix.Vec3{matrix.Float(i%16)*.14 - 1, 0, 0})
		ps[i] = tinybvh.Instance{BLAS: mesh, Transform: m}
		mats[i] = Material{Base: tile, ORM: tile}
	}
	face := func(i, j int) Face {
		var f Face
		for k := range f.Points {
			f.Points[k] = ps[i].Transform.TransformPoint(points[3*j+k])
		}
		return f
	}
	get := func(i int) (Face, MappedFace) { return face(i/n, i%n), MappedFace{Material: i / n} }
	var s Scene
	if _, err := s.Update(ps); err != nil {
		t.Fatal(err)
	}
	var cache RigidCache
	reserve := func(n int) ([]uint32, error) { return make([]uint32, n), nil }
	for step, x := range []matrix.Float{0, 1, -2, 0, 2} {
		v, _ := Around(matrix.Vec3{x, 0, 0}, .125, 3)
		if step == 2 {
			prior := cache.volume
			bad := func(i, j int) Face { f := face(i, j); f.Points[0][0] = 1e10; return f }
			if _, err := cache.Shift(v, ps, bad); err == nil || cache.volume != prior {
				t.Fatal("published failed shift")
			}
		}
		scratch, err := cache.Shift(v, ps, face)
		if err != nil || (step > 0) != (scratch > 0) {
			t.Fatal(step, scratch, err)
		}
		if step > 0 && cache.Reused != n*16 {
			t.Fatal("duplicate placement", cache.Reused)
		}
		ref, rh, err := s.MappedTransport(n*len(ps), v, 8, 1, get, mats, reserve, Transport{MultiBounce: true})
		if err != nil {
			t.Fatal(err)
		}
		res, h, err := s.MappedRigid(n*len(ps), v, 8, 1, get, mats, reserve, Transport{MultiBounce: true}, &cache)
		if err != nil || !slices.Equal(res.Words, ref.Words) || !slices.Equal(h.Sites, rh.Sites) {
			t.Fatal(step, err)
		}
	}
	ps[0].Transform.Translate(matrix.Vec3{99, 0, 0})
	v, _ := Around(matrix.Vec3{}, .125, 3)
	if size, err := cache.Shift(v, ps, face); err != nil || size != 0 || cache.volume == v {
		t.Fatal("stale placement")
	}
}
