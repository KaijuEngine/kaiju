// Copyright (c) 2015-present Brent Farris. MIT License.

package cameras

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestPerspectiveFrustumDepthRange(t *testing.T) {
	cam := NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero())
	cam.SetNearPlane(.01)
	for _, far := range []matrix.Float{9500, 10000} {
		cam.SetFarPlane(float32(far))
		for _, tc := range []struct {
			name     string
			eye, dir matrix.Vec3
		}{
			{"origin", matrix.Vec3Zero(), matrix.Vec3ViewForward()},
			{"translated", matrix.Vec3{40, 20, -75}, matrix.Vec3ViewForward()},
			{"rotated", matrix.Vec3{40, 20, -75}, matrix.Vec3{2, -1, -2}},
		} {
			cam.SetPositionAndLookAt(tc.eye, tc.eye.Add(tc.dir))
			forward := tc.dir.Normal()
			check := func(depth, extent matrix.Float, want bool) {
				t.Helper()
				box := geometry.AABBFromWidth(tc.eye.Add(forward.Scale(depth)), extent)
				if got := box.IntersectsFrustum(cam.Frustum()); got != want {
					t.Errorf("%s far=%g depth=%g: visible=%t, want %t", tc.name, far, depth, got, want)
				}
			}
			check(.009, .0001, false)
			check(.011, .0001, true)
			check(9350, 1, true)
			check(far-1, .1, true)
			check(far, .1, true) // Straddles the far plane.
			check(far+1, .1, false)
		}
	}
}

func TestTurntableSnapshotFarPlane(t *testing.T) {
	cam := ToTurntable(NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero()))
	cam.SetFarPlane(9500)
	cam.SetLookAt(matrix.Vec3{100, -20, 50})
	cam.SetYawPitchZoom(35, -25, 16)

	// Off-axis bounds are clipped by view depth, not distance to the eye.
	center := cam.Position().Add(cam.ViewForward().Scale(9499)).Add(cam.Right().Scale(1000))
	box := geometry.AABBFromWidth(center, .1)
	snapshot := NewSnapshotCamera(cam)
	cam.SetFarPlane(9498)
	if !box.IntersectsFrustum(snapshot.Frustum()) || box.IntersectsFrustum(cam.Frustum()) {
		t.Fatal("off-axis box should be inside the captured view and beyond the updated far plane")
	}
}
