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

func init() { tests["pbr-indirect"] = testPBRIndirect }

// A red wall meets a neutral floor at the center of the image. A uniform
// environment with no direct lights isolates contact occlusion and color bleed.
func testPBRIndirect(host *engine.Host) {
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 3, 3}, matrix.Vec3Zero())
	addSurface := func(mesh *rendering.Mesh, scale, position matrix.Vec3, tint matrix.Color) {
		draw, data := newPBRTestSphereDrawing(host)
		draw.Mesh = mesh
		draw.Transform.SetScale(scale)
		draw.Transform.SetPosition(position)
		tex := slices.Clone(draw.Material.Textures)
		tex[2] = tex[0] // White ORM, unit material occlusion.
		draw.Material = draw.Material.CreateInstance(tex)
		data.VertColors = tint
		data.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
		host.Drawings.AddDrawing(draw)
	}
	addSurface(rendering.NewMeshPlane(host.MeshCache()), matrix.Vec3{8, 1, 4},
		matrix.Vec3{0, 0, 2}, matrix.Color{.6, .6, .6, 1})
	addSurface(rendering.NewMeshQuad(host.MeshCache()), matrix.Vec3{8, 4, 1},
		matrix.Vec3{0, 2, 0}, matrix.ColorRed())
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{
		Zenith: matrix.Vec3One(), Horizon: matrix.Vec3One(), Ground: matrix.Vec3One(),
		Exposure: .25,
	})
	settings := [...]rendering.IndirectLighting{
		{},
		{Radius: 1.2, Strength: .9},
		{Radius: 1.2, Strength: .9, Bounce: .4},
		{},
	}
	var frames [len(settings)]*image.RGBA
	var capture func(int)
	capture = func(i int) {
		view.SetIndirectLighting(settings[i])
		host.RunAfterFrames(16, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			frames[i] = img
			if i+1 < len(settings) {
				capture(i + 1)
				return
			}
			checkPBRIndirect(frames[0], frames[1], frames[2], frames[3])
			os.Exit(0)
		})
	}
	capture(0)
}

func checkPBRIndirect(base, ao, bounce, restored *image.RGBA) {
	if !slices.Equal(base.Pix, restored.Pix) {
		panic("disabling indirect lighting did not restore the original image")
	}
	x, y := base.Rect.Dx()/2, base.Rect.Dy()/2
	// Average a narrow band of the floor just below the contact. A control
	// band outside the sample footprint must retain its original color.
	sample := func(img *image.RGBA, offset int) (red, green int) {
		for row := y + offset; row < y+offset+8; row++ {
			for col := x - 32; col < x+32; col++ {
				c := img.RGBAAt(col, row)
				red += int(c.R)
				green += int(c.G)
			}
		}
		return
	}
	const count = 8 * 64
	baseR, baseG := sample(base, 3)
	aoR, aoG := sample(ao, 3)
	bounceR, bounceG := sample(bounce, 3)
	fmt.Printf("PBR contact mean RG off=(%.2f,%.2f) AO=(%.2f,%.2f) AO+bounce=(%.2f,%.2f)\n",
		float64(baseR)/count, float64(baseG)/count, float64(aoR)/count, float64(aoG)/count,
		float64(bounceR)/count, float64(bounceG)/count)
	if baseR-aoR < 3*count || baseG-aoG < 3*count {
		panic("ambient occlusion did not darken the contact")
	}
	if bounceR-aoR < count || bounceR-aoR <= 2*(bounceG-aoG) {
		panic("red wall did not bounce red light onto the floor")
	}
	controlR, controlG := sample(base, 64)
	for _, img := range []*image.RGBA{ao, bounce} {
		if r, g := sample(img, 64); r != controlR || g != controlG {
			panic("indirect lighting changed a flat surface beyond the sampling footprint")
		}
	}
}
