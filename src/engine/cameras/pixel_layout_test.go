package cameras

import (
	"image"
	"testing"

	"kaijuengine.com/matrix"
)

func TestFitPixels(t *testing.T) {
	for _, tc := range []struct {
		w, h   int
		expand bool
		area   image.Rectangle
		art    image.Point
	}{
		{1280, 800, false, image.Rect(0, 40, 1280, 760), image.Pt(320, 180)},
		{1280, 800, true, image.Rect(0, 0, 1280, 800), image.Pt(320, 200)},
		{1366, 768, false, image.Rect(43, 24, 1323, 744), image.Pt(320, 180)},
		{1366, 768, true, image.Rect(1, 0, 1365, 768), image.Pt(341, 192)},
		{256, 144, true, image.Rect(0, 0, 256, 144), image.Pt(320, 180)},
		{320, 640, false, image.Rect(0, 230, 320, 410), image.Pt(320, 180)},
	} {
		l := FitPixels(tc.w, tc.h, 320, 180, 32, tc.expand, false)
		if l.Area != tc.area || l.Art != tc.art {
			t.Errorf("%+v => %+v", tc, l)
		}
	}
	if FitPixels(0, 0, 320, 180, 32, false, false).Active() {
		t.Fatal("zero viewport")
	}
}

func TestPixelCameraRaysAndMovement(t *testing.T) {
	p := FitPixels(1280, 800, 320, 180, 32, false, false)
	cam := NewStandardCameraOrthographic(1, 1, 1280, 800, matrix.Vec3{0, 0, 5})
	cam.SetPositionAndLookAt(cam.Position(), matrix.Vec3Zero())
	cam.SetPixelLayout(p)
	for _, c := range []Camera{cam, NewSnapshotCamera(cam)} {
		if LayoutOf(c) != p {
			t.Fatal("lost layout")
		}
		if _, ok := c.ForwardPlaneHit(matrix.NewVec2(640, 39), matrix.Vec3Zero()); ok {
			t.Fatal("picked letterbox")
		}
		at, ok := c.ForwardPlaneHit(matrix.NewVec2(320, 400), matrix.Vec3Zero())
		if !ok || at[0] != -2.5 || at[1] != 0 {
			t.Fatal(at, ok)
		}
	}
	for i := 0; i <= 4; i++ {
		point := matrix.NewVec3(matrix.Float(i)/128, 0, 0)
		p.ScreenSnap = false
		got := point.Add(p.SpriteOffset(cam, point))
		if got[0] != matrix.Round(matrix.Float(i)/4)/32 {
			t.Fatal(i, got)
		}
		p.ScreenSnap = true
		if got := p.SpriteOffset(cam, point); got != matrix.Vec3Zero() {
			t.Fatal(i, got)
		}
	}
}
