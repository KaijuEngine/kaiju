package integration_testing

import (
	"fmt"
	"image/color"
	"os"
	"runtime"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	"kaijuengine.com/vfx"
)

func init() {
	tests["vfx-cinematic"] = vfxCinematic
	tests["vfx-cinematic-alloc"] = func(host *engine.Host) { vfxCinematicAlloc(host, false) }
	tests["vfx-lighting-alloc"] = func(host *engine.Host) { vfxCinematicAlloc(host, true) }
}

// Cover the complete cinematic path including weighted volumes, distortion,
// local lighting and motion reprojection. Record only after measurement.
func vfxCinematicAlloc(host *engine.Host, adaptive bool) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	plan, err := vfx.CompilePreset("ashen-dawn")
	must(err)
	budget := effects.Budget{MotionVectors: true}
	if adaptive {
		// Force overload even on fast GPUs. Also exercise per-view sampling.
		budget.TargetGPUFrame = time.Nanosecond
		budget.TargetCoverage = .3
	}
	fx, err := effects.NewBudgeted(host, plan, budget)
	must(err)
	view, _ := host.RenderViews.Default()
	view.SetTemporalAA(true)
	view.SetClusteredLighting(true)
	view.SetSkyEnvironment(rendering.SkyEnvironment{
		Exposure: 1, Zenith: matrix.Vec3{.014, .021, .043},
		Horizon: matrix.Vec3{.008, .011, .024}, Ground: matrix.Vec3{.004, .006, .012},
	})
	floor, material := newPBRTestSphereDrawing(host)
	floor.Mesh = rendering.NewMeshCube(host.MeshCache())
	floor.Transform.SetScale(matrix.Vec3{24, .1, 24})
	floor.Transform.SetPosition(matrix.Vec3{0, -.055, 0})
	material.VertColors = matrix.Color{.18, .18, .23, 1}
	material.MeRoEmAo = matrix.Vec4{0, .92, 0, 1}
	host.Drawings.AddDrawing(floor)
	host.SetFrameRateLimit(0)
	cam := host.PrimaryCamera()
	cam.SetFOV(43)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 1.72, 4.8}, matrix.Vec3{0, 1.3, 0})
	var before, after runtime.MemStats
	var recorder *videoRecorder
	const cycle = 300
	frame := 0
	host.AddAnimationUpdate(func(float64) {
		switch frame {
		case cycle:
			if adaptive && host.Window.GpuInstance.PrimaryDevice().GPUTiming().Supported && fx.LayerLightingPercent(1) != 25 {
				panic("GPU feedback did not reduce Valley fog lighting")
			}
			readSettledMemStats(host, &before)
		case 2 * cycle:
			readSettledMemStats(host, &after)
			requireZeroAllocations(&before, &after)
			fmt.Printf("Ashen Dawn + TAA, lighting %d%%, %d frames, zero Go allocations and GCs\n", fx.LayerLightingPercent(1), cycle)
			if path := os.Getenv("KAIJU_ASHEN_DAWN_VIDEO"); path != "" {
				recorder, err = startVideoRecording(host, videoRecordingOptions{OutputPath: path, FPS: 60})
				must(err)
				break
			}
			fallthrough
		case 3 * cycle:
			if recorder != nil {
				must(host.WaitForRenderThread())
				must(recorder.Stop())
			}
			material.Destroy()
			fx.Close()
			os.Exit(0)
		}
		fx.Step(vfx.Tick, matrix.Vec3{})
		frame++
	})
}

func vfxCinematic(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	view, _ := host.RenderViews.Default()
	cam := host.PrimaryCamera()
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	must(err)
	sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	sd.UVs = matrix.Vec4{0, 0, 1, 1}
	sd.Color = matrix.ColorBlack()
	host.Drawings.AddDrawing(rendering.Drawing{Mesh: rendering.NewMeshQuad(host.MeshCache()), Material: mat, ShaderData: sd})
	for _, key := range []string{"white-density", "black-density"} {
		pixels := make([]byte, 8*8*4)
		for i := range pixels {
			if key == "white-density" || i%4 == 3 {
				pixels[i] = 255
			}
		}
		_, err := host.TextureCache().InsertRawTexture(key, pixels, 8, 8, textures.TextureFilterLinear)
		must(err)
	}
	play := func(shape, texture string, c vfx.Cinematic, b effects.Budget) *effects.Playback {
		plan, err := vfx.Compile(vfx.Effect{Version: vfx.Version, Name: "Optics", Layers: []vfx.Layer{{
			Name: "Probe", Capacity: 1, Lifetime: matrix.Vec2{1, 1}, Emission: vfx.Emission{Bursts: []vfx.Burst{{Count: 1}}},
			Appearance: vfx.Appearance{Shape: shape, Texture: texture, Size: []matrix.Float{1}, Color: []string{"#ffffff"}, Opacity: []matrix.Float{.8}, Blend: "weighted", Cinematic: c},
		}}})
		must(err)
		p, err := effects.NewBudgeted(host, plan, b)
		must(err)
		return p
	}
	lit := vfx.Cinematic{Lighting: "sixWay", Positive: "white-density", Negative: "black-density"}
	volume := vfx.Cinematic{Volume: true, Voxels: 2, Density: 2}
	card := play("sprite", "white-density", lit, effects.Budget{MotionVectors: true})
	fog := play("smoke", "white-density", volume, effects.Budget{})
	empty := play("smoke", "black-density", volume, effects.Budget{})
	heat := play("sprite", "white-density", lit, effects.Budget{Overdraw: true})
	probes := [...]struct {
		p      *effects.Playback
		z, sun matrix.Float
	}{
		{card, .6, 1}, {card, .6, -1}, {fog, -.6, 1}, {fog, 0, 1}, {fog, .6, 1}, {empty, .6, 1}, {heat, .6, 1}, {card, .6, 1},
	}
	var samples [len(probes)]color.RGBA
	var run func(int)
	run = func(i int) {
		if i > 0 {
			probes[i-1].p.SetVisible(false)
		}
		q := probes[i]
		q.p.Restart()
		q.p.SetVisible(true)
		q.p.Step(vfx.Tick, matrix.Vec3{0, 0, q.z})
		view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1, Zenith: matrix.Vec3{.01, .01, .01}, SunDirection: matrix.Vec3{0, 0, q.sun}, SunRadiance: matrix.Vec3{4, 4, 4}})
		view.SetTemporalAA(i == len(probes)-1)
		host.RunAfterFrames(12, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			samples[i] = img.RGBAAt(img.Rect.Dx()/2, img.Rect.Dy()/2)
			if i+1 < len(probes) {
				run(i + 1)
				return
			}
			fmt.Println("Cinematic probes", samples)
			if int(samples[0].R) < int(samples[1].R)+35 || samples[7].R < 70 {
				panic("six-way light direction or temporal resolve failed")
			}
			if samples[2].R > 5 || samples[3].R < 20 || samples[4].R <= samples[3].R || samples[5].R > 5 {
				panic("voxel density or opaque depth clipping failed")
			}
			if samples[6].R < 20 || samples[6].G >= samples[6].R || samples[6].B >= samples[6].G {
				panic("overdraw visualization missing")
			}
			timing := device.GPUTiming()
			motion, temporal := false, false
			for _, pass := range timing.Passes[:timing.Count] {
				motion = motion || pass.Name == "vfx_motion"
				temporal = temporal || pass.Name == "temporal"
			}
			if timing.Supported && (!motion || !temporal) {
				panic(fmt.Sprint("missing particle motion or temporal pass ", timing.Passes[:timing.Count]))
			}
			card.Close()
			heat.Close()
			fog.Close()
			empty.Close()
			sd.Destroy()
			os.Exit(0)
		})
	}
	run(0)
}
