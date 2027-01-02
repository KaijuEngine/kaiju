package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"testing"
)

func TestRegression(t *testing.T) {
	p, e := engine.NewEntity(nil), engine.NewEntity(nil)
	e.SetParent(p)
	p.Transform.SetLocalPosition(matrix.Vec3{1, 2, 3})
	e.Transform.SetScale(matrix.Vec3{-2, 3, 1})
	e.Transform.SetRotation(matrix.Vec3{0, 0, 90})
	b := geometry.NewAABB(matrix.Vec3{0, 0, 1}, matrix.Vec3{2, 1, 1})
	a := WorldBox(e, b)
	if a.Center.Subtract(matrix.Vec3{1, 2, 4}).Length() > .001 || a.Extent.Subtract(matrix.Vec3{3, 4, 1}).Length() > .001 {
		t.Fatal(a)
	}
}
