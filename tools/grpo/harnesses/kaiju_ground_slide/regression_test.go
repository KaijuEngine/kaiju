package gameplay

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestRegression(t *testing.T) {
	for _, n := range []matrix.Vec3{{0, 3, 0}, {0, -2, 0}} {
		if Slide(matrix.Vec3{1, 5, 4}, n) != (matrix.Vec3{1, 0, 4}) {
			t.Error(n)
		}
	}
	if Slide(matrix.Vec3{2, 0, 3}, matrix.Vec3{1, 1, 0}) != (matrix.Vec3{1, -1, 3}) {
		t.Error("slope")
	}
}
