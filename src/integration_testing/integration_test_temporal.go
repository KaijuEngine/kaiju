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
)

func init() { tests["temporal-aa"] = testTemporalAA }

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
			panic("temporal resolve failed edge or interior check")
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
