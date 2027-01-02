package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"testing"
)

func TestContract(t *testing.T) {
	c := engine.Context{Entity: engine.NewEntity(nil)}
	l := Lift{}
	l.Update(c, 1)
	if c.Entity.Transform.LocalPosition() != (matrix.Vec3{}) {
		t.Fatal("idle")
	}
}
