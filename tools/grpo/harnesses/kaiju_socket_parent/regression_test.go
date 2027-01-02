package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"testing"
)

func TestRegression(t *testing.T) {
	p := engine.NewEntity(nil)
	p.Transform.SetPosition(matrix.Vec3{2, 3, 4})
	p.Transform.SetScale(matrix.Vec3{2, 2, 2})
	a := Mount(p, "a", matrix.Vec3{1, 2, 3})
	b := Mount(p, "b", matrix.Vec3{})
	if a == b || a.Parent != p || !a.IsActive() || p.ChildCount() != 2 || p.FindByName("a") != a || a.Transform.WorldPosition() != (matrix.Vec3{4, 7, 10}) || p.Transform.WorldPosition() != (matrix.Vec3{2, 3, 4}) {
		t.Fatal(a.Transform.WorldPosition())
	}
}
