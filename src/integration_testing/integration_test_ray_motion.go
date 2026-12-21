package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func init() {
	tests["ray-motion"] = testRayMotion
	tests["ray-motion-animated"] = testRayMotionAnimated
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

// With KAIJU_RAY_TRACING=medium or advanced, a moving vertex stream and
// a skinned mesh cast separate shadows, each without moving its model.
// Their bind position at the origin would leave the sampled wall lit.
func testRayMotionAnimated(host *engine.Host) {
	device := host.Window.GpuInstance.PrimaryDevice()
	wall := rayShadowWall(host)
	mat, err := host.MaterialCache().Material("pbr_skinned.material")
	if err != nil {
		panic(err)
	}
	vertices, indices := rendering.MeshQuadData()
	for i := range vertices {
		vertices[i].Position.ScaleAssign(.32)
		vertices[i].JointIds = matrix.Vec4i{0, 1}
		vertices[i].JointWeights = matrix.Vec4{.75, .25}
	}
	skin := shader_data_registry.Create("pbr_skinned").(*shader_data_registry.ShaderDataPbrSkinned)
	skin.VertColors, skin.MeRoEmAo = matrix.ColorWhite(), matrix.Vec4{0, 1, 0, 1}
	bones := engine.NewEntity(host.WorkGroup())
	cache := host.MeshCache()
	host.Drawings.AddDrawing(rendering.Drawing{
		Mesh: cache.Mesh("ray-skinned", vertices, indices), Material: mat.CreateInstance(wall.Material.Textures),
		ShaderData: skin, Transform: &bones.Transform, ViewCuller: &host.Cameras.Primary, SkipShadows: true,
	})
	const key = "ray-deformed"
	card, _ := newPBRTestSphereDrawing(host)
	deformed := make([]rendering.Vertex, len(vertices))
	copy(deformed, vertices)
	card.Mesh = cache.DynamicMesh(key, deformed, indices)
	card.SkipShadows = true
	host.Drawings.AddDrawing(card)
	move := func(x matrix.Float) {
		palette := [2]matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity()}
		palette[0].Translate(matrix.Vec3{x, .16, .5})
		palette[1].Translate(matrix.Vec3{x, .96, .5})
		if !skin.SetSkinPalette(palette[:]) {
			panic("skin palette update failed")
		}
		for i := range deformed {
			deformed[i].Position = vertices[i].Position.Add(matrix.Vec3{x, -.36, .5})
		}
		cache.UpdateMeshVertices(key, deformed)
	}
	frame := 0
	update := host.Updater.AddUpdate(func(float64) {
		frame++
		move(-.5 + matrix.Float(frame)*.0002)
	})
	check := func(refits int) {
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		s := device.RayTracingStats()
		if !s.Dispatched || !s.DirectionalShadows || s.Instances != 3 || s.AnimatedInstances != 2 ||
			s.BLASCount != 3 || s.BLASBuilds != 0 || s.BLASRefits != refits || (s.TLASBuilds == 1) != (refits > 0) {
			panic(fmt.Sprintf("expected %d animated refits, got %+v", refits, s))
		}
	}
	host.RunAfterFrames(40, func() {
		check(2)
		before, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		host.Updater.RemoveUpdate(&update)
		move(-1)
		host.RunAfterFrames(40, func() {
			check(0)
			after, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			x, h := before.Rect.Dx()/2, before.Rect.Dy()
			var changes [2]int
			for y := 0; y < h; y++ {
				if int(after.RGBAAt(x, y).R)-int(before.RGBAAt(x, y).R) > 10 {
					changes[y*2/h]++
				}
			}
			if min(changes[0], changes[1]) < max(1, h/20) {
				panic(fmt.Sprintf("expected both animated ray shadows to clear, got %v", changes))
			}
			fmt.Printf("Ray dynamic and skinned meshes refit and settled, shadow pixels cleared %v\n", changes)
			os.Exit(0)
		})
	})
}

func rayShadowWall(host *engine.Host) rendering.Drawing {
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

	wall, data := newPBRTestSphereDrawing(host)
	wall.Mesh = rendering.NewMeshQuad(host.MeshCache())
	wall.Transform.SetScale(matrix.Vec3{5, 4, 1})
	wall.SkipShadows = true
	data.VertColors = matrix.ColorWhite()
	data.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(wall)
	return wall
}

// The camera sees only the wall down its center line. Both objects are
// excluded from raster shadow maps. Moving the sphere must move its ray
// shadow without rebuilding either mesh, and removal must retire its BLAS.
func testRayMotion(host *engine.Host) {
	device := host.Window.GpuInstance.PrimaryDevice()
	if !device.LogicalDevice.RayQueriesEnabled() {
		panic("ray-motion requires KAIJU_RAY_TRACING=contact and a ray query device")
	}
	rayShadowWall(host)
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
