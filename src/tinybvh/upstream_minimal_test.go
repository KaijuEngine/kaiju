// Adapted from TinyBVH examples/tiny_bvh_minimal.cpp (MIT), registered in CTest.
package tinybvh

import (
	"math/rand/v2"
	"testing"

	"kaijuengine.com/matrix"
)

// The upstream smoke test uses the platform C library's rand(). Use a
// repeatable Go stream and check the reported hit against a linear scan.
func TestUpstreamMinimal(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	point := func() matrix.Vec3 { return matrix.NewVec3(rng.Float32(), rng.Float32(), rng.Float32()) }
	vertices := make([]matrix.Vec3, 3*8192)
	for i := 0; i < len(vertices); i += 3 {
		center := point()
		for j := range 3 {
			vertices[i+j] = center.Add(point().Scale(.1))
		}
	}
	r := Ray{Origin: matrix.Vec3{.5, .5, -1}, Direction: matrix.Vec3{.1, 0, 2}, Limit: matrix.FloatMax}
	b, err := New(vertices, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, ok := b.Intersect(r)
	want := Hit{Prim: NoPrimitive, Instance: NoInstance}
	for i := 0; i < len(vertices); i += 3 {
		if d, u, v, hit := triangleHit(r, vertices[i], vertices[i+1], vertices[i+2]); hit {
			want = Hit{d, u, v, uint32(i / 3), NoInstance}
			r.Limit = d
		}
	}
	if !ok || !closeHit(got, want) {
		t.Fatalf("got %+v, hit=%v, expected %+v", got, ok, want)
	}
}
