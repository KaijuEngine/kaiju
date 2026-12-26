// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestReceiverRangeShifts(t *testing.T) {
	// Include a shared cell whose better representative is in a later
	// range, an incomplete final range and geometry near both grid edges.
	var points []matrix.Vec3
	var faces []Face
	for _, x := range []matrix.Float{0, -7.95, 7.95, .02, 16, -16, 0} {
		for i := range rangeFaces {
			a := matrix.Vec3{x, matrix.Float(i%4) * .035, matrix.Float(i/4) * .03}
			f := Face{Points: [3]matrix.Vec3{a, a.Add(matrix.Vec3{0, .04, 0}), a.Add(matrix.Vec3{0, 0, .04})}}
			faces = append(faces, f)
			points = append(points, f.Points[:]...)
		}
	}
	faces = faces[:len(faces)-1]
	tree, err := tinybvh.New(points[:3*len(faces)], nil, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var s Scene
	if _, err = s.Update([]tinybvh.Instance{{BLAS: tree, Transform: matrix.Mat4Identity()}}); err != nil {
		t.Fatal(err)
	}
	var cache RigidCache
	tile := &Tile{1, 1, []uint32{0xffff0088}}
	mats := []Material{{Base: tile, ORM: tile}}
	reserve := func(n int) ([]uint32, error) { return make([]uint32, n), nil }
	for i, eye := range []matrix.Vec3{{}, {1, 0, 0}, {-1, 0, 0}, {0, 1, -1}, {}, {0, -.5, .5}, {}} {
		pitch := matrix.Float(.5)
		if i >= 5 {
			pitch = .25
		}
		v, err := Around(eye, pitch, 2)
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		get := func(idx int) (Face, MappedFace) { calls++; return faces[idx], MappedFace{} }
		ref, rh, err := s.MappedTransport(len(faces), v, 4, 1, get, mats, reserve, Transport{})
		if err != nil {
			t.Fatal(err)
		}
		calls = 0
		grid, h, err := s.MappedRigid(len(faces), v, 4, 1, get, mats, reserve, Transport{}, &cache)
		if err != nil || !slices.Equal(grid.Words, ref.Words) || !slices.Equal(h.Sites, rh.Sites) {
			t.Fatalf("mismatch at eye %v: %v", eye, err)
		}
		if i == 1 && (calls == 0 || calls >= len(faces)) {
			t.Fatalf("expected partial recomputation, got %d of %d", calls, len(faces))
		}
		if i == 5 && calls != len(faces) {
			t.Fatal("reused across pitch change")
		}
	}
}
