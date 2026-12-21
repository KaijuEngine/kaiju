package engine

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestNavigationHeading(t *testing.T) {
	for _, tc := range []struct {
		name         string
		root         bool
		parent, tilt matrix.Vec3
	}{
		{name: "root", root: true},
		{name: "banked root", root: true, tilt: matrix.Vec3{-10, 0, 12}},
		{name: "identity parent"},
		{name: "rotated parent", parent: matrix.Vec3{12, 35, -8}},
		{name: "banked", parent: matrix.Vec3{-8, -40, 22}, tilt: matrix.Vec3{15, 0, -10}},
		{name: "vertical", tilt: matrix.Vec3{90, 0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var actor, parent matrix.Transform
			actor.Initialize(nil)
			if !tc.root {
				parent.Initialize(nil)
				parent.SetRotation(tc.parent)
				actor.SetParent(&parent)
			}
			actor.SetWorldRotation(tc.tilt)
			tilt := matrix.QuaternionFromEuler(tc.tilt)
			for _, yaw := range []matrix.Float{-165.5, -180, 179, 135, 91, 90, 89, 45, 0, -45, -89, -90, -91, -135, 180} {
				want := matrix.QuaternionFromEuler(matrix.Vec3{0, yaw, 0}).Multiply(tilt).ToMat4()
				for tick := range 75 {
					setNavigationHeading(&actor, yaw)
					got := actor.WorldMatrix()
					if !matrix.Vec3ApproxTo(got.Forward(), want.Forward(), .001) || !matrix.Vec3ApproxTo(got.Up(), want.Up(), .001) {
						t.Fatalf("yaw %g tick %d: forward %v up %v, want %v and %v", yaw, tick, got.Forward(), got.Up(), want.Forward(), want.Up())
					}
				}
			}
		})
	}
}
