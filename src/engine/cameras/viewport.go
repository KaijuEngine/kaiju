// Copyright (c) 2015-present Brent Farris. MIT License.

package cameras

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// ViewportRay casts from bottom-left pane pixels, matching Mat4ToViewportSpace.
// Preserve the legacy RayCast input origins of both camera types.
func ViewportRay(cam Camera, p, size matrix.Vec2) geometry.Ray {
	if size.X() <= 0 || size.Y() <= 0 {
		return geometry.Ray{}
	}
	if cam.IsOrthographic() {
		p[1] = size.Y() - p.Y()
	}
	vp := cam.Viewport()
	return cam.RayCast(matrix.Vec2{p.X() * vp.Z() / size.X(), p.Y() * vp.W() / size.Y()})
}

// Live and captured cameras must agree on projection, picking and pixel bars.
func cameraRay(cam Camera, cursor matrix.Vec2, pos matrix.Vec3, pixels PixelLayout) geometry.Ray {
	viewport := cam.Viewport()
	x := 2*cursor.X()/viewport.Z() - 1
	y := 1 - 2*cursor.Y()/viewport.W()
	if pixels.Active() {
		point, ok := pixels.localPoint(cursor)
		if !ok {
			return geometry.Ray{}
		}
		x, y = point[0], point[1]
	}
	if cam.IsOrthographic() {
		origin := pos.Add(cam.Right().Scale(x * matrix.Float(cam.Width()) / 2)).Add(cam.Up().Scale(y * matrix.Float(cam.Height()) / 2))
		return geometry.Ray{Origin: origin, Direction: ViewForward(cam)}
	}
	eye := matrix.Vec4MultiplyMat4(matrix.Vec4{x, y, -1, 1}, cam.InverseProjection())
	world := matrix.Vec4MultiplyMat4(matrix.Vec4{eye.X(), eye.Y(), -1, 0}, cam.View())
	return geometry.Ray{Origin: pos, Direction: world.AsVec3().Normal()}
}
