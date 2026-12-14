package cameras

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestSingleFrustumCaptureReusesProjection(t *testing.T) {
	for _, camera := range []*StandardCamera{
		NewStandardCamera(320, 240, 320, 240, matrix.Vec3Backward()),
		NewStandardCameraOrthographic(320, 240, 320, 240, matrix.Vec3Backward()),
	} {
		var snapshot SnapshotCamera
		snapshot.Capture(camera)
		for _, n := range []uint8{1, 0, 1} {
			camera.SetNumCSMCascades(n)
			camera.SetFarPlane(900)
			snapshot.Capture(camera)
			if got := snapshot.LightFrustumCSMProjections(); len(got) != 1 || got[0] != camera.Projection() {
				t.Fatalf("setting %d kept stale projections: %v", n, got)
			}
			if snapshot.NumCSMCascades() != 1 || snapshot.CSMCascadeDistances()[0] != camera.FarPlane() {
				t.Fatal("single cascade must cover the full camera range")
			}
			if allocs := testing.AllocsPerRun(100, func() {
				camera.SetPosition(matrix.Vec3{1, 2, 3})
				snapshot.Capture(camera)
			}); allocs != 0 {
				t.Fatalf("camera setting %d allocated %g times per capture", n, allocs)
			}
		}
	}
}

func TestCascadeCaptureUsesUpdatedIndependentProjectionCache(t *testing.T) {
	primary := NewStandardCamera(320, 240, 320, 240, matrix.Vec3Backward())
	oldProjection := primary.LightFrustumCSMProjections()[0]
	oldDistances := primary.CSMCascadeDistances()
	other := ToTurntable(primary)
	other.SetFarPlane(1000)
	// Access distances first, before any call to LightFrustumCSMProjections.
	if distances := other.CSMCascadeDistances(); distances[2] != 1000 {
		t.Fatalf("stale cascade distances %v", distances)
	}
	if primary.LightFrustumCSMProjections()[0] != oldProjection || primary.CSMCascadeDistances() != oldDistances {
		t.Fatal("turntable modified the primary camera cache")
	}
	other.SetYawPitchZoom(45, 10, 2)
	snapshot := NewSnapshotCamera(other)
	if snapshot.Forward() != other.Forward() || snapshot.Right() != other.Right() || snapshot.Up() != other.Up() {
		t.Fatal("snapshot did not preserve the camera basis")
	}
}

func TestShadowDistanceLimitsOnlyShadowProjections(t *testing.T) {
	c := NewStandardCamera(1920, 1080, 1920, 1080, matrix.Vec3Zero())
	c.SetFarPlane(1000)
	main := c.Projection()
	for _, count := range []uint8{0, 1, 3} {
		c.SetNumCSMCascades(count)
		c.NewFrame()
		c.SetShadowDistance(128)
		if !c.IsDirty() || c.Projection() != main || c.FarPlane() != 1000 {
			t.Fatal("shadow range must invalidate light state without changing camera projection")
		}
		snapshot := NewSnapshotCamera(c)
		splits := snapshot.CSMCascadeDistances()
		last := snapshot.NumCSMCascades() - 1
		if splits[last] != 128 || snapshot.LightFrustumCSMProjections()[last] == main {
			t.Fatalf("invalid capped splits for count %d: %v", count, splits)
		}
		c.SetShadowDistance(0)
		if c.CSMCascadeDistances()[last] != 1000 {
			t.Fatal("reset did not restore camera far plane")
		}
	}
}
