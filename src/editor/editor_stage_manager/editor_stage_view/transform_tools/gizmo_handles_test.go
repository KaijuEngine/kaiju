/******************************************************************************/
/* gizmo_handles_test.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"testing"

	"kaijuengine.com/matrix"
)

func handleTestFrame(mode ToolState) gizmoFrame {
	return gizmoFrame{
		mode: mode, center: matrix.Vec2{300, 200}, size: matrix.Vec2{600, 400},
		axes:            [3]matrix.Vec2{{1, 0}, {0, 1}, {0, 0}},
		visible:         [3]bool{true, true, true},
		rotationVisible: [3]bool{true, true, true},
		length:          106, width: 3, opacity: 1, tolerance: 9,
	}
}

func TestMoveAxisLabel(t *testing.T) {
	f := handleTestFrame(ToolStateMove)
	if got := moveAxisLabel(nil, &f, matrix.Vx); got != "World +X" {
		t.Fatal(got)
	}
	if got := moveAxisLabel(nil, &f, matrix.Vz); got != "World +Z toward you" {
		t.Fatal(got)
	}
	f.axes[matrix.Vx] = matrix.Vec2Left()
	if got := moveAxisLabel(nil, &f, matrix.Vz); got != "World +Z away from you" {
		t.Fatal(got)
	}
}

func TestHandleAcquisition(t *testing.T) {
	for _, mode := range []ToolState{ToolStateMove, ToolStateScale} {
		f := handleTestFrame(mode)
		var handles gizmoHandles
		for _, test := range []struct {
			offset matrix.Vec2
			want   gizmoHandle
		}{
			{matrix.Vec2{60, 8}, gizmoHandle{kind: mode, axis: 0}},
			{matrix.Vec2{60, 10}, gizmoHandle{}},
			{matrix.Vec2{117, -4}, gizmoHandle{kind: mode, axis: 0}},
			{matrix.Vec2{-8, 52}, gizmoHandle{kind: mode, axis: 1}},
			{matrix.Vec2{31, 32}, gizmoHandle{kind: mode, axis: 2, plane: true}},
			{matrix.Vec2{9, -8}, gizmoHandle{kind: mode, axis: 3}},
			{matrix.Vec2{-31, -31}, gizmoHandle{kind: mode, axis: 2}},
		} {
			f.cursor = f.center.Add(test.offset)
			if got := handles.pick(&f); got != test.want {
				t.Errorf("mode %d @ %v: got %+v, want %+v", mode, test.offset, got, test.want)
			}
		}
		f.visible[2] = false
		if hit := handles.pick(&f); hit.kind != ToolStateNone {
			t.Errorf("hidden depth handle captured input: %+v", hit)
		}
	}
}

func TestGizmoHandleHysteresis(t *testing.T) {
	f := handleTestFrame(ToolStateMove)
	f.visible[2] = false
	f.axes[1] = matrix.Vec2{.95, .3}
	var handles gizmoHandles
	for _, test := range []struct {
		y    matrix.Float
		want int
	}{{1, 0}, {7, 0}, {9, 1}, {6, 1}, {3, 0}} {
		f.cursor = f.center.Add(matrix.Vec2{40, test.y})
		if got := handles.pick(&f); got != (gizmoHandle{kind: ToolStateMove, axis: test.want}) {
			t.Errorf("y=%v: got %+v, want axis %d", test.y, got, test.want)
		}
	}
}

func TestUnifiedHandleAcquisition(t *testing.T) {
	f := handleTestFrame(ToolStateUnified)
	f.visible[2] = false
	f.rotationVisible = [3]bool{false, false, true}
	var handles gizmoHandles
	for _, test := range []struct {
		offset matrix.Vec2
		want   gizmoHandle
	}{
		{matrix.Vec2{106, 0}, gizmoHandle{kind: ToolStateMove, axis: 0}},
		{matrix.Vec2{129, 0}, gizmoHandle{kind: ToolStateScale, axis: 0}},
		{matrix.Vec2{60, 60}, gizmoHandle{kind: ToolStateRotate, axis: 2}},
		{matrix.Vec2{-60, -60}, gizmoHandle{}},
		{matrix.Vec2{0, 150}, gizmoHandle{kind: ToolStateRotate, axis: 4}},
	} {
		f.cursor = f.center.Add(test.offset)
		if got := handles.pick(&f); got != test.want {
			t.Errorf("@ %v: got %+v, want %+v", test.offset, got, test.want)
		}
	}
}

func TestUnifiedHandleHover(t *testing.T) {
	f := handleTestFrame(ToolStateUnified)
	f.dt = 1.0 / 60
	for _, id := range []gizmoHandle{{kind: ToolStateScale, axis: 0}, {kind: ToolStateRotate, axis: 2}} {
		var h gizmoHandles
		f.animation = 1
		f.cursor = f.center.Add(matrix.Vec2{-200, 0})
		far, _ := h.style(&f, id)
		f.cursor = f.center.Add(matrix.Vec2{129, 0})
		if id.kind == ToolStateRotate {
			f.cursor = f.center.Add(matrix.Vec2{60, 60})
		}
		near, _ := h.style(&f, id)
		if far.A() <= 0 || far.A() >= near.A() || near.A() != 1 {
			t.Errorf("secondary control %+v opacity far %g near %g", id, far.A(), near.A())
		}
		h.setHover(&f, id)
		_, initial := h.style(&f, id)
		h.setHover(&f, id)
		_, next := h.style(&f, id)
		if initial <= 0 || next <= initial || next >= 1 {
			t.Errorf("expected progressive hover feedback, got %g then %g", initial, next)
		}
		f.animation = 0
		h.setHover(&f, id)
		_, instant := h.style(&f, id)
		if instant != 1 {
			t.Errorf("disabled animation should highlight immediately, got %g", instant)
		}
	}
}

func TestUnifiedArcsStayAccessibleBesidePlanesAndDepthTips(t *testing.T) {
	f := handleTestFrame(ToolStateUnified)
	for _, axes := range [][3]matrix.Vec2{
		f.axes,
		{{.8, -.22}, {0, .929}, {-.6, -.297}},
		{{.707, 0}, {0, 1}, {-.707, 0}},
	} {
		f.axes = axes
		for axis := range 3 {
			var h gizmoHandles
			ring := newHandleRing(&f, axis)
			f.cursor = ring.points[ring.segments/2]
			if got := h.pick(&f); got != (gizmoHandle{kind: ToolStateRotate, axis: axis}) {
				t.Errorf("axes %v, arc %d midpoint captured by %+v", axes, axis, got)
			}
		}
	}
}

func TestUnifiedArcGeometryAndPicking(t *testing.T) {
	f := handleTestFrame(ToolStateUnified)
	for _, axes := range [][3]matrix.Vec2{
		{{.988, -.056}, {0, .934}, {-.156, -.354}}, // shallow perspective
		{{.707, 0}, {0, 1}, {.707, 0}},             // coincident shafts
		{{-.8, .22}, {0, .929}, {-.6, -.297}},      // reverse view
		f.axes,                                     // end-on depth handle
	} {
		f.axes = axes
		for _, length := range []matrix.Float{60, 106, 220} {
			f.length = length
			for axis := range 3 {
				want := gizmoHandle{kind: ToolStateRotate, axis: axis}
				arc := newHandleRing(&f, axis)
				if arc.segments < 2 {
					t.Fatalf("missing arc %d at %v", axis, axes)
				}
				for i, p := range arc.points[:arc.segments+1] {
					if !matrix.ApproxTo(p.Distance(f.center), ringRadius(&f, axis), .001) {
						t.Fatalf("arc %d changed radius at sample %d, axes %v", axis, i, axes)
					}
					if i > 0 && handleCross(arc.points[i-1].Subtract(f.center), p.Subtract(f.center)) <= 0 {
						t.Fatalf("arc %d doubles back at sample %d, axes %v", axis, i, axes)
					}
					var h gizmoHandles
					f.cursor = p
					if got := h.pick(&f); got != want {
						t.Fatalf("arc %d sample %d at length %g, axes %v picked %+v", axis, i, length, axes, got)
					}
				}
				f.active = want
				dial := newHandleRing(&f, axis)
				if d := dial.distance(f.cursor); d > .1 {
					t.Fatalf("dial jumped %g px on press", d)
				}
				f.active = gizmoHandle{}
			}
		}
	}
}

func TestRotationHandleAcquisition(t *testing.T) {
	f := handleTestFrame(ToolStateRotate)
	var handles gizmoHandles
	for _, test := range []struct {
		offset matrix.Vec2
		axis   int
	}{
		{matrix.Vec2{-2, 1}, 3},
		{matrix.Vec2{5, 56}, 0},
		{matrix.Vec2{42, -7}, 1},
		{matrix.Vec2{70, 70}, 2},
		{matrix.Vec2{80, -80}, 4},
	} {
		f.cursor = f.center.Add(test.offset)
		if got := handles.pick(&f); got != (gizmoHandle{kind: ToolStateRotate, axis: test.axis}) {
			t.Errorf("@ %v: got %+v, want axis %d", test.offset, got, test.axis)
		}
	}
	f.rotationVisible = [3]bool{false, false, true}
	f.cursor = f.center.Add(matrix.Vec2{7, 55})
	if got := handles.pick(&f); got.kind != ToolStateNone {
		t.Errorf("hidden ring captured input: %+v", got)
	}
}

func TestRingAnglesMatchProjectedDial(t *testing.T) {
	f := handleTestFrame(ToolStateRotate)
	f.axes[1] = matrix.Vec2{0, -.6}
	f.axes[2] = matrix.Vec2{0, .8}
	for _, axis := range []int{0, 1, 2, 3, 4} {
		if got := ringAngle(&f, axis, f.center); got != 0 {
			t.Errorf("center start = %v", got)
		}
		u, v := dialBasis(&f, axis)
		for _, degrees := range []int{-150, -45, 0, 15, 90, 160} {
			want := matrix.Deg2Rad(degrees)
			cursor := f.center.Add(u.Scale(83 * matrix.Cos(want))).Add(v.Scale(83 * matrix.Sin(want)))
			if got := ringAngle(&f, axis, cursor); !matrix.ApproxTo(got, want, .0001) {
				t.Errorf("angle for axis %d = %f, want %f", axis, got, want)
			}
		}
	}
	if got := angleCaption(-737.5); got != "-2 turns  17.50°" {
		t.Errorf("multi-turn caption = %q", got)
	}
}
