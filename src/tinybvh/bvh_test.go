package tinybvh

import (
	"math"
	"sync"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func testQuad(t testing.TB, layout Layout) (*BVH, []matrix.Vec3) {
	t.Helper()
	p := []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}}
	b, err := New(p, []uint32{0, 1, 2, 0, 2, 3}, Options{Layout: layout, LeafSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	return b, p
}

func TestRayContract(t *testing.T) {
	if matrix.FloatBits == 32 && unsafe.Sizeof(Node{}) != 32 {
		t.Fatal("binary node layout")
	}
	for l := Binary; l <= Wide8; l++ {
		b, p := testQuad(t, l)
		r := Ray{Origin: matrix.Vec3{.25, .75, 2}, Direction: matrix.Vec3{0, 0, -2}, Limit: 2}
		if h, ok := b.Intersect(r); !ok || h != (Hit{1, .25, .5, 1, NoInstance}) {
			t.Fatalf("layout %d: %v %v", l, h, ok)
		}
		rays := make([]Ray, 13)
		for i := range rays {
			rays[i] = r
		}
		rays[0].Limit = 1
		rays[1].Origin[2] = 0
		rays[2].Direction = matrix.Vec3{}
		rays[3].Origin[0] = matrix.Float(math.NaN())
		rays[4].Direction = matrix.Vec3{1, 0, 0}
		rays[5].Origin[0] = 0
		rays[6].Origin[0] = 1.01
		rays[7].Direction[2] = 2
		rays[8].Origin[2] = -1
		rays[8].Direction[2] = 1
		rays[9].Limit = 0
		rays[10].Origin = matrix.Vec3{1, 1, 2}
		rays[11].Origin = matrix.Vec3{0, 0, 2}
		rays[12].Limit = matrix.Float(math.Inf(1))
		want := []bool{false, true, false, false, false, true, false, false, true, false, true, true, true}
		hits := make([]Hit, len(rays))
		occ := make([]bool, len(rays))
		if b.IntersectBundle(rays, hits[:3]) != -1 || b.IsOccludedBundle(rays, occ[:3]) != -1 {
			t.Fatal("short output")
		}
		if b.IntersectBundle(rays, hits) != 6 || b.IsOccludedBundle(rays, occ) != 6 {
			t.Fatalf("layout %d hits=%v occlusion=%v", l, hits, occ)
		}
		for i, ray := range rays {
			h, ok := b.Intersect(ray)
			if ok != want[i] || occ[i] != ok || ok != b.IsOccluded(ray) || ok && h.T != hits[i].T || !ok && hits[i].Prim != NoInstance {
				t.Fatalf("layout %d ray %d hit=%v ok=%v packet=%v", l, i, h, ok, hits[i])
			}
		}
		for i := range p {
			p[i][2] = 1
		}
		if err := b.Refit(); err != nil {
			t.Fatal(err)
		}
		h, ok := b.Intersect(r)
		if !ok || h.T != .5 || h.Prim != 1 {
			t.Fatalf("layout %d refit %v", l, h)
		}
		if err := b.Build(p, []uint32{0, 1, 99}, Options{}); err == nil {
			t.Fatal("bad index")
		}
		if got, _ := b.Intersect(r); got != h {
			t.Fatal("failed build modified tree")
		}
	}
}

func TestInstancing(t *testing.T) {
	for layout := Binary; layout <= Wide8; layout++ {
		mesh, _ := testQuad(t, layout)
		m := matrix.Mat4Identity()
		m[0], m[5], m[10] = -2, 3, 4
		m.Translate(matrix.Vec3{3, 1, 5})
		f := m
		f[14] = 1
		inst := []Instance{{mesh, f, 1}, {mesh, m, 1 << 48}}
		b, err := NewTLAS(inst, Options{Layout: layout, LeafSize: 1})
		if err != nil {
			t.Fatal(err)
		}
		b = roundTrip(t, b)
		if b.InstanceAt(0).BLAS != b.InstanceAt(1).BLAS {
			t.Fatal("lost BLAS sharing")
		}
		r := Ray{Origin: matrix.Vec3{2.5, 3.25, 9}, Direction: matrix.Vec3{0, 0, -2}, Limit: 5}
		if n := testing.AllocsPerRun(100, func() {
			b.Intersect(r)
			b.IsOccluded(r)
		}); n != 0 {
			t.Fatalf("layout %d: %g allocations tracing instances", layout, n)
		}
		rays := []Ray{r, r, r, r}
		rays[1].Mask = 1
		rays[2].Mask = 2
		rays[3].Limit = 2
		hits := make([]Hit, 4)
		occ := make([]bool, 4)
		if b.IntersectBundle(rays, hits) != 2 || b.IsOccludedBundle(rays, occ) != 2 {
			t.Fatal(hits, occ)
		}
		for i, ray := range rays {
			h, hit := b.Intersect(ray)
			if hit != (i < 2) || occ[i] != hit || b.IsOccluded(ray) != hit || hit && (!closeHit(h, hits[i]) || !closeHit(h, Hit{matrix.Float(2 + 2*i), .25, .5, 1, uint32(1 - i)})) {
				t.Fatalf("layout %d ray %d got %v %v bundle %v", layout, i, h, hit, hits)
			}
		}
		inst[1].Transform[0] = 0
		if b.UpdateInstances(inst) == nil {
			t.Fatal("singular transform accepted")
		}
		inst[1].Transform = m
		inst[1].Transform[12] += 100
		if err := b.UpdateInstances(inst); err != nil {
			t.Fatal(err)
		}
		if h, ok := b.Intersect(r); !ok || h.T != 4 || h.Instance != 0 {
			t.Fatal("stale instance bounds", h)
		}
		if _, err := NewTLAS([]Instance{{b, m, 0}}, Options{}); err == nil {
			t.Fatal("nested TLAS")
		}
	}
}

func TestBoxesAndCustom(t *testing.T) {
	boxes := []Bounds{{matrix.Vec3{1, 1, 1}, matrix.Vec3{2, 2, 2}}, {matrix.Vec3{4, 0, 0}, matrix.Vec3{7, 3, 3}}}
	ray := Ray{Origin: matrix.Vec3{1.5, 1.5, 1.5}, Direction: matrix.Vec3{1, 0, 0}, Limit: 10}
	b, err := NewAABB(boxes, Options{Layout: Wide8})
	if err != nil {
		t.Fatal(err)
	}
	b = roundTrip(t, b)
	if h, ok := b.Intersect(ray); !ok || h.T != 0 {
		t.Fatal(h)
	}
	boxes[0].Min[1] = 2
	if err := b.RefitBounds(boxes); err != nil {
		t.Fatal(err)
	}
	if h, ok := b.Intersect(ray); !ok || h.T != 2.5 || h.Prim != 1 {
		t.Fatal(h)
	}
	called := false
	cb := Custom{
		Intersect:  func(i uint32, r Ray) (matrix.Float, matrix.Float, matrix.Float, bool) { return 4, .2, .3, i == 1 },
		IsOccluded: func(i uint32, r Ray) bool { called = true; return i == 1 },
	}
	b, err = NewCustom(boxes, cb, Options{Layout: Wide4})
	if err != nil {
		t.Fatal(err)
	}
	data, err := b.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Decode(data, nil); err == nil {
		t.Fatal("callback missing")
	}
	b, err = Decode(data, func(uint32) Custom { return cb })
	if err != nil {
		t.Fatal(err)
	}
	if h, ok := b.Intersect(ray); !ok || h.Prim != 1 || h.T != 4 || !b.IsOccluded(ray) || !called {
		t.Fatal(h)
	}
	ray.Limit = 4
	if _, ok := b.Intersect(ray); ok {
		t.Fatal("custom hit outside limit")
	}
}

func TestEmptyInvalid(t *testing.T) {
	for _, opt := range []Options{{Builder: 99}, {Layout: 99}, {Bins: 1}, {Workers: -1}, {LeafSize: 65}, {IntersectionCost: -1}} {
		if _, err := New(nil, nil, opt); err == nil {
			t.Fatalf("accepted %+v", opt)
		}
	}
	if _, err := New([]matrix.Vec3{{}}, nil, Options{}); err == nil {
		t.Fatal("invalid soup")
	}
	if _, err := NewAABB([]Bounds{{Min: matrix.Vec3{1, 1, 1}}}, Options{}); err == nil {
		t.Fatal("invalid bounds")
	}
	if _, err := NewCustom(nil, Custom{}, Options{}); err == nil {
		t.Fatal("no callback")
	}
	for _, b := range []*BVH{nil, {}, roundTrip(t, &BVH{})} {
		ray := Ray{Direction: matrix.Vec3{1, 0, 0}, Limit: 1}
		if _, ok := b.Intersect(ray); ok || b.IsOccluded(ray) {
			t.Fatal("empty hit")
		}
		if _, ok := b.Bounds(); ok {
			t.Fatal("empty bounds")
		}
	}
}

func TestConcurrentAndAllocations(t *testing.T) {
	verts, rays := referenceScene()
	for l := Binary; l <= Wide8; l++ {
		b, err := New(verts, nil, Options{Layout: l})
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				var hits [16]Hit
				for range 50 {
					if b.IntersectBundle(rays[:16], hits[:]) != 5 || hits[3].Prim != 128 || !b.IsOccluded(rays[3]) {
						t.Error("concurrent hit mismatch")
						return
					}
				}
			})
		}
		wg.Wait()
		var hits [16]Hit
		var occ [16]bool
		if n := testing.AllocsPerRun(100, func() {
			b.Intersect(rays[3])
			b.IsOccluded(rays[3])
			b.IntersectBundle(rays[:16], hits[:])
			b.IsOccludedBundle(rays[:16], occ[:])
		}); n != 0 {
			t.Fatalf("layout %d: %g allocs per query", l, n)
		}
	}
}
