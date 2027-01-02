package integration_testing

import (
	"fmt"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"
)

func init() {
	tests["contact-shadow"] = testContactShadow
	tests["contact-shadow-normal"] = testContactShadowNormal
}

func setupContactShadow(host *engine.Host, azimuth matrix.Float) {
	cam := host.PrimaryCamera()
	cam.SetFOV(40)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	view.SetTemporalAA(false)
	p := lighting.Default().Default
	p.Contact, p.Debug = .32, "contact"
	p.OverrideSun, p.Azimuth, p.Elevation = true, azimuth, 0
	if err := view.SetLighting(p); err != nil {
		panic(err)
	}
	view.SetIsolatedSky(host.Window.GpuInstance.PrimaryDevice(), rendering.SkyEnvironment{
		SunDirection: p.Sun().Negative(), SunRadiance: matrix.Vec3One(), Exposure: 1,
	})
}

func contactQuad(host *engine.Host, width, z matrix.Float) rendering.Drawing {
	d, _ := newPBRTestSphereDrawing(host)
	d.Mesh = rendering.NewMeshQuad(host.MeshCache())
	d.Transform.SetPosition(matrix.Vec3{0, 0, z})
	d.Transform.SetScale(matrix.Vec3{width, 4, 1})
	d.SkipShadows = true
	return d
}

// A narrow strip parallel to the wall should cast a single shadow. A
// fixed step wider than the strip can repeat its silhouette along the ray.
func testContactShadow(host *engine.Host) {
	setupContactShadow(host, 105)
	host.Drawings.AddDrawing(contactQuad(host, 8, 0))
	host.Drawings.AddDrawing(contactQuad(host, .016, .02))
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

// Tilt the shading normal toward the sun without changing the flat wall.
// Short steps along the ray must not mistake the wall for a blocker.
func testContactShadowNormal(host *engine.Host) {
	setupContactShadow(host, 135)
	wall := contactQuad(host, 8, 0)
	normal, err := host.TextureCache().InsertRawLinearTextureWithPriority("contact-normal.raw",
		[]byte{179, 128, 244, 255}, 1, 1, textures.TextureFilterLinear, rendering.TextureUploadPriorityNormal)
	if err != nil {
		panic(err)
	}
	maps := slices.Clone(wall.Material.Textures)
	maps[1] = normal
	wall.Material = wall.Material.CreateInstance(maps)
	host.Drawings.AddDrawing(wall)
	host.RunAfterFrames(16, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		x, y := img.Rect.Dx()/2, img.Rect.Dy()/2
		for col := x - y/2; col <= x+y/2; col++ {
			if visibility := img.RGBAAt(col, y).R; visibility < 250 {
				panic(fmt.Sprintf("flat normal-mapped wall self-shadowed at %d: visibility %d", col, visibility))
			}
		}
		os.Exit(0)
	})
}
