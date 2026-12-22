package tinybvh

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestStorageBytes(t *testing.T) {
	if (*BVH)(nil).StorageBytes() != 0 || new(BVH).StorageBytes() != 0 {
		t.Fatal("empty hierarchy retains buffers")
	}
	p := make([]matrix.Vec3, 3, 256)
	p[1], p[2] = matrix.Vec3{1, 0, 0}, matrix.Vec3{0, 1, 0}
	b, err := New(p, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := cap(b.nodes)*int(unsafe.Sizeof(Node{})) + 4*cap(b.prim)
	if want == 0 || b.StorageBytes() != want {
		t.Fatalf("binary BVH counted borrowed input or lost capacity: %d, want %d", b.StorageBytes(), want)
	}
	wide, err := New(p, nil, Options{Layout: Wide8})
	if err != nil || wide.StorageBytes() <= want {
		t.Fatalf("missing wide storage %d: %v", wide.StorageBytes(), err)
	}
	tlas, err := NewTLAS([]Instance{{BLAS: wide, Transform: matrix.Mat4Identity()}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want = cap(tlas.nodes)*int(unsafe.Sizeof(Node{})) + 4*cap(tlas.prim) + int(unsafe.Sizeof(instanceData{})+unsafe.Sizeof(Bounds{}))
	if tlas.StorageBytes() != want {
		t.Fatalf("TLAS should not include referenced tree: %d, want %d", tlas.StorageBytes(), want)
	}
}

// A second placement outside the new limit must leave the nearer hit
// intact even if both BLASes are visited in the same TLAS leaf.
func TestInstanceQueryStorage(t *testing.T) {
	for _, layout := range []Layout{Binary, Wide4, Wide8} {
		opts := Options{Layout: layout}
		mesh, err := New([]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}, nil, opts)
		if err != nil {
			t.Fatal(err)
		}
		near, far := matrix.Mat4Identity(), matrix.Mat4Identity()
		near.Translate(matrix.Vec3{1, 1, 2})
		far.Translate(matrix.Vec3{1, 1, 3})
		scene, err := NewTLAS([]Instance{{BLAS: mesh, Transform: near}, {BLAS: mesh, Transform: far}}, opts)
		if err != nil {
			t.Fatal(err)
		}
		ray := Ray{Origin: matrix.Vec3{1.25, 1.5, 0}, Direction: matrix.Vec3{0, 0, 1}, Limit: 4}
		want := Hit{T: 2, U: .25, V: .5, Prim: 0, Instance: 0}
		if hit, ok := scene.Intersect(ray); !ok || hit != want || !scene.IsOccluded(ray) {
			t.Fatalf("layout %d: closest hit %+v, want %+v", layout, hit, want)
		}
		if n := testing.AllocsPerRun(20, func() {
			scene.Intersect(ray)
			scene.IsOccluded(ray)
		}); n != 0 {
			t.Fatalf("layout %d: %g allocations per instance query pair", layout, n)
		}
	}
}
