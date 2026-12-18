package engine_entity_data_camera

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func orthoCamera() CameraEntityData {
	c := NewCameraDataBinding()
	c.Type = CameraTypeOrthographic
	c.ReferenceWidth, c.ReferenceHeight = 320, 180
	c.PixelsPerUnit = 20
	return c
}

func TestFramingPolicies(t *testing.T) {
	c := orthoCamera()
	for _, test := range []struct {
		mode CameraFit
		w, h float32
		area matrix.Vec4
	}{
		{FitLegacy, 16, 9, matrix.Vec4{0, 0, 800, 600}},
		{FitExpand, 16, 12, matrix.Vec4{0, 0, 800, 600}},
		{FitHeight, 12, 9, matrix.Vec4{0, 0, 800, 600}},
		{FitWidth, 16, 12, matrix.Vec4{0, 0, 800, 600}},
		{FitCrop, 12, 9, matrix.Vec4{0, 0, 800, 600}},
		{FitLetterbox, 16, 9, matrix.Vec4{0, 75, 800, 450}},
	} {
		c.FitMode = test.mode
		f := c.Framing(800, 600)
		if f.Viewport != test.area || f.Width != test.w || f.Height != test.h {
			t.Errorf("mode %v: %+v", test.mode, f)
		}
	}
	c.Width, c.Height = 32, 0
	if w, h := c.ProjectionSize(720, 1280); w != 32 || h != 18 {
		t.Fatalf("reference aspect %v x %v", w, h)
	}
	c.Type = CameraTypePerspective
	c.PixelPerfect = true
	if w, h := c.ProjectionSize(720, 1280); w != 32 || h != 1280 {
		t.Fatalf("perspective %v x %v", w, h)
	}
}

func TestFramingIntegerFitAndOverscan(t *testing.T) {
	c := orthoCamera()
	c.PixelPerfect, c.IntegerScale = true, true
	for _, test := range []struct {
		vw, vh, scale float32
		area          matrix.Vec4
	}{
		{1280, 720, 4, matrix.Vec4{0, 0, 1280, 720}},
		{1024, 768, 3, matrix.Vec4{32, 114, 960, 540}},
		{720, 1280, 2, matrix.Vec4{40, 460, 640, 360}},
		{801, 601, 2, matrix.Vec4{80, 120, 640, 360}},
		{300, 160, 1, matrix.Vec4{0, 0, 300, 160}},
	} {
		f := c.Framing(test.vw, test.vh)
		if f.Viewport != test.area || f.Scale != test.scale || f.Width != test.area[2]/(20*test.scale) || f.Height != test.area[3]/(20*test.scale) {
			t.Errorf("%v -> %+v", test, f)
		}
	}
	c.Overscan = true
	if f := c.Framing(800, 600); f.Scale != 4 || f.Width != 10 || f.Height != 7.5 || f.Viewport != (matrix.Vec4{0, 0, 800, 600}) {
		t.Fatalf("overscan %+v", f)
	}
}

func TestCameraSnappingAndSnapshot(t *testing.T) {
	c := orthoCamera()
	c.PixelPerfect, c.IntegerScale = true, true
	var transform matrix.Transform
	transform.SetupRawTransform()
	pos := matrix.Vec3{.031, -.024, 1.234}
	transform.SetPosition(pos)
	for _, snap := range []bool{true, false} {
		c.SnapCamera, c.SnapSprites = snap, !snap
		camera := c.NewCamera(&transform, 800, 600)
		copy := cameras.NewSnapshotCamera(camera)
		want, ppu := pos, float32(20)
		if snap {
			want = matrix.Vec3{.05, 0, pos[2]}
			ppu = 0
		}
		container := cameras.NewContainer(camera)
		for _, view := range []cameras.Camera{camera, copy} {
			if view.Position() != want || transform.WorldPosition() != pos || cameras.SpritePixelsPerUnit(view) != ppu || cameras.SpritePixelsPerUnit(&container) != ppu {
				t.Fatalf("snap=%t pose=%v ppu=%v sim=%v", snap, view.Position(), cameras.SpritePixelsPerUnit(view), transform.WorldPosition())
			}
			ray := view.RayCast(matrix.Vec2{80, 120})
			if !matrix.Vec3ApproxTo(ray.Origin, want.Add(matrix.Vec3{-8, 4.5, 0}), .001) {
				t.Errorf("top-left ray %v", ray.Origin)
			}
		}
	}
}

func TestValidateFraming(t *testing.T) {
	c := orthoCamera()
	if err := c.ValidateFraming(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*CameraEntityData){
		func(c *CameraEntityData) { c.ReferenceHeight = 0 },
		func(c *CameraEntityData) { c.ReferenceWidth = -1 },
		func(c *CameraEntityData) { c.FitMode = 6 },
		func(c *CameraEntityData) { c.SafeArea = .5 },
		func(c *CameraEntityData) { c.PixelsPerUnit = -1 },
	} {
		bad := c
		change(&bad)
		if bad.ValidateFraming() == nil {
			t.Errorf("accepted invalid %+v", bad)
		}
	}
}

func TestFramingResizeWithoutSimulationStep(t *testing.T) {
	c := orthoCamera()
	c.PixelPerfect, c.IntegerScale, c.SnapSprites = true, true, true
	var transform matrix.Transform
	transform.SetupRawTransform()
	camera := c.NewCamera(&transform, 640, 360)
	previous := cameras.NewSnapshotCamera(camera)
	for _, size := range [][2]float32{{800, 480}, {90, 160}, {0, 0}, {1280, 720}} {
		w, h := size[0], size[1]
		camera.ViewportChanged(w, h)
		want := c.NewCamera(&transform, w, h)
		if camera.Viewport() != want.Viewport() || camera.Projection() != want.Projection() || cameras.PresentationFor(camera) != cameras.PresentationFor(want) {
			t.Errorf("failed to reframe at %v", size)
		}
	}
	if previous.Viewport() != (matrix.Vec4{0, 0, 640, 360}) || cameras.SpritePixelsPerUnit(previous) != 20 {
		t.Fatal("resize changed a captured frame")
	}
}
