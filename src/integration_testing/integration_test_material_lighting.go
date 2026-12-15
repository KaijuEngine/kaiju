package integration_testing

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func init() { tests["material-lighting"] = testMaterialLighting }

// Compare the native and compiled receivers in the same view. A masked
// caster at (-2,0,2) shadows the center of the wall without occluding it.
func testMaterialLighting(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	gpu := host.Window.GpuInstance.PrimaryDevice()
	gpu.SetGPUTimingEnabled(true)
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 6}, matrix.Vec3Zero())
	cam.SetShadowDistance(48)
	sun := engine.NewEntity(host.WorkGroup())
	light := rendering.NewLight(gpu, host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	light.SetDirection(matrix.Vec3{1, 0, -1}.Normal())
	light.SetAmbient(matrix.Vec3Zero())
	light.SetIntensity(3)
	light.SetCastsShadows(true)
	host.Lighting().Lights.Add(&sun.Transform, light)

	install := func(doc materials.Document, pbr bool, blend string, cast bool) *rendering.Material {
		data, err := materialbuild.Build(context.Background(), doc, materialbuild.Options{
			ID: "lighting", IncludeDir: "src/editor/editor_embedded_content/editor_content/renderer/src",
			PBR: pbr, Blend: blend, CastShadows: cast,
		})
		must(err)
		mat, err := host.MaterialCache().InstallProgram(data)
		must(err)
		return mat
	}
	native, stock := newPBRTestSphereDrawing(host)
	native.Mesh = rendering.NewMeshQuad(host.MeshCache())
	native.Transform.SetScale(matrix.Vec3{16, 8, 1})
	native.SkipShadows = true
	stock.VertColors = matrix.ColorWhite()
	stock.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(native)
	graph := native
	graph.Material = install(materials.StockPBR(), true, "opaque", false)
	surface, err := graph.Material.NewInstance()
	must(err)
	must(surface.SetFloat("metallic", 0))
	must(surface.SetFloat("emissive", 0))
	graph.ShaderData = surface
	surface.Deactivate()
	host.Drawings.AddDrawing(graph)

	mask := install(materials.StockUnlit(), false, "masked", true)
	caster, err := mask.NewInstance()
	must(err)
	entity := engine.NewEntity(host.WorkGroup())
	entity.Transform.SetPosition(matrix.Vec3{-2, 0, 2})
	host.Drawings.AddDrawing(rendering.Drawing{Material: mask, Mesh: native.Mesh, Transform: &entity.Transform, ShaderData: caster})
	const frames = 60
	var samples [3][2]color.RGBA
	var measure func(int)
	measure = func(step int) {
		timings := make([]rendering.GPUFrameTiming, frames)
		host.RunAfterFrames(18, func() {
			host.RunOnRenderThread(func(g *rendering.GPUDevice) { g.CaptureGPUTimings(timings) })
		})
		host.RunAfterFrames(18+frames+12, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			x, y := img.Bounds().Dx()/2, img.Bounds().Dy()/2
			samples[step] = [2]color.RGBA{img.RGBAAt(x, y), img.RGBAAt(x+y/2, y)}
			var opaque []time.Duration
			for _, frame := range timings {
				for _, pass := range frame.Passes[:frame.Count] {
					if pass.Name == "opaque" {
						opaque = append(opaque, pass.Duration)
					}
				}
			}
			if len(opaque) > 0 {
				slices.Sort(opaque)
				fmt.Printf("material lighting step %d opaque median %v p95 %v samples %d record %d B\n", step, opaque[len(opaque)/2], opaque[len(opaque)*95/100], len(opaque), []int{stock.Size(), surface.Size(), surface.Size()}[step])
			} else if gpu.GPUTiming().Supported {
				panic("no opaque timing")
			}
			switch step {
			case 0:
				stock.Deactivate()
				surface.Activate()
			case 1:
				must(caster.SetFloat("opacity", 0))
			case 2:
				fmt.Println("material lighting pixels", samples)
				// Both receivers must see the same light and cutout. The
				// stationary caster then disappears by parameter edit alone.
				for i := range 2 {
					if int(samples[i][1].R)-int(samples[i][0].R) < 30 {
						panic("missing shadow")
					}
					delta := int(samples[0][i].R) - int(samples[1][i].R)
					if delta > 4 || delta < -4 {
						panic("generated/native PBR mismatch")
					}
				}
				if int(samples[2][0].R)-int(samples[1][0].R) < 30 {
					panic("shadow coverage did not follow opacity")
				}
				os.Exit(0)
			}
			measure(step + 1)
		})
	}
	measure(0)
}
