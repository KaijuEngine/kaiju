package tinybvh

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestIntersectSphere(t *testing.T) {
	quad, _ := testQuad(t, Wide4)
	for _, tt := range []struct {
		center matrix.Vec3
		radius matrix.Float
		hit    bool
	}{
		{matrix.Vec3{.75, .25, .5}, .5, true},
		{matrix.Vec3{.75, .25, .501}, .5, false},
		{matrix.Vec3{1.5, .5, 0}, .5, true},
		{matrix.Vec3{1.5, 1.5, 0}, .5, false},
		{matrix.Vec3{.25, .75, 0}, 0, true},
		{matrix.Vec3{.25, .75, 0}, -1, false},
	} {
		if got := quad.IntersectSphere(tt.center, tt.radius); got != tt.hit {
			t.Fatal(tt, got)
		}
	}
	boxes, err := NewAABB([]Bounds{{matrix.Vec3{0, 0, 0}, matrix.Vec3{1, 1, 1}}}, Options{})
	if err != nil || !boxes.IntersectSphere(matrix.Vec3{.5, .5, .5}, 0) || boxes.IntersectSphere(matrix.Vec3{2, 2, 2}, 1) {
		t.Fatal(err)
	}
	line, err := New([]matrix.Vec3{{0, 0, 0}, {1, 1, 1}, {1, 1, 1}}, nil, Options{})
	if err != nil || line.IntersectSphere(matrix.Vec3{0, 1, 1}, .25) || !line.IntersectSphere(matrix.Vec3{.5, .5, .5}, .25) {
		t.Fatal(err)
	}
}

func TestMetrics(t *testing.T) {
	a, b, c := matrix.Vec3{}, matrix.Vec3{2, 0, 0}, matrix.Vec3{0, 2, 0}
	if got := clippedArea(a, b, c, Bounds{a, matrix.Vec3{1, 1, 1}}); got != 1 {
		t.Fatal(got)
	}
	if got := clippedArea(a, b, c, Bounds{matrix.Vec3{1, 1, 0}, matrix.Vec3{2, 2, 1}}); got != 0 {
		t.Fatal(got)
	}
	tree, err := New([]matrix.Vec3{a, b, c, a, b, c}, nil, Options{LeafSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Both leaves have full overlap with the other's triangle.
	if tree.SAHCost() != 3 || matrix.Abs(tree.EPOCost()-1.58) > 1e-5 {
		t.Fatal(tree.SAHCost(), tree.EPOCost())
	}
	if (&BVH{}).EPOCost() != 0 {
		t.Fatal("empty tree")
	}
}

func TestWideRefitAndTail(t *testing.T) {
	verts, rays := referenceScene()
	for _, layout := range []Layout{Wide4, Wide8} {
		tree, err := New(verts, nil, Options{Layout: layout, LeafSize: 32})
		if err != nil {
			t.Fatal(err)
		}
		for i := range verts {
			verts[i][0] += 3
		}
		if err := tree.Refit(); err != nil {
			t.Fatal(err)
		}
		for _, r := range rays {
			closest, ok := tree.Intersect(r)
			best, want := r.Limit, false
			for j := 0; j < len(verts); j += 3 {
				if t, _, _, hit := triangleHit(r, verts[j], verts[j+1], verts[j+2]); hit && t < best {
					best, want = t, true
				}
			}
			if ok != want || ok && matrix.Abs(closest.T-best) > 1e-4 {
				t.Fatal(r, closest, ok, best, want)
			}
		}
		// Coincident bounds force blocks wider than the SIMD lane count.
		p := make([]matrix.Vec3, 0, 63)
		for range 21 {
			p = append(p, matrix.Vec3{}, matrix.Vec3{1, 0, 0}, matrix.Vec3{0, 1, 0})
		}
		if err := tree.Build(p, nil, Options{Layout: layout, LeafSize: 32}); err != nil {
			t.Fatal(err)
		}
		h, ok := tree.Intersect(Ray{Origin: matrix.Vec3{.2, .2, 1}, Direction: matrix.Vec3{0, 0, -1}, Limit: 2})
		if !ok || h.T != 1 || h.Prim >= 21 {
			t.Fatal(h, ok)
		}
	}
}
