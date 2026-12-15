/******************************************************************************/
/* rotation_tool_test.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestRotationSnappedPreviewAndTurns(t *testing.T) {
	f := testFrame(t, false, matrix.Vec2{800, 600}, matrix.Vec3Zero())
	f.snap = 15
	d := gizmoDrag{handle: gizmoHandle{kind: ToolStateRotate, axis: 2}, start: f.center.Add(matrix.Vec2{90, 0})}
	d.last = d.start
	for i := 1; i <= 5; i++ {
		a := matrix.Deg2Rad(matrix.Float(i)*90 + 3)
		f.cursor = f.center.Add(matrix.Vec2{matrix.Cos(a) * 90, matrix.Sin(a) * 90})
		q := d.rotate(&f, 1, 0, false)
		if f.angle != matrix.Float(90*i) {
			t.Fatalf("angle %v", f.angle)
		}
		if i == 5 && !matrix.Vec3ApproxTo(q.MultiplyVec3(matrix.Vec3Right()), matrix.Vec3Up(), .001) {
			t.Fatalf("rotation %v", q)
		}
		d.last = f.cursor
	}
}
