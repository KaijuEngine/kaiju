/******************************************************************************/
/* aabb_test.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package geometry

import (
	"math/rand/v2"
	"testing"

	"kaijuengine.com/matrix"
)

func TestAABBHit(t *testing.T) {
	box := NewAABB(matrix.Vec3Zero(), matrix.Vec3{0.5, 0.5, 0.5})
	r := Ray{matrix.Vec3Right(), matrix.Vec3Left()}
	if _, ok := box.RayHit(r); !ok {
		t.Error("Expected hit")
	}
	r = Ray{matrix.Vec3Left(), matrix.Vec3Right()}
	if _, ok := box.RayHit(r); !ok {
		t.Error("Expected hit")
	}
	r = Ray{matrix.Vec3Up(), matrix.Vec3Down()}
	if _, ok := box.RayHit(r); !ok {
		t.Error("Expected hit")
	}
	r = Ray{matrix.Vec3Down(), matrix.Vec3Up()}
	if _, ok := box.RayHit(r); !ok {
		t.Error("Expected hit")
	}
	r = Ray{matrix.Vec3Forward(), matrix.Vec3Backward()}
	if _, ok := box.RayHit(r); !ok {
		t.Error("Expected hit")
	}
	r = Ray{matrix.Vec3Backward(), matrix.Vec3Forward()}
	if _, ok := box.RayHit(r); !ok {
		t.Error("Expected hit")
	}
}

func TestAABBMiss(t *testing.T) {
	box := NewAABB(matrix.Vec3Zero(), matrix.Vec3{0.5, 0.5, 0.5})
	r := Ray{matrix.Vec3Right(), matrix.Vec3Up()}
	if _, ok := box.RayHit(r); ok {
		t.Error("Expected miss")
	}
	r.Direction = matrix.Vec3Down()
	if _, ok := box.RayHit(r); ok {
		t.Error("Expected miss")
	}
	r.Direction = matrix.Vec3Right()
	if _, ok := box.RayHit(r); ok {
		t.Error("Expected miss")
	}
	r.Direction = matrix.Vec3Forward()
	if _, ok := box.RayHit(r); ok {
		t.Error("Expected miss")
	}
	r.Direction = matrix.Vec3Backward()
	if _, ok := box.RayHit(r); ok {
		t.Error("Expected miss")
	}
}

func TestTriangleIntersect(t *testing.T) {
	box := NewAABB(matrix.Vec3Zero(), matrix.Vec3{0.5, 0.5, 0.5})
	points0 := [3]matrix.Vec3{
		{-0.25, 0.0, 0.25},
		{0.0, 0.0, -0.25},
		{0.25, 0.0, 0.25},
	}
	if !box.TriangleIntersect(DetailedTriangleFromPoints(points0)) {
		t.Error("Expected intersect")
	}
}

func TestAABBUnion(t *testing.T) {
	a := NewAABB(matrix.Vec3{1, 0, 0}, matrix.Vec3{1, 1, 1})
	b := NewAABB(matrix.Vec3{0, 0, 0}, matrix.Vec3{2, 2, 2})
	c := AABBUnion(a, b)
	if !c.ContainsAABB(a) {
		t.Fail()
	}
	if !c.ContainsAABB(b) {
		t.Fail()
	}
}

func TestAABBIntersectsFrustumNearPlane(t *testing.T) {
	var ortho, perspective matrix.Mat4
	ortho.Orthographic(-5, 5, -5, 5, 0.1, 100)
	perspective.Perspective(matrix.Deg2Rad(60), 1, 0.1, 100)
	eye := matrix.Vec3{3, 1, 2}
	view := matrix.Mat4LookAt(eye, matrix.Vec3{2, 1, 2}, matrix.Vec3{0, 1, 0})
	for _, p := range []matrix.Mat4{ortho, perspective} {
		var f Frustum
		f.ExtractPlanes(matrix.Mat4Multiply(view, p))
		box := AABBFromWidth(matrix.Vec3{2.9, 1, 2}, 0.01)
		if !box.IntersectsFrustum(f) {
			t.Errorf("box crossing near plane culled for %v", p)
		}
		box.Center[0] = 2.92
		if box.IntersectsFrustum(f) {
			t.Errorf("box before near plane visible for %v", p)
		}
		// A flat surface can fill the view with every corner off screen.
		panel := NewAABB(matrix.Vec3{2, 1, 2}, matrix.Vec3{0, 50, 50})
		if !panel.IntersectsFrustum(f) {
			t.Errorf("flat panel culled for %v", p)
		}
	}
}

func TestAABBTransformMatchesCorners(t *testing.T) {
	rng := rand.New(rand.NewPCG(10, 17))
	box := NewAABB(matrix.Vec3{1, -2, 5}, matrix.Vec3{3, 6, 1})
	for i := range 1000 {
		var m matrix.Mat4
		for j := range m {
			m[j] = matrix.Float(rng.Float64()*4 - 2)
		}
		m[3], m[7], m[11], m[15] = 0, 0, 0, 1
		if i%4 == 0 {
			// Collapse an axis.
			m[4], m[5], m[6] = 0, 0, 0
		}
		if i%5 == 0 {
			// Include transforms requiring perspective division.
			m[3], m[7], m[11] = .01, .002, -.01
		}
		corners := box.Corners()
		for j := range corners {
			corners[j] = m.TransformPoint(corners[j])
		}
		want, got := AABBFromCorners(corners), box.Transform(m)
		if !matrix.Vec3ApproxTo(got.Center, want.Center, .00001) ||
			!matrix.Vec3ApproxTo(got.Extent, want.Extent, .00001) || got.Type != want.Type {
			t.Fatalf("transform %v produced %+v, want %+v", m, got, want)
		}
	}
}

func BenchmarkAABBTransform(b *testing.B) {
	box := NewAABB(matrix.Vec3{1, -2, 5}, matrix.Vec3{3, 6, 1})
	m := matrix.Mat4{.6, 0, -.8, 0, 0, 1.5, 0, 0, .8, 0, .6, 0, 520, 10, -71, 1}
	for b.Loop() {
		box.Transform(m)
	}
}
