package ui

import (
	"testing"
	"weak"

	"kaijuengine.com/matrix"
)

func TestNESPaintTransformHitTest(t *testing.T) {
	u := testLayoutUI(16, 16)
	var man Manager
	u.man = weak.Make(&man)
	u.Entity().Transform.SetPosition(matrix.Vec3{18, -28, 0})
	u.ToPanel().SetPaintOrigin(matrix.Vec2{0, 0})
	u.ToPanel().SetPaintScale(matrix.Vec2{2, 2})
	if !u.PaintContainsPoint(matrix.Vec2{39, -40}) {
		t.Fatal("transformed painted box cannot be hit")
	}
	if u.PaintContainsPoint(matrix.Vec2{45, -40}) {
		t.Fatal("shadow/ink inflated clickable box")
	}
	u.ToPanel().SetPaintScale(matrix.Vec2{0, 0})
	if u.PaintContainsPoint(matrix.Vec2{18, -28}) {
		t.Fatal("singular transform is hittable")
	}
}
