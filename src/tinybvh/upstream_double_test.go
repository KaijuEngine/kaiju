// Port of TinyBVH 58439efd tests/tiny_bvh_double_test.cpp.
// Jacco Bikker / Breda University of Applied Sciences (MIT).
//
// Run with -tags F64 for the original precision. The same fixtures also
// exercise the default precision and Kaiju's uint32 index representation.
package tinybvh

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestUpstreamDoubleCustomShadowRays(t *testing.T) {
	centers := [...]matrix.Vec3{{0, 0, 5}, {8, 0, 0}, {0, -7, 0}}
	const radius = 1
	var boxes [len(centers)]Bounds
	extent := matrix.NewVec3XYZ(radius)
	for i, p := range centers {
		boxes[i] = Bounds{p.Subtract(extent), p.Add(extent)}
	}
	// The analytic sphere callback assumes normalized directions.
	intersect := func(id uint32, r Ray) (matrix.Float, matrix.Float, matrix.Float, bool) {
		oc := r.Origin.Subtract(centers[id])
		b := oc.Dot(r.Direction)
		c := oc.Dot(oc) - radius*radius
		disc := b*b - c
		if disc <= 0 {
			return 0, 0, 0, false
		}
		d := -b - matrix.Sqrt(disc)
		return d, 0, 0, d > 0 && d < r.Limit
	}
	tree, err := NewCustom(boxes[:], Custom{
		Intersect: intersect,
		IsOccluded: func(id uint32, r Ray) bool {
			_, _, _, ok := intersect(id, r)
			return ok
		},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	front := Ray{Direction: matrix.Vec3{0, 0, 1}, Limit: 1e30}
	if hit, ok := tree.Intersect(front); !ok || hit.Prim != 0 || hit.T != 4 || !tree.IsOccluded(front) {
		t.Fatalf("front face: got %+v (%v), want sphere 0 at distance 4", hit, ok)
	}
	miss := Ray{Direction: matrix.Vec3{0, 1, 1}.Normal(), Limit: 1e30}
	if hit, ok := tree.Intersect(miss); ok || tree.IsOccluded(miss) {
		t.Fatalf("empty space: unexpected hit %+v or occlusion", hit)
	}
	front.Limit = 3
	if tree.IsOccluded(front) {
		t.Fatal("sphere beyond ray end occluded the ray")
	}
	for i, p := range centers {
		r := Ray{Direction: p.Normal(), Limit: 1e30}
		h, ok := tree.Intersect(r)
		if !ok || h.Prim != uint32(i) || !tree.IsOccluded(r) {
			t.Fatalf("ray toward sphere %d: expected hit and occlusion, got %+v (%v)", i, h, ok)
		}
	}
}

func TestUpstreamDoubleIndexedGeometry(t *testing.T) {
	const size = 12
	var grid [size * size]matrix.Vec3
	for j := range size {
		for i := range size {
			grid[j*size+i] = matrix.NewVec3(i, j, .05*matrix.Float((i*7+j*13)%5))
		}
	}
	indices := make([]uint32, 0, 6*(size-1)*(size-1))
	for j := range size - 1 {
		for i := range size - 1 {
			a := uint32(j*size + i)
			b, c, d := a+1, a+size, a+size+1
			indices = append(indices, a, b, c, b, d, c)
		}
	}
	soup := make([]matrix.Vec3, len(indices))
	for i, id := range indices {
		soup[i] = grid[id]
	}
	indexed, err := New(grid[:], indices, Options{})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := New(soup, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(indexed.indices) == 0 || len(plain.indices) != 0 {
		t.Fatal("incorrect indexed geometry state")
	}

	// The outer margin of the 40x40 sample grid exercises misses too.
	hits := 0
	for y := range 40 {
		for x := range 40 {
			px := -1 + matrix.Float(x)/39*(size+1)
			py := -1 + matrix.Float(y)/39*(size+1)
			ray := Ray{Origin: matrix.Vec3{px, py, -5}, Direction: matrix.Vec3{0, 0, 1}, Limit: 1e30}
			a, hitA := indexed.Intersect(ray)
			b, hitB := plain.Intersect(ray)
			if hitA != hitB || a.Prim != b.Prim || !(matrix.Abs(a.T-b.T) < 1e-9) {
				t.Fatalf("sample %d,%d: indexed %+v (%v), soup %+v (%v)", x, y, a, hitA, b, hitB)
			}
			if hitA {
				hits++
				if !(matrix.Abs(a.U-b.U) < 1e-9 && matrix.Abs(a.V-b.V) < 1e-9) {
					t.Fatalf("sample %d,%d: barycentrics differ for indexed %+v and soup %+v", x, y, a, b)
				}
			}
			if indexed.IsOccluded(ray) != hitA || plain.IsOccluded(ray) != hitA {
				t.Fatalf("sample %d,%d: occlusion disagrees with hit %v", x, y, hitA)
			}
		}
	}
	if hits == 0 || hits == 40*40 {
		t.Fatalf("expected both hits and misses, got %d hits", hits)
	}
}
