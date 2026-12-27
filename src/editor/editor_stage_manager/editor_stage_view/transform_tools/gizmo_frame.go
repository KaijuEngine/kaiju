package transform_tools

import (
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// Axes 0–2 select one axis, or exclude that axis for a plane.
// Axis 3 is the center, 4 the outer ring and 5 the trackball.
type gizmoHandle struct {
	kind  ToolState
	axis  int
	plane bool
}

// Drawing, picking and dragging share one viewport-local, Y-up frame.
// The handles use a parallel projection at the pivot's depth, even in
// perspective, so a ring stays centered and handles stay a constant size.
type gizmoFrame struct {
	cam                  cameras.Camera
	size, center, cursor matrix.Vec2
	pivot                matrix.Vec3
	// Zero selects world axes. Local drags retain their initial basis.
	basis                        matrix.Quaternion
	axes                         [3]matrix.Vec2
	visible, rotationVisible     [3]bool
	mode                         ToolState
	length, width, tolerance     matrix.Float
	opacity, animation, dt, unit matrix.Float
	active                       gizmoHandle
	scale                        matrix.Vec3
	angle, snap                  matrix.Float
	start                        matrix.Vec2
}

func (f *gizmoFrame) setup(cam cameras.Camera, mode editor_controls.EditorCameraMode, size matrix.Vec2, pivot matrix.Vec3, settings editor_settings.GizmoSettings) bool {
	if cam == nil || size.X() < 2 || size.Y() < 2 || pivot.IsNaN() {
		return false
	}
	f.cam, f.size, f.pivot = cam, size, pivot
	f.length = matrix.Float(min(max(settings.Size, 60), 220))
	f.width = matrix.Float(min(max(settings.Thickness, 1), 8))
	f.tolerance = matrix.Float(min(max(settings.HitRadius, 4), 20))
	f.opacity = matrix.Float(min(max(settings.Opacity, 0.2), 1))
	f.animation = matrix.Float(min(max(settings.Animation, 0), 1))
	f.scale = matrix.Vec3One()
	depth := matrix.Float(1)
	if !cam.IsOrthographic() {
		depth = -matrix.Mat4MultiplyVec4(cam.View(), pivot.AsVec4()).Z()
		if depth <= matrix.Float(cam.NearPlane()) {
			return false
		}
	}
	f.unit = 2 * depth / (size.Y() * matrix.Abs(cam.Projection()[matrix.Mat4x1y1]))
	if !(f.unit > 0 && f.unit < matrix.FloatMax) {
		return false
	}
	f.center = f.project(pivot)
	right, up := f.toAxes(cam.Right()), f.toAxes(cam.Up())
	normal := -1
	switch mode {
	case editor_controls.EditorCameraMode2d, editor_controls.EditorCameraModeFront:
		normal = matrix.Vz
	case editor_controls.EditorCameraModeTop:
		normal = matrix.Vy
	case editor_controls.EditorCameraModeSide, editor_controls.EditorCameraModeLeft, editor_controls.EditorCameraModeRight:
		normal = matrix.Vx
	}
	if normal >= 0 && !f.basis.IsZero() {
		// In a fixed pane only suppress an axis actually normal to the pane.
		normal = -1
		for i := range 3 {
			if right[i]*right[i]+up[i]*up[i] < .000001 {
				normal = i
			}
		}
	}
	for i := range 3 {
		f.axes[i] = matrix.Vec2{right[i], up[i]}
		f.visible[i] = i != normal
		f.rotationVisible[i] = normal < 0 || i == normal
	}
	return true
}

func (f *gizmoFrame) toAxes(world matrix.Vec3) matrix.Vec3 {
	if f.basis.IsZero() {
		return world
	}
	inverse := f.basis
	inverse.Conjugate()
	return inverse.MultiplyVec3(world)
}

func (f *gizmoFrame) toWorld(local matrix.Vec3) matrix.Vec3 {
	if f.basis.IsZero() {
		return local
	}
	return f.basis.MultiplyVec3(local)
}

func (f *gizmoFrame) project(p matrix.Vec3) matrix.Vec2 {
	pt, ok := matrix.Mat4ToViewportSpace(p, f.cam.View(), f.cam.Projection(), f.size)
	if !ok {
		return matrix.Vec2{-1e5, -1e5}
	}
	return pt.AsVec2()
}

func (f *gizmoFrame) ray(p matrix.Vec2) geometry.Ray {
	return cameras.ViewportRay(f.cam, p, f.size)
}
