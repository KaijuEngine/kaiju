package gameplay

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestContract(t *testing.T) {
	if Velocity(matrix.Vec2{.25, -.5}, 4) != (matrix.Vec3{1, 0, -2}) || Velocity(matrix.Vec2{}, 9) != (matrix.Vec3{}) {
		t.Fatal("analog")
	}
}
