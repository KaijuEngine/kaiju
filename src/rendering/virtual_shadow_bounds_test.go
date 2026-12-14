package rendering

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestVirtualShadowBounds(t *testing.T) {
	// One 33-triangle detail cluster spans two distant surfaces. Its last
	// triangle and the pinned root both need their own occupancy boxes.
	var verts []Vertex
	for _, x := range []matrix.Float{-10, 0, 12} {
		for _, p := range []matrix.Vec3{{x, 1, 0}, {x + 1, 1, -1}, {x, 2, 0}} {
			verts = append(verts, Vertex{Position: p})
		}
	}
	h := &vg.Hierarchy{Groups: []vg.Group{
		{Clusters: []vg.Cluster{{Count: 99, Refined: -1}}},
		{Depth: 1, Clusters: []vg.Cluster{{First: 99, Count: 3, Refined: 0}}},
	}}
	for range 32 {
		h.Indices = append(h.Indices, 0, 1, 2)
	}
	h.Indices = append(h.Indices, 3, 4, 5, 6, 7, 8)
	if err := h.Validate(len(verts)); err != nil {
		t.Fatal(err)
	}
	a := prepareGeometryMesh("shadow", verts, h.Indices[:99], h).virtual
	m := matrix.Mat4{-2, 1, 0, 0, .5, 3, 0, 0, 0, 1, 0, 0, 570, 2, -700, 1}
	var f geometry.Frustum
	var budget, count int
	for j := range 3 {
		x := m.TransformPoint(verts[j*3].Position)[0]
		f.Planes[0].Normal[0], f.Planes[0].Dot = 1, 3-x
		f.Planes[1].Normal[0], f.Planes[1].Dot = -1, 3+x
		visit := func(b geometry.AABB) bool {
			count++
			if b.Extent[0] > 2 {
				t.Fatalf("unrefined world bounds %+v", b)
			}
			for _, v := range verts[j*3 : j*3+3] {
				for axis, value := range m.TransformPoint(v.Position) {
					if b.Min()[axis] > value || b.Max()[axis] < value {
						t.Fatalf("surface %d lost vertex %+v in %+v", j, v.Position, b)
					}
				}
			}
			return true
		}
		if n := testing.AllocsPerRun(100, func() {
			budget, count = 1, 0
			if !a.visitShadowBounds(m, f, &budget, visit) || count != 1 || budget != 0 {
				t.Fatalf("surface %d: %d blocks, remaining budget %d", j, count, budget)
			}
		}); n != 0 {
			t.Fatalf("%g allocations in virtual shadow query", n)
		}
	}
	visit := func(geometry.AABB) bool { return true }
	if a.visitShadowBounds(m, f, &budget, visit) {
		t.Fatal("accepted exhausted budget")
	}
	budget = 1
	if a.visitShadowBounds(m, f, &budget, func(geometry.AABB) bool { return false }) {
		t.Fatal("ignored visitor stop")
	}
	budget = 1
	m[7] = .2
	if a.visitShadowBounds(m, f, &budget, visit) {
		t.Fatal("accepted projective transform")
	}
	if (&virtualMesh{}).visitShadowBounds(matrix.Mat4Identity(), f, &budget, visit) {
		t.Fatal("accepted missing virtual index")
	}
}
