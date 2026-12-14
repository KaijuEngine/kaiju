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
	capture := func() *image.RGBA {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		return img
	}
	host.RunAfterFrames(24, func() {
		base := capture()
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
		view.SetTemporalAA(true)
		host.RunAfterFrames(32, func() {
			filtered := capture()
			before, after := partial(base), partial(filtered)
			fmt.Printf("Temporal AA intermediate edge pixels %d -> %d\n", before, after)
			if after < before+100 || filtered.RGBAAt(x, y) != base.RGBAAt(x, y) {
				panic("temporal resolve failed edge or interior check")
			}
			view.SetTemporalAA(false)
			host.RunAfterFrames(12, func() {
				if !slices.Equal(base.Pix, capture().Pix) {
					panic("temporal AA did not restore unjittered image")
				}
				os.Exit(0)
			})
		})
	})
}
