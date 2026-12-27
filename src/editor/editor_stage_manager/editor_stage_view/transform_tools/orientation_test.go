// Copyright (c) 2015-present Brent Farris. MIT License.

package transform_tools

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func TestOrientationHitTargets(t *testing.T) {
	cam := cameras.ToTurntable(cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3Zero()))
	cam.SetYawPitchZoom(35, -32, 6)
	cam.SetLookAt(matrix.Vec3Zero())
	for _, s := range []matrix.Float{1, 1.5, 2} {
		l := orientationAxes(cam, matrix.Vec2{800, 600}, s)
		if l.pick(l.center) != -1 {
			t.Fatal("empty hub should only orbit")
		}
		for _, tip := range l.tips {
			for _, p := range []matrix.Vec2{tip.at, matrix.Vec2Lerp(l.center, tip.at, .5)} {
				if got := l.pick(p); got != tip.id {
					t.Fatalf("scale %g: picked %d at %v, want %d", s, got, p, tip.id)
				}
			}
		}
	}
}

func TestOrientationDragThreshold(t *testing.T) {
	cam := cameras.ToTurntable(cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3Zero()))
	pivot := matrix.Vec3{3, 2, 1}
	cam.SetYawPitchZoom(15, -25, 7)
	cam.SetLookAt(pivot)
	before := cam.View()
	d := orientationDrag{active: true, yawSign: 1}
	d.move(cam, matrix.Vec2{5, 2}, 2)
	if d.orbit || cam.View() != before {
		t.Fatal("click jitter changed view")
	}
	d.move(cam, matrix.Vec2{100, -60}, 2)
	if !d.orbit || cam.View() == before || cam.LookAt() != pivot || cam.Zoom() != 7 {
		t.Fatal("failed to orbit about the original pivot")
	}
	d.move(cam, d.start, 2)
	if !d.orbit || !matrix.Mat4ApproxTo(cam.View(), before, .0001) {
		t.Fatal("returning to press should retain drag ownership")
	}
}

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
	for i, side := range viewSides {
		OrientView(cam, side.sign)
		layout := orientationAxes(cam, matrix.Vec2{800, 600}, 1)
		if got := layout.target(layout.pick(layout.center)); got != viewSides[i^1].sign {
			t.Fatalf("clicking the hub from %s should reverse it, got %s", side.sign, got)
		}
	}
	if OrientView(cam, "Z") {
		t.Fatal("unsigned axis accepted")
	}
}
