/******************************************************************************/
/* transform_gizmo_test.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"testing"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func testFrame(t *testing.T, ortho bool, size matrix.Vec2, pivot matrix.Vec3) gizmoFrame {
	t.Helper()
	cam := cameras.NewStandardCamera(float32(size.X()), float32(size.Y()), float32(size.X()), float32(size.Y()), matrix.Vec3{0, 0, 10})
	if ortho {
		cam = cameras.NewStandardCameraOrthographic(8, 6, float32(size.X()), float32(size.Y()), matrix.Vec3{0, 0, 10})
	}
	cam.SetLookAt(matrix.Vec3Zero())
	var f gizmoFrame
	if !f.setup(cam, editor_controls.EditorCameraMode3d, size, pivot, editor_settings.DefaultGizmoSettings()) {
		t.Fatal("invalid frame")
	}
	return f
}

func TestGizmoConstantPixelsAndRays(t *testing.T) {
	for _, ortho := range []bool{false, true} {
		for _, size := range []matrix.Vec2{{800, 600}, {400, 300}} {
			for _, pivot := range []matrix.Vec3{{0, 0, 0}, {1, 1, -10}} {
				f := testFrame(t, ortho, size, pivot)
				if got := f.project(pivot.Add(matrix.Vec3Right().Scale(f.unit*f.length))).X() - f.center.X(); !matrix.ApproxTo(got, 106, .001) {
					t.Fatalf("length %v", got)
				}
				ray := f.ray(f.center)
				if d := ray.Direction.Cross(pivot.Subtract(ray.Origin)).Length(); d > .001 {
					t.Fatalf("ortho=%v pivot %v ray missed by %v", ortho, pivot, d)
				}
				if f.center.Y() < size.Y()*.5 {
					t.Fatalf("inverted screen y %v", f.center)
				}
			}
		}
	}
}

func TestGizmoFixedViews(t *testing.T) {
	f := testFrame(t, true, matrix.Vec2{800, 600}, matrix.Vec3Zero())
	for mode, normal := range map[editor_controls.EditorCameraMode]int{
		editor_controls.EditorCameraModeFront: 2, editor_controls.EditorCameraMode2d: 2, editor_controls.EditorCameraModeTop: 1, editor_controls.EditorCameraModeSide: 0, editor_controls.EditorCameraModeLeft: 0, editor_controls.EditorCameraModeRight: 0, editor_controls.EditorCameraMode3d: -1,
	} {
		f.setup(f.cam, mode, f.size, f.pivot, editor_settings.DefaultGizmoSettings())
		for i := range 3 {
			if f.visible[i] != (i != normal) || f.rotationVisible[i] != (normal == -1 || normal == i) {
				t.Fatalf("mode %d visibility %v %v", mode, f.visible, f.rotationVisible)
			}
		}
	}
}

func TestGizmoNumbers(t *testing.T) {
	for s, want := range map[string]matrix.Float{"360/7": 360.0 / 7, "25cm": .25, "-100mm": -.1, "2.5": 2.5, "(2+3)*4": 20} {
		got, ok := gizmoNumber(s, ToolStateMove)
		if !ok || !matrix.Approx(got, want) {
			t.Errorf("%q -> %v %t", s, got, ok)
		}
	}
	if got, ok := gizmoNumber("*1.5", ToolStateScale); !ok || got != 1.5 {
		t.Fatal("scale multiplier")
	}
	for _, s := range []string{"0", "-1", "1/0", "2//3", "1e999", "NaN", "", "2cm"} {
		if _, ok := gizmoNumber(s, ToolStateScale); ok {
			t.Errorf("accepted %q", s)
		}
	}
}
