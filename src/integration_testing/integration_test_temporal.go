package integration_testing

import (
	"fmt"
	"image"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/lighting"
)

func init() {
	tests["temporal-aa"] = testTemporalAA
	tests["temporal-fog"] = testTemporalFog
}

// A dark slanted frame against bright, distant fog. Half of the frame
// is behind glass, which contributes color but writes no opaque depth.
func testTemporalFog(host *engine.Host) {
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	view.SetTemporalAA(true)
	display, _ := rendering.ViewportPreset("production")
	if err := view.SetViewportDisplay(display, rendering.GridXZ, 1); err != nil {
		panic(err)
	}
	p := lighting.Default().Default
	p.Atmosphere.FogDensity, p.Atmosphere.FogFalloff, p.Atmosphere.FogStart = .0018, .03, 5
	p.Atmosphere.FogColor = matrix.Vec3{.62, .56, .54}
	if err := view.SetLighting(p); err != nil {
		panic(err)
	}
	for i := range 2 {
		d, m := newPBRTestSphereDrawing(host)
		d.Mesh = rendering.NewMeshQuad(host.MeshCache())
		d.Transform.SetScale(matrix.Vec3{1.5, 1.5, 1})
		d.Transform.SetRotation(matrix.Vec3{0, 0, 8})
		m.VertColors = matrix.ColorBlack()
		if i == 1 {
			glass, err := host.MaterialCache().Material("pbr_transparent.material")
			if err != nil {
				panic(err)
			}
			d.Material = glass.CreateInstance(d.Material.Textures)
			m.VertColors = matrix.Color{.2, .3, .3, .3}
			d.Transform.SetPosition(matrix.Vec3{1.5, 0, .2})
			d.Transform.SetScale(matrix.Vec3{3, 3, 1})
			d.Transform.SetRotation(matrix.Vec3Zero())
		}
		host.Drawings.AddDrawing(d)
	}
	var low, high []byte
	cameraPass := false
	var sample func(int)
	sample = func(n int) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if low == nil {
			low, high = slices.Clone(img.Pix), slices.Clone(img.Pix)
		}
		for i := 1; i < len(img.Pix); i += 4 {
			low[i], high[i] = min(low[i], img.Pix[i]), max(high[i], img.Pix[i])
		}
		if n > 1 {
			host.RunAfterFrames(1, func() { sample(n - 1) })
			return
		}
		w, h := img.Rect.Dx(), img.Rect.Dy()
		for _, x := range []int{w / 4, w/2 + 8} {
			var peak int
			dark, bright := 255, 0
			for y := range h {
				for j := x; j < x+w/4-8; j++ {
					i := img.PixOffset(j, y) + 1
					d := int(high[i]) - int(low[i])
					peak = max(peak, d)
					dark = min(dark, int(low[i]))
					bright = max(bright, int(high[i]))
				}
			}
			fmt.Printf("Temporal fog cameraPass=%t x=%d peak=%d contrast=%d\n", cameraPass, x, peak, bright-dark)
			// Reject a blank frame or phase-dependent visibility after warmup.
			if bright-dark < 100 || peak > 8 {
				panic("unstable temporal fog silhouette or missing scene contrast")
			}
		}
		if !cameraPass {
			cameraPass = true
			// Repeat with a user camera pass sharing the scratch buffer.
			pass, err := lighting.NewCameraPass("identity", "filmGrain")
			if err != nil {
				panic(err)
			}
			pass.Values[0] = 0
			p.Post.Passes[0] = pass
			if err := view.SetLighting(p); err != nil {
				panic(err)
			}
			low, high = nil, nil
			host.RunAfterFrames(24, func() { sample(16) })
			return
		}
		os.Exit(0)
	}
	host.RunAfterFrames(48, func() { sample(16) })
}

// A slanted color boundary on a flat surface. Projection jitter alone moves
// the binary edge. Only history reuse can create intermediate coverage.
func testTemporalAA(host *engine.Host) {
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{
		Zenith: matrix.Vec3One(), Horizon: matrix.Vec3One(), Ground: matrix.Vec3One(), Exposure: .25,
	})
	add := func(size, z matrix.Float, tint matrix.Color) {
		d, m := newPBRTestSphereDrawing(host)
		d.Mesh = rendering.NewMeshQuad(host.MeshCache())
		d.Transform.SetScale(matrix.Vec3{size, size, 1})
		d.Transform.SetPosition(matrix.Vec3{0, 0, z})
		d.Transform.SetRotation(matrix.Vec3{0, 0, 23})
		textures := slices.Clone(d.Material.Textures)
		textures[2] = textures[0]
		d.Material = d.Material.CreateInstance(textures)
		m.VertColors = tint
		m.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
		host.Drawings.AddDrawing(d)
	}
	add(32, 0, matrix.ColorBlack())
	add(1.5, .005, matrix.ColorRed())
	// Render a smaller pane alongside the swapchain. Scaling alone can
	// produce intermediate colors, so measure the pane's own baseline.
	const width, height = 800, 450
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{
		Name: "temporal-pane", Width: width, Height: height, Depth: true,
		ColorFormat: gpu_types.FormatR8g8b8a8Unorm,
	})
	if err != nil {
		panic(err)
	}
	pane, err := host.RenderViews.Create(rendering.RenderViewOptions{
		Name: target.Name(), Target: target, Camera: host.PrimaryCamera(),
		LayerMask: rendering.RenderLayerWorld, Clear: true, Sky: view.Options().Sky,
	})
	if err != nil {
		panic(err)
	}
	capturePane := func() *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, width, height))
		host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			color, e := target.Texture(rendering.RenderTargetOutputColor)
			if e != nil {
				err = e
				return
			}
			img.Pix, err = device.TextureRead(color)
		})
		if err != nil {
			panic(err)
		}
		return img
	}
	capture := func() *image.RGBA {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		return img
	}
	check := func(name string, base, filtered *image.RGBA) {
		x, y := base.Rect.Dx()/2, base.Rect.Dy()/2
		hi, lo := int(base.RGBAAt(x, y).R), int(base.RGBAAt(2, 2).R)
		if hi-lo < 60 {
			panic(fmt.Sprintf("insufficient temporal test contrast %d .. %d", lo, hi))
		}
		partial := func(img *image.RGBA) int {
			count := 0
			for i := 0; i < len(img.Pix); i += 4 {
				r := int(img.Pix[i])
				if r > lo+10 && r < hi-10 {
					count++
				}
			}
			return count
		}
		before, after := partial(base), partial(filtered)
		fmt.Printf("Temporal AA %s intermediate edge pixels %d -> %d\n", name, before, after)
		// The projected edge length scales with the height of the image.
		if after < before+100*base.Rect.Dy()/720 || filtered.RGBAAt(x, y) != base.RGBAAt(x, y) {
			panic(fmt.Sprintf("temporal resolve failed edge or interior check: center %v -> %v", base.RGBAAt(x, y), filtered.RGBAAt(x, y)))
		}
	}
	host.RunAfterFrames(24, func() {
		base, paneBase := capture(), capturePane()
		view.SetTemporalAA(true)
		pane.SetTemporalAA(true)
		host.RunAfterFrames(32, func() {
			check("swapchain", base, capture())
			check("pane", paneBase, capturePane())
			view.SetTemporalAA(false)
			host.RunAfterFrames(12, func() {
				if !slices.Equal(base.Pix, capture().Pix) {
					panic("temporal AA did not restore unjittered image")
				}
				check("pane alone", paneBase, capturePane())
				pane.SetTemporalAA(false)
				host.RunAfterFrames(12, func() {
					if !slices.Equal(paneBase.Pix, capturePane().Pix) {
						panic("temporal AA did not restore unjittered pane")
					}
					os.Exit(0)
				})
			})
		})
	})
}
