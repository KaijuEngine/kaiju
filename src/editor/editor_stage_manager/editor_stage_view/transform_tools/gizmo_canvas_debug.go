//go:build editor && debug

package transform_tools

import (
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

// PreviewGizmos exercises the same retained drawings first idle, then during a
// drag. Used by the editor integration test without requiring an open project.
func PreviewGizmos(host *engine.Host) {
	canvas := new(gizmoCanvas)
	canvas.init(host, nil)
	draw := func(drag bool) {
		size := matrix.NewVec2(host.Window.Width(), host.Window.Height())
		canvas.begin(size)
		bg := matrix.Color{.105, .125, .16, 1}
		canvas.triangle(matrix.Vec2{}, matrix.Vec2{size.X(), 0}, size, bg)
		canvas.triangle(matrix.Vec2{}, matrix.Vec2{0, size.Y()}, size, bg)
		cam := cameras.NewStandardCamera(float32(size.X()), float32(size.Y()), float32(size.X()), float32(size.Y()), matrix.Vec3{6, 4, 8})
		cam.SetLookAt(matrix.Vec3Zero())
		for i, mode := range []ToolState{ToolStateMove, ToolStateRotate, ToolStateScale, ToolStateMove, ToolStateRotate, ToolStateUnified} {
			if i == 3 {
				cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 10}, matrix.Vec3Zero())
			} else if i == 4 {
				cam.SetPositionAndLookAt(matrix.Vec3{6, 4, 8}, matrix.Vec3Zero())
			}
			f := gizmoFrame{mode: mode}
			f.setup(cam, editor_controls.EditorCameraMode3d, size, matrix.Vec3Zero(), editor_settings.DefaultGizmoSettings())
			f.center = matrix.Vec2{matrix.Float((float32(i%3) + .5)) * size.X() / 3, matrix.Float((1.5 - float32(i/3))) * size.Y() / 2}
			if drag {
				switch i {
				case 2:
					f.active = gizmoHandle{kind: ToolStateScale, axis: 3}
					f.scale = matrix.Vec3One().Scale(1.35)
					canvas.label(f.center.Add(matrix.Vec2{0, -110}), "1.35×", matrix.ColorWhite())
				case 4:
					f.active = gizmoHandle{kind: ToolStateRotate, axis: 4}
					f.angle = 70
					f.start = f.center.Add(matrix.Vec2{100, 0})
					f.cursor = f.center.Add(matrix.Vec2{38, 104})
					canvas.label(f.readoutPosition(), canvas.messages().Label("editor.stage.ui.rotate", "Rotate")+" "+canvas.messages().Label("editor.view", "View")+"   "+angleCaption(f.angle), matrix.ColorWhite())
				}
			}
			var handles gizmoHandles
			var hover gizmoHandle
			if i == 0 || i == 3 {
				hover = gizmoHandle{kind: ToolStateMove, axis: matrix.Vz}
				f.cursor = f.center.Add(shaftVector(&f, hover.axis))
			}
			handles.draw(canvas, &f, hover)
		}
		canvas.end()
	}
	draw(false)
	host.RunAfterFrames(4, func() { draw(true) })
}
