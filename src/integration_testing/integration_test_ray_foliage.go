package integration_testing

import (
	"fmt"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["ray-foliage"] = testRayFoliage }

// A card to the left of the center line projects two solid bands across
// the wall, with a transparent stripe between them. Sample the wall before
// and after removing the card. Raster shadow maps cannot see either object.
func testRayFoliage(host *engine.Host) {
	device := host.Window.GpuInstance.PrimaryDevice()
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 1.6}, matrix.Vec3Zero())
	cam.SetFOV(60)
	sun := engine.NewEntity(host.WorkGroup())
	light := rendering.NewLight(device, host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	light.SetDirection(matrix.Vec3{1, 0, -1}.Normal())
	light.SetAmbient(matrix.Vec3{.15, .15, .15})
	light.SetIntensity(3)
	light.SetCastsShadows(true)
	host.Lighting().Lights.Add(&sun.Transform, light)
	wall, sd := newPBRTestSphereDrawing(host)
	wall.Mesh = rendering.NewMeshQuad(host.MeshCache())
	wall.Transform.SetScale(matrix.Vec3{5, 4, 1})
	sd.VertColors = matrix.ColorWhite()
	sd.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	wall.SkipShadows = true
	host.Drawings.AddDrawing(wall)

	card, cd := newPBRTestSphereDrawing(host)
	cd.VertColors = matrix.ColorWhite()
	card.Mesh = wall.Mesh
	card.SkipShadows = true
	card.Transform.SetScale(matrix.Vec3{.4, 1.2, 1})
	card.Transform.SetPosition(matrix.Vec3{-.6, 0, .6})
	masked, err := host.MaterialCache().Material("pbr_masked.material")
	if err != nil {
		panic(err)
	}
	pixels := make([]byte, 64*64*4)
	for i := range 64 * 64 {
		if y := i / 64; y < 20 || y >= 44 {
			pixels[4*i+3] = 255
		}
	}
	slots := slices.Clone(wall.Material.Textures)
	slots[0], err = host.TextureCache().InsertRawLinearTextureWithPriority("ray-card.raw", pixels, 64, 64, textures.TextureFilterLinear, rendering.TextureUploadPriorityHigh)
	if err != nil {
		panic(err)
	}
	card.Material = masked.CreateInstance(slots)
	host.Drawings.AddDrawing(card)
	sample := func(n int) [3]int {
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		s := device.RayTracingStats()
		if !s.DirectionalShadows || !s.Denoised || s.MaskedInstances != n || s.Instances != 1+n || s.BLASCount != 1+n || s.BLASBuilds != 0 || n > 0 && s.MaskBytes <= 4 {
			panic(fmt.Sprintf("expected medium or high quality and %d cutouts, got %+v", n, s))
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		var values [3]int
		for i := range values {
			y := img.Rect.Dy() * (3 + 2*i) / 10
			for j := -4; j <= 4; j++ {
				values[i] += int(img.RGBAAt(img.Rect.Dx()/2, y+j).R)
			}
			values[i] /= 9
		}
		return values
	}
	host.RunAfterFrames(40, func() {
		before := sample(1)
		card.ShaderData.Destroy()
		host.RunAfterFrames(36, func() {
			after := sample(0)
			fmt.Printf("Ray mask wall samples %v, after removing card %v\n", before, after)
			if after[0]-before[0] < 10 || after[2]-before[2] < 10 || matrix.Abs(matrix.Float(after[1]-before[1])) > 5 {
				panic("expected shadows on both opaque bands and light through the cutout")
			}
			os.Exit(0)
		})
	})
}
