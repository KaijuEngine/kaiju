package gameplay

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestRegression(t *testing.T) {
	v := Velocity(matrix.Vec2{3, 4}, 10)
	if v.Subtract(matrix.Vec3{6, 0, 8}).Length() > .001 || Velocity(matrix.Vec2{1}, -2) != (matrix.Vec3{}) {
		t.Fatal(v)
	}
}
