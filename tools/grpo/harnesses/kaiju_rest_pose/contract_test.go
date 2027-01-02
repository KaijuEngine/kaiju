package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"testing"
)

func TestContract(t *testing.T) {
	c := engine.Context{Entity: engine.NewEntity(nil)}
	s := Spring{}
	s.Start(c)
	c.Entity.Transform.SetPosition(matrix.Vec3{8})
	s.Update(c, 2)
	if c.Entity.Transform.Position()[0] != 8 {
		t.Fatal("zero rate")
	}
}
