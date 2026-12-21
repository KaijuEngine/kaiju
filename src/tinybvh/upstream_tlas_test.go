// Adapted from TinyBVH tests/tiny_bvh_tlas_state_test.cpp (MIT).
package tinybvh

import (
	"testing"

	"kaijuengine.com/matrix"
)

// Upstream deliberately places the leaf bounds beyond the ray limit. A
// root leaf dispatches directly to its callbacks, which see the original
// limit. Run the same case in both matrix precisions and through packets.
func TestUpstreamTLASState(t *testing.T) {
	for _, layout := range []Layout{Binary, Wide4, Wide8} {
		opts := Options{Layout: layout}
		box := Bounds{matrix.Vec3{-1, -1, 4}, matrix.Vec3{1, 1, 6}}
		calls := 0
		shadow := false
		check := func(id uint32, r Ray, occlusion bool) {
			t.Helper()
			calls++
			if id != 0 || r.Instance != 1 || r.Mask != 2 || r.Limit != 3 || shadow != occlusion {
				t.Fatalf("layout %d: primitive %d, callback ray %+v, occlusion %v", layout, id, r, occlusion)
			}
		}
		callbacks := Custom{
			Intersect: func(i uint32, r Ray) (matrix.Float, matrix.Float, matrix.Float, bool) {
				check(i, r, false)
				return 2, .25, .5, true
			},
			IsOccluded: func(i uint32, r Ray) bool { check(i, r, true); return true },
		}
		mesh, err := NewCustom([]Bounds{box}, callbacks, opts)
		if err != nil {
			t.Fatal(err)
		}
		scene, err := NewTLAS([]Instance{{mesh, matrix.Mat4Identity(), 1}, {mesh, matrix.Mat4Identity(), 2}}, opts)
		if err != nil {
			t.Fatal(err)
		}
		ray := Ray{Direction: matrix.Vec3{0, 0, 1}, Limit: 3, Mask: 2}
		want := Hit{T: 2, U: .25, V: .5, Prim: 0, Instance: 1}
		shadow = true
		if ok := scene.IsOccluded(ray); !ok || calls != 1 {
			t.Fatalf("layout %d: occluded=%v, calls=%d", layout, ok, calls)
		}
		calls, shadow = 0, false
		if h, ok := scene.Intersect(ray); !ok || calls != 1 || h != want {
			t.Fatalf("layout %d: hit=%+v, calls=%d", layout, h, calls)
		}
		calls, shadow = 0, true
		var blocked [1]bool
		if scene.IsOccludedBundle([]Ray{ray}, blocked[:]) != 1 || !blocked[0] || calls != 1 {
			t.Fatalf("packet occlusion %v, calls=%d", blocked, calls)
		}
		calls, shadow = 0, false
		var hits [1]Hit
		if scene.IntersectBundle([]Ray{ray}, hits[:]) != 1 || hits[0] != want || calls != 1 {
			t.Fatalf("packet hit %+v, calls=%d", hits, calls)
		}
	}
}

// Also check realistic bounds, a nonidentity transform and the fallback
// from IsOccluded to Intersect. The caller cannot spoof an instance index.
func TestCustomRayContext(t *testing.T) {
	var got []Ray
	cb := Custom{Intersect: func(_ uint32, r Ray) (matrix.Float, matrix.Float, matrix.Float, bool) {
		got = append(got, r)
		return 1, 0, 0, true
	}}
	mesh, err := NewCustom([]Bounds{{matrix.Vec3{-1, -1, 0}, matrix.Vec3{1, 1, 3}}}, cb, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ray := Ray{Direction: matrix.Vec3{0, 0, 1}, Mask: 1 << 45, Limit: 4, Instance: 99}
	mesh.Intersect(ray)
	mesh.IsOccluded(ray)
	mesh.IntersectBundle([]Ray{ray}, make([]Hit, 1))
	mesh.IsOccludedBundle([]Ray{ray}, make([]bool, 1))
	if len(got) != 4 {
		t.Fatal(got)
	}
	for _, r := range got {
		if r.Instance != NoInstance {
			t.Fatalf("direct query: %+v", r)
		}
	}
	got = nil
	m := matrix.Mat4Identity()
	m.Translate(matrix.Vec3{4, 0, 0})
	scene, err := NewTLAS([]Instance{{mesh, m, ray.Mask}, {mesh, m, ray.Mask}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ray.Origin[0] = 4
	if h, ok := scene.Intersect(ray); !ok || h.Instance != 0 || h.T != 1 {
		t.Fatal(h)
	}
	if len(got) != 2 || got[0].Instance != 0 || got[0].Limit != 4 || got[1].Instance != 1 || got[1].Limit != 1 {
		t.Fatal(got)
	}
	for _, r := range got {
		if r.Origin != (matrix.Vec3{}) || r.Mask != ray.Mask {
			t.Fatal(r)
		}
	}
	got = nil
	if !scene.IsOccluded(ray) || len(got) != 1 || got[0].Instance != 0 {
		t.Fatal(got)
	}
}
