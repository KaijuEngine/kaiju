package tinybvh

import (
	"testing"

	"kaijuengine.com/matrix"
)

// Exercise arbitrary topology, degenerate faces, axis-parallel rays and
// repeated references. Ties are compared by distance, not primitive order.
func FuzzTraversal(f *testing.F) {
	f.Add([]byte{0, 1, 5, 0, 0, 0, 0, 0, 3, 0, 2, 2, 3, 4, 5, 6, 7, 8})
	f.Add([]byte{4, 2, 1, 2, 3, 4, 5, 1, 0, 1, 2, 3, 3, 3, 3, 7, 2, 5})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 18 {
			return
		}
		at := func(i int) matrix.Vec3 {
			return matrix.Vec3{matrix.Float(int8(data[i])), matrix.Float(int8(data[i+1])), matrix.Float(int8(data[i+2]))}
		}
		ray := Ray{Origin: at(3), Direction: at(6), Limit: 200}
		if !ray.valid() {
			return
		}
		verts := make([]matrix.Vec3, 0, 96)
		var want bool
		best := ray.Limit
		for i := 9; i+9 <= len(data) && len(verts) < 96; i += 9 {
			a, c, d := at(i), at(i+3), at(i+6)
			verts = append(verts, a, c, d)
			if dist, _, _, ok := triangleHit(ray, a, c, d); ok && dist < best {
				best, want = dist, true
			}
		}
		b, err := New(verts, nil, Options{Builder: Builder(data[0] % byte(builderCount)), Layout: Layout(data[1] % 3), LeafSize: int(data[2]%8) + 1})
		if err != nil {
			t.Fatal(err)
		}
		var packet [1]Hit
		pn := b.IntersectBundle([]Ray{ray}, packet[:])
		got, ok := b.Intersect(ray)
		if ok != want || b.IsOccluded(ray) != want || (pn == 1) != want || want && (matrix.Abs(got.T-best) > 1e-4 || matrix.Abs(packet[0].T-best) > 1e-4) {
			t.Fatalf("ray %+v want %v %v, got %+v %v, packet %+v", ray, best, want, got, ok, packet)
		}
	})
}
