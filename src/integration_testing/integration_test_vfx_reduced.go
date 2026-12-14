package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-reduced"] = vfxReduced }

// A large red glow behind a black opaque square. Compare reduced images
// against the full-resolution silhouette, including the edge pixels. Naive
// interpolation leaks light over the foreground even when its center is dark.
func vfxReduced(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	must(err)
	sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	sd.UVs = matrix.Vec4{0, 0, 1, 1}
	sd.Color = matrix.Color{0, 0, 0, 1}
	host.Drawings.AddDrawing(rendering.Drawing{Mesh: rendering.NewMeshQuad(host.MeshCache()), Material: mat, ShaderData: sd})
	plan, err := vfx.Compile(vfx.NewEffect("Occluded glow", vfx.Layer{
		Name: "Glow", Capacity: 1, Lifetime: matrix.Vec2{1, 1},
		Emission:   vfx.Emission{Bursts: []vfx.Burst{{Count: 1}}},
		Appearance: vfx.Appearance{Shape: "glow", Color: []string{"#ff0000"}, Size: []matrix.Float{3.4}, SoftDistance: .2},
	}))
	must(err)
	modes := [...]rendering.VFXResolution{effects.VFXFull, effects.VFXHalf, effects.VFXQuarter, effects.VFXAdaptive}
	var reference *image.RGBA
	var run func(int)
	run = func(index int) {
		pool, err := effects.ReserveBudgeted(host, plan, 1, effects.Budget{Resolution: modes[index]})
		must(err)
		player, ok := pool.Acquire()
		if !ok {
			panic("failed to acquire VFX glow")
		}
		player.Step(vfx.Tick, matrix.Vec3{0, 0, -.4})
		host.RunAfterFrames(8, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			if index == 0 {
				reference = img
				if img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2).R > 1 {
					panic("missing opaque foreground in the VFX reference image")
				}
			} else if img.Bounds() != reference.Bounds() {
				panic("VFX reference dimensions changed during capture")
			}
			var signal, leaked, delta int
			for i := 0; i < len(img.Pix); i += 4 {
				a, b := int(reference.Pix[i]), int(img.Pix[i])
				if a < 2 && b > 16 {
					leaked++
				}
				if b > 36 {
					signal++
				}
				delta += matrix.Abs(a - b)
			}
			fmt.Printf("VFX reduced mode %d, signal %d, leaks %d, mean error %.3f\n", modes[index], signal, leaked, 4*float64(delta)/float64(len(img.Pix)))
			if signal < 1000 || leaked > 0 || delta > len(img.Pix)/2 {
				panic("VFX depth-aware upsampling changed the silhouette")
			}
			pool.Close()
			if index+1 < len(modes) {
				run(index + 1)
				return
			}
			sd.Destroy()
			os.Exit(0)
		})
	}
	run(0)
}
