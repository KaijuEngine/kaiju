package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"testing"
)

func TestRegression(t *testing.T) {
	a, b, c := engine.NewEntity(nil), engine.NewEntity(nil), engine.NewEntity(nil)
	b.SetParent(a)
	c.SetParent(b)
	if TryLink(a, c) || TryLink(a, a) || a.Parent != nil || c.Parent != b || b.Parent != a {
		t.Fatal("cycle")
	}
	a.Transform.SetPosition(matrix.Vec3{6})
	v := c.Transform.WorldPosition()
	if !TryLink(c, nil) || c.Parent != nil || c.Transform.WorldPosition() != v {
		t.Fatal("detach")
	}
}
