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
