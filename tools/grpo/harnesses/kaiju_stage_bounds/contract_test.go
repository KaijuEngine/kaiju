package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"testing"
)

func TestContract(t *testing.T) {
	b := geometry.NewAABB(matrix.Vec3{1}, matrix.Vec3One())
	if WorldBox(engine.NewEntity(nil), b) != b {
		t.Fatal("identity")
	}
}
