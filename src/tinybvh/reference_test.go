package tinybvh

import (
	"bytes"
	"fmt"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

func referenceScene() ([]matrix.Vec3, []Ray) {
	seed := uint32(0x241980)
	sample := func() matrix.Float {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return matrix.Float(int(seed%2048)-1024) / 128
	}
	point := func() matrix.Vec3 { return matrix.Vec3{sample(), sample(), sample()} }
	var verts []matrix.Vec3
	for range 192 {
		a := point()
		verts = append(verts, a, a.Add(point().Scale(.25)), a.Add(point().Scale(.25)))
	}
	rays := make([]Ray, 1024)
	for i := range rays {
		r := Ray{Origin: point(), Direction: point(), Limit: 20}
		if i%5 == 0 {
			r.Direction = matrix.Vec3{0, 0, 1}
		}
		if i%7 == 0 {
			r.Limit = .5
		}
		rays[i] = r
	}
	return verts, rays
}

func closeHit(x, y Hit) bool {
	const eps = 2e-5
	return x.Prim == y.Prim && x.Instance == y.Instance && matrix.Abs(x.T-y.T) < eps && matrix.Abs(x.U-y.U) < eps && matrix.Abs(x.V-y.V) < eps
}

func TestCppReference(t *testing.T) {
	t.Run("Triangles", func(t *testing.T) { compareCpp(t, false) })
	t.Run("Instances", func(t *testing.T) { compareCpp(t, true) })
}

func compareCpp(t *testing.T, instances bool) {
	file, expectedCount := "hits.txt", 181
	if instances {
		file, expectedCount = "instances.txt", 208
	}
	data, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[int]Hit{}
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte{'\n'}) {
		var i int
		h := Hit{Instance: NoInstance}
		if instances {
			_, err = fmt.Sscan(string(line), &i, &h.Instance, &h.Prim, &h.T, &h.U, &h.V)
		} else {
			_, err = fmt.Sscan(string(line), &i, &h.Prim, &h.T, &h.U, &h.V)
		}
		if err != nil {
			t.Fatal(err)
		}
		expected[i] = h
	}
	if len(expected) != expectedCount {
		t.Fatal("truncated reference fixture")
	}
	verts, rays := referenceScene()
	t.Log("query backend", Backend())
	var indices []uint32
	if instances {
		for i := range verts {
			indices = append(indices, uint32(len(verts)-1-i))
		}
		for i := range rays {
			rays[i].Mask = uint64(1 + i%3)
		}
	}
	for builder := SAH; builder < builderCount; builder++ {
		mesh, err := New(verts, indices, Options{Builder: builder})
		if err != nil {
			t.Fatal(err)
		}
		for layout := Binary; layout <= Wide8; layout++ {
			if err := mesh.SetLayout(layout); err != nil {
				t.Fatal(err)
			}
			b := mesh
			if instances {
				a, c := matrix.Mat4Identity(), matrix.Mat4Identity()
				a[0], a[4], a[1], a[5], a[14] = 0, -1, 1, 0, -2
				c[0], c[5], c[12], c[14] = -2, .5, 1, 3
				b, err = NewTLAS([]Instance{{mesh, a, 1}, {mesh, c, 2}}, Options{Layout: layout, LeafSize: 1})
				if err != nil {
					t.Fatal(err)
				}
			}
			hits := make([]Hit, len(rays))
			blocked := make([]bool, len(rays))
			hitCount := b.IntersectBundle(rays, hits)
			occCount := b.IsOccludedBundle(rays, blocked)
			for i, r := range rays {
				h, ok := b.Intersect(r)
				want, hit := expected[i]
				if ok != hit || b.IsOccluded(r) != hit || blocked[i] != hit || (hits[i].Prim != NoInstance) != hit ||
					(hit && (!closeHit(h, want) || !closeHit(hits[i], want))) {
					t.Fatalf("builder %d layout %d ray %d: got %+v (%v), packet %+v (%v), want %+v (%v)", builder, layout, i, h, ok, hits[i], blocked[i], want, hit)
				}
			}
			if hitCount != len(expected) || occCount != len(expected) {
				t.Fatal(hitCount, occCount)
			}
		}
	}
}
