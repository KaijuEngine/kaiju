package rendering

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestMaskedFieldDepth(t *testing.T) {
	mesh := NewMesh("masked", testVerts(), []uint32{0, 1, 0})
	bounds := geometry.NewAABB(matrix.Vec3Zero(), matrix.Vec3{1, 0, 0})
	// At pixel scale 100 the 10..50 tier accepts distances (2,10].
	var models []matrix.Mat4
	for _, z := range []matrix.Float{9, -3, 2, 7, 11} {
		m := matrix.Mat4Identity()
		m[14] = z
		models = append(models, m)
	}
	src, err := NewStaticInstanceLOD(mesh, models, bounds, 10, 50)
	if err != nil {
		t.Fatal(err)
	}
	src.SetMaskedFrontToBack(true)
	p := geometryProjection{pixelScale: 100, forward: matrix.Vec3{0, 0, 1}}
	p.frustum.Planes[0].Normal = p.forward
	var d maskedFieldDepth
	d.update(src, p)
	if d.depth != 7 {
		t.Fatal("expected nearest camera-visible sample in band", d.depth)
	}
	p.eye[2] = 5
	p.frustum.Planes[0].Dot = -p.eye[2]
	d.update(src, p)
	if d.depth != 4 {
		t.Fatal("camera motion did not invalidate depth", d.depth)
	}
	p.eye[2] = 1000
	d.update(src, p)
	if d.depth != matrix.FloatMax {
		t.Fatal("missing sample must sort last")
	}
	src.SetMaskedFrontToBack(false)
	if src.depthSamples != nil {
		t.Fatal("ordering still active")
	}
}

func TestMaskedOrder(t *testing.T) {
	view := &RenderView{}
	field := &StaticInstances{depthSamples: make([]geometry.AABB, 1)}
	mesh := &Mesh{}
	var groups []DrawInstanceGroup
	for _, depth := range []matrix.Float{5, 2, 2, 4, 1, 3, 2, 0, 1, 0} {
		g := NewDrawInstanceGroup(mesh, 64, nil)
		g.static = field
		g.viewStateForView(view).static = &staticInstanceView{order: &maskedFieldDepth{depth: depth}}
		groups = append(groups, g)
	}
	groups[3].static = nil
	groups[4].sort = 1
	groups[7].shadowCaster = true
	var c staticInstanceCompute
	c.maskedOrder(groups[:2], len(groups), view)
	if n := testing.AllocsPerRun(200, func() {
		order := c.maskedOrder(groups, len(groups), view)
		for i, want := range [...]int{1, 2, 0, 3, 4, 6, 5, 7, 9, 8} {
			if order[i].index != want || order[i].ordered != (i != 3 && i != 4 && i != 7) {
				t.Fatalf("wrong order at %d: %+v", i, order[i])
			}
		}
	}); n != 0 {
		t.Fatalf("ordering allocated %g objects", n)
	}
	if groups[0].viewStates[view].static.order.depth != 5 {
		t.Fatal("mutated shader draw order")
	}
}
