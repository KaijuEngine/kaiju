package tinybvh

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestIntersectFront(t *testing.T) {
	// Only the last lane is front-facing. The seven nearer back faces
	// cannot shorten a one-sided query, even within the same SIMD block.
	var verts []matrix.Vec3
	for i := range 8 {
		z := matrix.Float(8 - i)
		a, b, c := matrix.Vec3{-1, -1, z}, matrix.Vec3{1, -1, z}, matrix.Vec3{0, 1, z}
		if i != 7 {
			b, c = c, b
		}
		verts = append(verts, a, b, c)
	}
	r := Ray{Origin: matrix.Vec3{0, 0, 10}, Direction: matrix.Vec3{0, 0, -2}, Limit: 5}
	for _, layout := range []Layout{Binary, Wide4, Wide8} {
		b, err := New(verts, nil, Options{Layout: layout, LeafSize: 8})
		if err != nil {
			t.Fatal(err)
		}
		for _, mirrored := range []bool{false, true} {
			want := uint32(7)
			if mirrored {
				want = 0
			}
			h, ok := b.IntersectFront(r, mirrored)
			if !ok || h.Prim != want || h.T != 1+matrix.Float(want)/2 {
				t.Fatalf("layout %d mirrored %t: %+v, %t", layout, mirrored, h, ok)
			}
			short := r
			short.Limit = h.T
			if _, ok := b.IntersectFront(short, mirrored); ok {
				t.Fatal("hit beyond open interval")
			}
		}
		if h, ok := b.Intersect(r); !ok || h.Prim != 0 {
			t.Fatal("two-sided traversal changed")
		}
	}
}

func TestBoundsPairClosed(t *testing.T) {
	a := Bounds{matrix.Vec3{-1, 0, -1}, matrix.Vec3{1, 1, 1}}
	b := Bounds{matrix.Vec3{0, -1, -4}, matrix.Vec3{1, 1, -4}}
	r := Ray{Direction: matrix.Vec3{0, 0, -2}, Limit: 2}
	x, okX, y, okY := r.BoundsPair(a, b)
	if x != 0 || !okX || y != 2 || !okY {
		t.Fatalf("inside and endpoint: %v %t %v %t", x, okX, y, okY)
	}
	r.Origin[0] = -.5
	if _, l, _, r := r.BoundsPair(a, b); !l || r {
		t.Fatal("parallel slab")
	}
}
