package integration_testing

import (
	"fmt"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() { tests["pbr-environment"] = testPBREnvironment }

// An emissive sphere four times brighter than a uniform white sky must
// retain that ratio until exposure. A UNORM intermediate, a second display
// transform or a stale per-view uniform all break this test.
func testPBREnvironment(host *engine.Host) {
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	draw, sd := newPBRTestSphereDrawing(host)
	tex := slices.Clone(draw.Material.Textures)
	tex[2], tex[3] = tex[0], tex[0]
	draw.Material = draw.Material.CreateInstance(tex)
	sd.VertColors = matrix.ColorBlack()
	sd.MeRoEmAo = matrix.Vec4{1, 1, 4, 1}
	host.Drawings.AddDrawing(draw)
	view, _ := host.RenderViews.Default()
	sky := rendering.SkyEnvironment{
		Zenith: matrix.Vec3One(), Horizon: matrix.Vec3One(), Ground: matrix.Vec3One(),
		Exposure: .125,
	}
	view.SetSkyEnvironment(sky)
	check := func(sphere, background int) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		width, height := img.Bounds().Dx(), img.Bounds().Dy()
		for _, sample := range [][3]int{{width / 2, height / 2, sphere}, {width / 8, height / 8, background}} {
			pixel := img.RGBAAt(sample[0], sample[1])
			for _, v := range []uint8{pixel.R, pixel.G, pixel.B} {
				if delta := int(v) - sample[2]; delta < -3 || delta > 3 {
					panic(fmt.Sprintf("exposure %g at (%d,%d) got %v, want gray %d", sky.Exposure, sample[0], sample[1], pixel, sample[2]))
				}
			}
		}
	}
	// Rounded 8-bit sRGB after the fitted ACES curve at linear values
	// (0.5, 0.125) and (4.0, 1.0), respectively.
	host.RunAfterFrames(24, func() {
		check(206, 115)
		sky.Exposure = 1
		view.SetSkyEnvironment(sky)
		host.RunAfterFrames(12, func() {
			check(252, 232)
			sd.Deactivate()
			glass, material := newPBRTestSphereDrawing(host)
			transparent, err := host.MaterialCache().Material("pbr_transparent.material")
			if err != nil {
				panic(err)
			}
			glass.Material = transparent.CreateInstance(tex)
			material.VertColors = matrix.Color{0, 0, 0, .5}
			material.MeRoEmAo = sd.MeRoEmAo
			host.Drawings.AddDrawing(glass)
			sky.Exposure = .125
			view.SetSkyEnvironment(sky)
			host.RunAfterFrames(12, func() {
				// Half coverage of a radiance-4 surface over a radiance-1
				// sky must resolve to 2.5 before exposure and tone mapping.
				check(179, 115)
				fmt.Println("PBR exposure, sky and transparency checks passed")
				os.Exit(0)
			})
		})
	})
}
