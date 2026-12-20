package geometry

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestRayPlanePreservesCoordinatePrecision(t *testing.T) {
	// The small offset is exactly representable at each chosen magnitude.
	// A float32 intermediate at the larger distance would erase it.
	base := matrix.Float(1 << 10)
	if matrix.FloatEpsilon < 1e-10 {
		base = 1 << 26
	}
	p := Plane{Normal: matrix.Vec3Right()}
	p.SetFloatValue(base+.125, 3)
	r := Ray{Origin: matrix.Vec3{base, 0, 0}, Direction: matrix.Vec3Right()}
	hit, ok := r.PlaneHit(p.ClosestPoint(r.Origin), p.Normal)
	if !ok || hit[0]-base != .125 || p.Distance(r.Origin) != -.125 || p.ToArray()[3] != hit[0] {
		t.Fatalf("hit %v, ok %t, plane %v, origin %v", hit, ok, p, r.Origin)
	}
}
