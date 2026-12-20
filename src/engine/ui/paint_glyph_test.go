package ui

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestGlyphOutsideClip(t *testing.T) {
	clip := matrix.Vec4{0, 0, 10, 10}
	for _, tc := range []struct {
		name             string
		x, y, a, b, c, d matrix.Float
		outside          bool
	}{
		{"above", 1, 11, 5, 0, 0, 5, true},
		{"below", 1, -6, 5, 0, 0, 5, true},
		{"touching", -5, 7, 5, 0, 0, 5, false},
		{"mirrored", 12, 1, -4, 0, 0, 5, false},
		{"rotated", 12, 1, 0, 5, -4, 0, false},
		{"sheared", 12, -3, 4, 2, -4, 4, false},
		{"entirely right", 16, 1, 0, 5, -4, 0, true},
	} {
		m := matrix.Mat4Identity()
		m[0], m[1], m[4], m[5], m[12], m[13] = tc.a, tc.b, tc.c, tc.d, tc.x, tc.y
		if glyphOutsideClip(m, clip) != tc.outside {
			t.Errorf("%s: expected outside=%t", tc.name, tc.outside)
		}
	}
}
