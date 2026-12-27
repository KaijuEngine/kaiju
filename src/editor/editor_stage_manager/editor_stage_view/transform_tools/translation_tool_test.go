/******************************************************************************/
/* translation_tool_test.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"testing"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/matrix"
)

func TestTranslateAxisPlaneDepthAndScreen(t *testing.T) {
	f := testFrame(t, true, matrix.Vec2{800, 600}, matrix.Vec3Zero())
	for _, tc := range []struct {
		axis  int
		plane bool
		want  matrix.Vec3
	}{
		{0, false, matrix.Vec3{.2, 0, 0}},
		{2, false, matrix.Vec3{0, 0, .3}},
		{2, true, matrix.Vec3{.2, .3, 0}},
		{3, false, matrix.Vec3{.2, .3, 0}},
	} {
		h := gizmoHandle{kind: ToolStateMove, axis: tc.axis, plane: tc.plane}
		got := moveVector(&f, h, matrix.Vec2{20, 30})
		if !matrix.Vec3Approx(got, tc.want) {
			t.Errorf("%+v got %v", tc, got)
		}
	}
}

func TestLocalGizmoProjectedDragsAndRotations(t *testing.T) {
	f := testFrame(t, false, matrix.Vec2{800, 600}, matrix.Vec3Zero())
	f.basis = matrix.QuaternionFromEuler(matrix.Vec3{17, 38, 26})
	if !f.setup(f.cam, editor_controls.EditorCameraMode3d, f.size, matrix.Vec3{.5, .2, 0}, editor_settings.DefaultGizmoSettings()) {
		t.Fatal("frame")
	}
	for i := range 3 {
		h := gizmoHandle{kind: ToolStateMove, axis: i}
		if depthAxis(&f, i) {
			t.Fatalf("unexpected collapsed axis %d", i)
		}
		want := f.basis.Rotate(gizmoAxis(i))
		cursor := f.project(f.pivot.Add(want)).Subtract(f.center)
		if got := moveVector(&f, h, cursor); !matrix.Vec3ApproxTo(got, want, .001) {
			t.Fatalf("move %d got %v want %v", i, got, want)
		}
		h.plane = true
		plane := f.basis.Rotate(gizmoAxis((i + 1) % 3).Add(gizmoAxis((i + 2) % 3)))
		cursor = f.project(f.pivot.Add(plane)).Subtract(f.center)
		if got := moveVector(&f, h, cursor); !matrix.Vec3ApproxTo(got, plane, .001) {
			t.Fatalf("plane %d got %v want %v", i, got, plane)
		}
		d := gizmoDrag{handle: gizmoHandle{kind: ToolStateRotate, axis: i}}
		q := d.rotate(&f, 1, 90, true)
		if !matrix.Vec3ApproxTo(q.Rotate(f.toWorld(gizmoAxis((i+1)%3))), f.toWorld(gizmoAxis((i+2)%3)), .0001) {
			t.Fatalf("rotation axis %d", i)
		}
	}
}

func TestPerspectiveDragTracksCursor(t *testing.T) {
	f := testFrame(t, false, matrix.Vec2{800, 600}, matrix.Vec3Zero())
	f.cam.SetPositionAndLookAt(matrix.Vec3{6, 4, 8}, matrix.Vec3Zero())
	if !f.setup(f.cam, editor_controls.EditorCameraMode3d, f.size, matrix.Vec3{.5, .2, 0}, editor_settings.DefaultGizmoSettings()) {
		t.Fatal("frame")
	}
	for _, want := range []matrix.Vec3{{2, 0, 0}, {2, 1, 0}} {
		h := gizmoHandle{kind: ToolStateMove, axis: 0}
		if want.Y() != 0 {
			h.axis = 2
			h.plane = true
		}
		m := f.project(f.pivot.Add(want)).Subtract(f.center)
		got := moveVector(&f, h, m)
		if !matrix.Vec3ApproxTo(got, want, .001) {
			t.Fatalf("drag %v got %v want %v", m, got, want)
		}
	}
}

func TestScaleReciprocalAndPlanes(t *testing.T) {
	f := testFrame(t, true, matrix.Vec2{800, 600}, matrix.Vec3Zero())
	for _, h := range []gizmoHandle{{axis: 0}, {axis: 2, plane: true}, {axis: 3}} {
		m := matrix.Vec2{106, 106}
		plus := scaleVector(&f, h, m, 0, 0, false)
		minus := scaleVector(&f, h, m.Negative(), 0, 0, false)
		if !matrix.Vec3Approx(plus.Multiply(minus), matrix.Vec3One()) {
			t.Errorf("not reciprocal %v %v", plus, minus)
		}
		for i, v := range plus {
			if (v > 1) != (i == 0 || i == 1 && h.plane || h.axis == 3) {
				t.Errorf("bad scale %v for %+v", plus, h)
			}
		}
	}
}
