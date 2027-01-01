package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["contact-shadow"] = testContactShadow }

// A narrow strip parallel to the wall should cast a single shadow. A
// fixed step wider than the strip can repeat its silhouette along the ray.
func testContactShadow(host *engine.Host) {
	cam := host.PrimaryCamera()
	cam.SetFOV(40)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	view.SetTemporalAA(false)
	p := lighting.Default().Default
	p.Contact, p.Debug = .32, "contact"
	p.OverrideSun, p.Azimuth, p.Elevation = true, 105, 0
	if err := view.SetLighting(p); err != nil {
		panic(err)
	}
	view.SetIsolatedSky(host.Window.GpuInstance.PrimaryDevice(), rendering.SkyEnvironment{
		SunDirection: p.Sun().Negative(), SunRadiance: matrix.Vec3One(), Exposure: 1,
	})
	add := func(width, z matrix.Float) {
		d, _ := newPBRTestSphereDrawing(host)
		d.Mesh = rendering.NewMeshQuad(host.MeshCache())
		d.Transform.SetPosition(matrix.Vec3{0, 0, z})
		d.Transform.SetScale(matrix.Vec3{width, 4, 1})
		d.SkipShadows = true
		host.Drawings.AddDrawing(d)
	}
	add(8, 0)
	add(.016, .02)
	host.RunAfterFrames(16, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		h := img.Rect.Dy()
		x, y := img.Rect.Dx()/2, h/2
		bands := 0
		dark := false
		for col := x - h/6; col < x; col++ {
			shadow := img.RGBAAt(col, y).R < 128
			if shadow && !dark {
				bands++
			}
			dark = shadow
		}
		if bands != 1 {
			panic(fmt.Sprintf("one strip cast %d contact shadow bands, want 1", bands))
		}
		// At this sun angle the strip projects about 0.075 units to
		// the left. The opposite side and the wall beyond reach stay lit.
		if img.RGBAAt(x-h/30, y).R >= 128 || img.RGBAAt(x+h/30, y).R < 250 || img.RGBAAt(x-h/6, y).R < 250 {
			panic("expected a shadow under the strip and a clear wall on either side")
		}
		os.Exit(0)
	})
}
