package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() { tests["ray-local"] = testRayLocal }

// Run with KAIJU_RAY_TRACING=medium. The light at (-1,y,1) projects a
// stationary sphere at (-0.4,0,0.4) onto the wall at (0,-2y/3,0). The
// center column never sees the sphere directly. Compare against a lit
// reference at the same pose to isolate local shadows from ambient AO.
func testRayLocal(host *engine.Host) {
	device := host.Window.GpuInstance.PrimaryDevice()
	if !device.LogicalDevice.RayQueriesEnabled() {
		panic("ray-local requires KAIJU_RAY_TRACING=medium and a ray query device")
	}
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 1.6}, matrix.Vec3Zero())
	cam.SetFOV(60)
	wall, data := newPBRTestSphereDrawing(host)
	wall.Mesh = rendering.NewMeshQuad(host.MeshCache())
	wall.Transform.SetScale(matrix.Vec3{5, 4, 1})
	wall.SkipShadows = true
	data.VertColors = matrix.ColorWhite()
	data.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(wall)
	caster, _ := newPBRTestSphereDrawing(host)
	caster.SkipShadows = true
	caster.Transform.SetPosition(matrix.Vec3{-.4, 0, .4})
	caster.Transform.SetScale(matrix.Vec3{.10, .10, .10})
	host.Drawings.AddDrawing(caster)

	capture := func(active bool) *image.RGBA {
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		s := device.RayTracingStats()
		if !s.Dispatched || !s.Denoised || s.HistoryBytes == 0 || s.DirectionalShadows ||
			s.LocalShadows != active || (active && s.LocalLights != 1) ||
			s.Instances != 2 || s.TLASBuilds != 0 || s.BLASBuilds != 0 {
			panic(fmt.Sprintf("unexpected local shadow state active=%t %+v", active, s))
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		return img
	}
	var exercise func(rendering.LightType, string)
	exercise = func(kind rendering.LightType, name string) {
		entity := engine.NewEntity(host.WorkGroup())
		light := rendering.NewLight(device, host.AssetDatabase(), host.MaterialCache(), kind)
		light.SetIntensity(3)
		light.SetAmbient(matrix.Vec3{.03, .03, .03})
		entry := host.Lighting().Lights.Add(&entity.Transform, light)
		move := func(y matrix.Float) {
			p := matrix.Vec3{-1, y, 1}
			entity.Transform.SetPosition(p)
			entry.SetPosition(p)
			entry.SetDirection(p.Negative().Normal())
		}
		move(.5)
		host.RunAfterFrames(24, func() {
			lit := capture(false)
			entry.SetCastsShadows(true)
			host.RunAfterFrames(16, func() {
				before := capture(true)
				move(-.5)
				host.RunAfterFrames(16, func() {
					after := capture(true)
					x, h := lit.Rect.Dx()/2, lit.Rect.Dy()
					var cleared, darkened int
					for y := range h {
						a := int(before.RGBAAt(x, y).R)
						b := int(after.RGBAAt(x, y).R)
						if int(lit.RGBAAt(x, y).R)-a > 40 && b-a > 40 {
							cleared++
						} else if a-b > 40 {
							darkened++
						}
					}
					if min(cleared, darkened) < max(1, h/30) {
						panic(fmt.Sprintf("%s shadow failed to move: %d cleared and %d darkened", name, cleared, darkened))
					}
					fmt.Printf("%s shadow moved, %d cleared and %d darkened\n", name, cleared, darkened)
					host.Lighting().Lights.Remove(entry)
					if kind == rendering.LightTypePoint {
						exercise(rendering.LightTypeSpot, "Spot")
					} else {
						os.Exit(0)
					}
				})
			})
		})
	}
	exercise(rendering.LightTypePoint, "Point")
}
