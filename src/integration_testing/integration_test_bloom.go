package integration_testing

import (
	"fmt"
	"image"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["bloom-coverage"] = testBloomCoverage }

// A one-pixel emitter should keep its glow as it crosses the four phases
// of the quarter-resolution grid. Use a dimmer set on the other axis to
// catch highlights lost by averaging with the background before thresholding.
func testBloomCoverage(host *engine.Host) {
	cam := host.PrimaryCamera()
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	view.SetTemporalAA(false)
	p := lighting.Default().Default
	p.Atmosphere.Enabled = false
	p.Post.AutoExposure, p.Post.Bloom, p.Post.Threshold = false, .23, 1
	if err := view.SetLighting(p); err != nil {
		panic(err)
	}
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})

	w, h := host.Window.Width(), host.Window.Height()
	pixel := 2 * cam.Position()[2] / (matrix.Abs(cam.Projection()[5]) * matrix.Float(h))
	add := func(x, y, width, height int, emission matrix.Float) {
		d, data := newPBRTestSphereDrawing(host)
		d.Mesh = rendering.NewMeshQuad(host.MeshCache())
		d.Transform.SetScale(matrix.Vec3{matrix.Float(width) * pixel, matrix.Float(height) * pixel, 1})
		d.Transform.SetPosition(matrix.Vec3{
			(matrix.Float(w/2+x) + .5 - matrix.Float(w)*.5) * pixel,
			(matrix.Float(h)*.5 - matrix.Float(h/2+y) - .5) * pixel, 0,
		})
		tex := slices.Clone(d.Material.Textures)
		tex[3] = tex[0]
		d.Material = d.Material.CreateInstance(tex)
		data.VertColors = matrix.ColorWhite()
		data.MeRoEmAo = matrix.Vec4{0, 1, emission, 1}
		host.Drawings.AddDrawing(d)
	}
	offsets := [...]int{-56, -19, 18, 55}
	for _, offset := range offsets {
		add(-96, offset, 64, 1, 6)
		add(96+offset, 0, 1, 64, 1.75)
	}

	host.RunAfterFrames(16, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		check := func(origin, axis image.Point) {
			var glow, moment [len(offsets)]int
			for i, offset := range offsets {
				center := origin.Add(axis.Mul(offset))
				if img.RGBAAt(center.X, center.Y).G < 200 {
					panic(fmt.Sprintf("missing emitter at %v", center))
				}
				for j := -15; j <= 15; j++ {
					if j == 0 {
						continue
					}
					at := center.Add(axis.Mul(j))
					v := int(img.RGBAAt(at.X, at.Y).G)
					glow[i] += v
					moment[i] += j * v
				}
			}
			if slices.Min(glow[:]) < 100 || slices.Min(glow[:])*10 < slices.Max(glow[:])*9 {
				panic(fmt.Sprintf("bloom changed with pixel position along %v: %v", axis, glow))
			}
			// Keep the center of the halo within a quarter pixel of the emitter.
			for i, m := range moment {
				if 4*matrix.Abs(m) > glow[i] {
					panic(fmt.Sprintf("bloom displaced along %v: moment %d, glow %d", axis, m, glow[i]))
				}
			}
		}
		check(image.Pt(w/2-96, h/2), image.Pt(0, 1))
		check(image.Pt(w/2+96, h/2), image.Pt(1, 0))
		os.Exit(0)
	})
}
