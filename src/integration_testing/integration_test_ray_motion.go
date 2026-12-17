package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() {
	tests["ray-motion"] = testRayMotion
	tests["ray-denoise-motion"] = testRayDenoiseMotion
}

// Exercise both filters on a moving receiver, switch packed row strides,
// then stop and check that the motion attachment is no longer sampled.
func testRayDenoiseMotion(host *engine.Host) {
	device := host.Window.GpuInstance.PrimaryDevice()
	view, _ := host.RenderViews.Default()
	view.SetTemporalAA(true)
	view.SetSkyEnvironment(rendering.SkyEnvironment{
		Zenith: matrix.Vec3One(), Horizon: matrix.Vec3One(), Ground: matrix.Vec3One(), Exposure: .25,
	})
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	d, data := newPBRTestSphereDrawing(host)
	data.MeRoEmAo = matrix.Vec4{0, .4, 0, 1}
	d.Transform.SetScale(matrix.Vec3{.6, .6, .6})
	host.Drawings.AddDrawing(d)
	wall, surface := newPBRTestSphereDrawing(host)
	wall.Mesh = rendering.NewMeshQuad(host.MeshCache())
	wall.Transform.SetScale(matrix.Vec3{12, 8, 1})
	wall.Transform.SetPosition(matrix.Vec3{0, 0, -.65})
	surface.VertColors = matrix.ColorWhite()
	surface.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(wall)
	x := matrix.Float(-1.2)
	move := host.Updater.AddUpdate(func(float64) {
		x += .04
		d.Transform.SetPosition(matrix.Vec3{x, 0, 0})
	})
	check := func(moving bool) rendering.RayTracingStats {
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		s := device.RayTracingStats()
		if !s.Denoised || !s.AmbientOcclusion || !s.GlobalIllumination || !s.Reflections ||
			s.HistoryBytes == 0 || s.IndirectHistoryBytes == 0 || s.MotionReprojection != moving {
			panic(fmt.Sprintf("expected Advanced denoising (motion %t), got %+v", moving, s))
		}
		return s
	}
	host.RunAfterFrames(16, func() {
		native := check(true)
		before, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := view.SetTemporalScale(.5); err != nil {
			panic(err)
		}
		host.RunAfterFrames(28, func() {
			scaled := check(true)
			if scaled.TraceWidth != (native.TraceWidth+1)/2 || scaled.TraceHeight != (native.TraceHeight+1)/2 ||
				scaled.OutputBytes != native.OutputBytes || scaled.IndirectOutputBytes != native.IndirectOutputBytes {
				panic(fmt.Sprintf("unexpected change in ray extents or allocation: %+v -> %+v", native, scaled))
			}
			host.Updater.RemoveUpdate(&move)
			host.RunAfterFrames(10, func() {
				check(false)
				after, err := captureScreenshotImage(host)
				if err != nil {
					panic(err)
				}
				// The red sphere should leave the left side of the wall
				// and cover the right at the same display resolution.
				w, h := before.Rect.Dx(), before.Rect.Dy()
				var cleared, covered int
				for x := range w {
					delta := int(after.RGBAAt(x, h/2).G) - int(before.RGBAAt(x, h/2).G)
					if x < w/2 && delta > 20 {
						cleared++
					} else if x >= w/2 && delta < -20 {
						covered++
					}
				}
				if before.Rect != after.Rect || min(cleared, covered) < max(1, w/50) {
					panic(fmt.Sprintf("moving receiver lost after scaling: cleared %d, covered %d", cleared, covered))
				}
				fmt.Printf("Ray motion %dx%d -> %dx%d, pipeline %t, cleared %d, covered %d\n",
					native.TraceWidth, native.TraceHeight, scaled.TraceWidth, scaled.TraceHeight, scaled.DedicatedPipeline, cleared, covered)
				os.Exit(0)
			})
		})
	})
}

// The camera sees only the wall down its center line. Both objects are
// excluded from raster shadow maps. Moving the sphere must move its ray
// shadow without rebuilding either mesh, and removal must retire its BLAS.
func testRayMotion(host *engine.Host) {
	device := host.Window.GpuInstance.PrimaryDevice()
	if !device.LogicalDevice.RayQueriesEnabled() {
		panic("ray-motion requires KAIJU_RAY_TRACING=contact and a ray query device")
	}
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

	wall, data := newPBRTestSphereDrawing(host)
	wall.Mesh = rendering.NewMeshQuad(host.MeshCache())
	wall.Transform.SetScale(matrix.Vec3{5, 4, 1})
	wall.SkipShadows = true
	data.VertColors = matrix.ColorWhite()
	data.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(wall)
	caster, _ := newPBRTestSphereDrawing(host)
	caster.SkipShadows = true
	caster.Transform.SetScale(matrix.Vec3{.1, .1, .1})
	caster.Transform.SetPosition(matrix.Vec3{-.16, -.3, .16})
	host.Drawings.AddDrawing(caster)
	check := func(n int) {
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		stats := device.RayTracingStats()
		if !stats.Dispatched || stats.Instances != n || stats.BLASCount != n || stats.BLASBuilds != 0 || stats.TLASBuilds != 0 || stats.AccelerationBytes == 0 || stats.OutputBytes == 0 {
			panic(fmt.Sprintf("expected a settled %d-instance ray scene, got %+v", n, stats))
		}
	}
	host.RunAfterFrames(30, func() {
		check(2)
		before, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		caster.Transform.SetPosition(matrix.Vec3{-.16, .3, .16})
		host.RunAfterFrames(16, func() {
			check(2)
			after, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			x, h := before.Rect.Dx()/2, before.Rect.Dy()
			var cleared, darkened int
			for y := range h {
				delta := int(after.RGBAAt(x, y).R) - int(before.RGBAAt(x, y).R)
				if delta > 5 {
					cleared++
				} else if delta < -5 {
					darkened++
				}
			}
			if min(cleared, darkened) < max(1, h/100) {
				panic(fmt.Sprintf("ray shadow failed to move: %d cleared and %d darkened", cleared, darkened))
			}
			caster.ShaderData.Destroy()
			host.RunAfterFrames(10, func() {
				check(1)
				fmt.Printf("Ray shadow moved, %d cleared and %d darkened, cached geometry settled after removal\n", cleared, darkened)
				os.Exit(0)
			})
		})
	})
}
