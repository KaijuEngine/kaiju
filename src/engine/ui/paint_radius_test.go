package ui

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestCSSCornerRadiiUseFinalBox(t *testing.T) {
	var ellipse [4]cornerRadius
	for i := range ellipse {
		ellipse[i].fractions = matrix.Vec2{0.5, 0.5}
	}
	for _, box := range []matrix.Vec2{{70, 155}, {48, 102}} {
		rx, ry := resolveCSSRadii(matrix.Vec4{}, &ellipse, box, box)
		for i := range rx {
			if rx[i] != box.X()/2 || ry[i] != box.Y()/2 {
				t.Fatalf("box %v corner %d = %g x %g, want half each axis", box, i, rx[i], ry[i])
			}
		}
	}
	rx, ry := resolveCSSRadii(matrix.Vec4{}, &ellipse, matrix.Vec2{195.03125, 195.03125}, matrix.Vec2{196, 196})
	if rx[0] != 97.515625 || ry[0] != 97.515625 {
		t.Fatalf("fractional layout radius became %g x %g after pixel snapping", rx[0], ry[0])
	}
	// Top radii overlap horizontally. Reduction scales every radius on both axes.
	radii := matrix.Vec4{10, 20, 100, 100}
	rx, ry = resolveCSSRadii(radii, nil, matrix.Vec2{120, 150}, matrix.Vec2{120, 150})
	want := matrix.Vec4{6, 12, 60, 60}
	if !matrix.Vec4ApproxTo(rx, want, 0.00001) || !matrix.Vec4ApproxTo(ry, want, 0.00001) {
		t.Errorf("overlapping radii resolved to %v, %v; want %v", rx, ry, want)
	}
}
