// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestProjectedRectangle(t *testing.T) {
	p := areaPatch{a: matrix.Vec3{-1, -1, 1}, u: matrix.Vec3{2, 0, 0}, v: matrix.Vec3{0, 2, 0}, rect: true}
	up := matrix.Vec3{0, 0, 1}
	// Integrate z^2 / (pi r^4) on the unit-height square analytically.
	want := 4 * math.Atan(1/math.Sqrt2) / (math.Pi * math.Sqrt2)
	var got float64
	const count = 168
	for i := range count {
		got += float64(p.cell(i, count).weight(matrix.Vec3{}, up, up.Negative(), 4, count, 0))
	}
	if math.Abs(got-want) > 1e-5 {
		t.Errorf("parallel square %g, expected %g", got, want)
	}
	half := p
	half.a[0] = 0
	half.u[0] = 1
	if !p.coversDisk(p.a, 1) || half.coversDisk(half.a, 1) || p.coversDisk(p.a, 3) {
		t.Fatal("incorrect footprint selection")
	}
}

func TestRefinedRectangularSamples(t *testing.T) {
	p := areaPatch{a: matrix.Vec3{-1, -2, 1}, u: matrix.Vec3{2, 0, 0}, v: matrix.Vec3{0, 4, 0}, rect: true}
	for _, count := range []int{1, 2, 3, 5, 17, 168, 4096} {
		seen := make(map[matrix.Vec3]bool)
		var mean [3]float64
		for i := range count {
			v := p.cell(i, count).center
			if !(matrix.Abs(v[0]) < 1 && matrix.Abs(v[1]) < 2 && v[2] == 1) || seen[v] {
				t.Fatalf("invalid cell %v at %d/%d", v, i, count)
			}
			seen[v] = true
			for j := range mean {
				mean[j] += float64(v[j]) / float64(count)
			}
		}
		if math.Abs(mean[0])+math.Abs(mean[1])+math.Abs(1-mean[2]) > 1e-6 {
			t.Errorf("biased centroid %v at %d samples", mean, count)
		}
	}
}
