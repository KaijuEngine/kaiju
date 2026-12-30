// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() {
	tests["temporal-specular"] = testTemporalSpecular
}

// Shallow corrugations put narrow specular ridges next to dark troughs
// on the same surface, so depth rejection cannot separate them.
func temporalRidges(cache *rendering.MeshCache) *rendering.Mesh {
	const nx, ny = 1200, 100
	vertices := make([]rendering.Vertex, 0, (nx+1)*(ny+1))
	indices := make([]uint32, 0, nx*ny*6)
	for j := range ny + 1 {
		for i := range nx + 1 {
			u, v := matrix.Float(i)/nx, matrix.Float(j)/ny
			x, y := (u-.5)*3, (v-.5)*2
			b, c := 9*y+2*x, 13*x-6*y
			a := 210*x + 3*matrix.Sin(b) + 1.5*matrix.Sin(c)
			z := .003 * matrix.Sin(a)
			dx := .003 * matrix.Cos(a) * (210 + 6*matrix.Cos(b) + 19.5*matrix.Cos(c))
			dy := .003 * matrix.Cos(a) * (27*matrix.Cos(b) - 9*matrix.Cos(c))
			vertices = append(vertices, rendering.Vertex{
				Position: matrix.Vec3{x, y, z}, Normal: matrix.Vec3{-dx, -dy, 1}.Normal(),
				UV0: matrix.Vec2{u, 1 - v}, Color: matrix.ColorWhite(),
			})
			if i < nx && j < ny {
				k := uint32(j*(nx+1) + i)
				indices = append(indices, k, k+nx+2, k+nx+1, k, k+1, k+nx+2)
			}
		}
	}
	return cache.Mesh("temporal-ridges", vertices, indices)
}

type ridgeStats struct {
	luma, contrast float64
	bright         int
}

func measureRidges(img *image.RGBA) ridgeStats {
	// Stay inside the metal. Horizontal differences measure contrast
	// across the ridges independently of the sky and silhouette.
	cx, cy := img.Rect.Dx()/2, img.Rect.Dy()/2
	luma := func(x, y int) float64 {
		c := img.RGBAAt(x, y)
		return .2126*float64(c.R) + .7152*float64(c.G) + .0722*float64(c.B)
	}
	var s ridgeStats
	for y := cy - 90; y < cy+90; y++ {
		for x := cx - 160; x < cx+160; x++ {
			l := luma(x, y)
			s.luma += l
			s.contrast += matrix.Abs(l - luma(x+1, y))
			if l > 120 {
				s.bright++
			}
		}
	}
	s.luma /= 320 * 180
	s.contrast /= 320 * 180
	return s
}

func testTemporalSpecular(host *engine.Host) {
	view, _ := host.RenderViews.Default()
	sky := matrix.Vec3One()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Zenith: sky, Horizon: sky, Ground: sky, Exposure: .035})
	lightEntity := engine.NewEntity(host.WorkGroup())
	light := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	light.SetDirection(matrix.Vec3{-.45, -.05, -1}.Normal())
	light.SetIntensity(16)
	light.SetCastsShadows(false)
	host.Lighting().Lights.Add(&lightEntity.Transform, light)
	d, m := newPBRTestSphereDrawing(host)
	m.VertColors = matrix.Color{1, .61, .17, 1}
	m.MeRoEmAo = matrix.Vec4{1, .24, 0, 1}
	textures := slices.Clone(d.Material.Textures)
	textures[2] = textures[0] // White ORM lets the material supply metallic and roughness.
	d.Material = d.Material.CreateInstance(textures)
	d.Mesh = temporalRidges(host.MeshCache())
	host.Drawings.AddDrawing(d)

	const stop = 24
	pose := func(n int) {
		a := matrix.Float(n-stop)*.004 + .36
		host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{4 * matrix.Sin(a), 0, 4 * matrix.Cos(a)}, matrix.Vec3Zero())
	}
	measure := func(n int) ridgeStats {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		s := measureRidges(img)
		fmt.Printf("Temporal specular frame %d: mean %.2f, bright %d, contrast %.2f\n", n, s.luma, s.bright, s.contrast)
		return s
	}
	var initial, moving, stopped ridgeStats
	var sample func(int)
	sample = func(n int) {
		switch n {
		case 0:
			initial = measure(n)
		case 1:
			// Check the private HDR history seeded at rest before
			// subsequent frames have a chance to replace it.
			if matrix.Abs(measure(n).luma-initial.luma) > .04*initial.luma {
				panic("specular brightness changed on camera start")
			}
		case stop:
			moving = measure(n)
		case stop + 1:
			stopped = measure(n)
			host.RunAfterFrames(9, func() { sample(stop + 10) })
			return
		case stop + 10:
			settled := measure(n)
			// The eight-phase average must soften the single stationary
			// sample. This also catches an inactive temporal pass.
			if stopped.bright < 1000 || stopped.contrast < 40 || settled.contrast > .95*stopped.contrast {
				panic("missing specular ridges or stationary temporal integration")
			}
			if matrix.Abs(moving.luma-stopped.luma) > .05*stopped.luma || moving.bright > stopped.bright*13/10 {
				panic("specular brightness changed on camera stop")
			}
			if matrix.Abs(moving.contrast-settled.contrast) > .1*settled.contrast {
				panic("moving specular detail differs from settled temporal AA")
			}
			os.Exit(0)
		}
		if n < stop {
			pose(n + 1)
		}
		host.RunNextFrame(func() { sample(n + 1) })
	}
	view.SetTemporalAA(true)
	pose(0)
	host.RunAfterFrames(25, func() { sample(0) })
}
