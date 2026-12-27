// Copyright (c) 2015-present Brent Farris. MIT License.

package transform_tools

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func TestSignedViewSides(t *testing.T) {
	cam := cameras.ToTurntable(cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3Zero()))
	pivot := matrix.Vec3{1, -2, 3}
	cam.SetYawPitchZoom(32, -17, 7)
	cam.SetLookAt(pivot)
	projection := cam.Projection()
	for i, axis := range []string{"-X", "+X", "-Y", "+Y", "-Z", "+Z"} {
		side := gizmoAxis(i / 2).Scale(matrix.Float(2*(i%2) - 1))
		if !OrientView(cam, axis) || !matrix.Vec3ApproxTo(cam.Position(), pivot.Add(side.Scale(7)), .0001) ||
			!matrix.Vec3ApproxTo(cam.ViewForward(), side.Negative(), .0001) || cam.Projection() != projection || cam.LookAt() != pivot {
			t.Fatalf("side %s: eye %v, target %v, direction %v", axis, cam.Position(), cam.LookAt(), cam.ViewForward())
		}
	}
	if OrientView(cam, "Z") {
		t.Fatal("unsigned axis accepted")
	}
}
