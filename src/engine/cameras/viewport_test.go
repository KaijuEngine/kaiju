// Copyright (c) 2015-present Brent Farris. MIT License.

package cameras

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestViewportProjectionRayRoundTrip(t *testing.T) {
	size := matrix.Vec2{480, 270}
	eye := matrix.Vec3{4, 2, 8}
	for _, cam := range []*StandardCamera{
		NewStandardCamera(960, 540, 960, 540, eye),
		NewStandardCameraOrthographic(16, 9, 960, 540, eye),
	} {
		cam.SetLookAt(matrix.Vec3Zero())
		point := cam.Right().Scale(1.8).Add(cam.Up().Scale(.75))
		for _, view := range []Camera{cam, NewSnapshotCamera(cam)} {
			p, ok := matrix.Mat4ToViewportSpace(point, view.View(), view.Projection(), size)
			if !ok || p.X() < size.X()/2 || p.Y() < size.Y()/2 || p.Z() < 0 || p.Z() > 1 {
				t.Fatalf("projection %v", p)
			}
			ray := ViewportRay(view, p.AsVec2(), size)
			if ray.Direction.Dot(ViewForward(view)) <= 0 || ray.Direction.Cross(point.Subtract(ray.Origin)).Length() > .0001 {
				t.Fatalf("ortho %v: ray %+v missed %v", view.IsOrthographic(), ray, point)
			}
		}
	}
}
