// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() {
	tests["temporal-upscale-highlight"] = testTemporalUpscaleHighlight
}

// Pan over three white emitters on an opaque black wall. At two-thirds
// scale the center strip covers two raster rows. The thinner control can
// miss all samples in a phase. The dim control stays below the shoulder.
func testTemporalUpscaleHighlight(host *engine.Host) {
	cam := host.PrimaryCamera()
	view, _ := host.RenderViews.Default()
	view.SetTemporalAA(true)
	view.SetTemporalAAPaused(true)
	p := lighting.Default().Default
	p.Atmosphere.Enabled = false
	p.Post.AutoExposure, p.Post.Bloom = false, 0
	p.Post.ToneMap = "aces"
	if err := view.SetLighting(p); err != nil {
		panic(err)
	}
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	const distance, spacing = 3, 128
	pixel := 2 * distance / (matrix.Abs(cam.Projection()[5]) * matrix.Float(host.Window.Height()))
	pose := func(n int) {
		// Keep native reference edges clear of pixel centers.
		y := matrix.Float(n+2) * pixel / 8
		cam.SetPositionAndLookAt(matrix.Vec3{0, y, distance}, matrix.Vec3{0, y, 0})
	}
	pose(0)
	quad := rendering.NewMeshQuad(host.MeshCache())
	wall, data := newPBRTestSphereDrawing(host)
	wall.Mesh = quad
	wall.Transform.SetPosition(matrix.Vec3{0, 0, -.01})
	wall.Transform.SetScale(matrix.Vec3{8, 8, 1})
	data.VertColors = matrix.ColorBlack()
	data.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(wall)
	for i, strip := range [...]struct{ height, emission matrix.Float }{{1, 6}, {3, 6}, {3, .25}} {
		d, m := newPBRTestSphereDrawing(host)
		d.Mesh = quad
		d.Transform.SetPosition(matrix.Vec3{matrix.Float(i-1) * spacing * pixel, 0, 0})
		d.Transform.SetScale(matrix.Vec3{96 * pixel, strip.height * pixel, 1})
		tex := slices.Clone(d.Material.Textures)
		tex[3] = tex[0]
		d.Material = d.Material.CreateInstance(tex)
		m.VertColors = matrix.ColorWhite()
		m.MeRoEmAo = matrix.Vec4{0, 1, strip.emission, 1}
		host.Drawings.AddDrawing(d)
	}

	// Sum display-linear green down the center of each strip. Measuring
	// a single row would mistake the intended motion for flicker.
	measure := func() (energy [3]float64) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		for i := range energy {
			x := img.Rect.Dx()/2 + (i-1)*spacing
			for row := -16; row <= 16; row++ {
				v := float64(img.RGBAAt(x, img.Rect.Dy()/2+row).G) / 255
				if v <= .04045 {
					energy[i] += v / 12.92
				} else {
					energy[i] += matrix.Pow((v+.055)/1.055, 2.4)
				}
			}
		}
		return
	}

	const warm, count = 16, 48
	var reference, mean [3]float64
	var bright [count]float64
	var sample func(int)
	sample = func(n int) {
		if n == 0 {
			reference = measure()
			if reference[1] < 2.5 || reference[1] > 3.5 || reference[0] < .8 || reference[2] < .5 {
				panic(fmt.Sprintf("invalid native strips: %.3f", reference))
			}
			view.SetTemporalAAPaused(false)
			if err := view.SetTemporalScale(2.0 / 3); err != nil {
				panic(err)
			}
		}
		if n >= warm {
			s := measure()
			bright[n-warm] = s[1]
			for i := range s {
				mean[i] += s[i] / count
			}
		}
		if n == warm+count-1 {
			lo, hi := slices.Min(bright[:]), slices.Max(bright[:])
			fmt.Printf("Temporal strips native %.3f, moving %.3f, bright range %.3f..%.3f\n", reference, mean, lo, hi)
			if lo < .8*reference[1] || hi > 1.2*reference[1] || hi-lo > .12*reference[1] {
				panic("upscaling changed the brightness or stability of a moving highlight")
			}
			// Some phases miss the thin strip entirely.
			// Check its average over six complete jitter cycles.
			if matrix.Abs(mean[0]-reference[0]) > .4*reference[0] || matrix.Abs(mean[2]-reference[2]) > .2*reference[2] {
				panic("upscaling changed the brightness of the thin or dim emitter")
			}
			os.Exit(0)
		}
		pose(n + 1)
		host.RunNextFrame(func() { sample(n + 1) })
	}
	host.RunAfterFrames(16, func() { sample(0) })
}
