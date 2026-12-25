// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestDirectionFusedProductTie(t *testing.T) {
	// Both edges have X == Z, so the normal must have X == -Z.
	// Fusing just the subtracted product favors Z in either precision.
	u := matrix.Vec3{.1, .1, .1}
	v := matrix.Vec3{.6, .5, .6}
	x := matrix.Float(math.FMA(-float64(u[2]), float64(v[1]), float64(matrix.Float(u[1]*v[2]))))
	z := matrix.Float(math.FMA(-float64(u[1]), float64(v[0]), float64(matrix.Float(u[0]*v[1]))))
	if matrix.Abs(x) >= matrix.Abs(z) {
		t.Fatalf("fixture no longer distinguishes fused products: %g, %g", x, z)
	}
	var origin matrix.Vec3
	if direction(origin, u, v) != 0 || direction(origin, v, u) != 3 {
		t.Fatal("opposite windings did not retain the signed X projection")
	}
	if direction(origin, u, u) != -1 {
		t.Fatal("rounding residual accepted as a nonzero normal")
	}
}
