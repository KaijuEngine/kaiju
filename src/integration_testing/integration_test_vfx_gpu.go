package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() {
	tests["vfx-gpu"] = func(host *engine.Host) { vfxGPU(host, false) }
	tests["vfx-gpu-cinematic"] = func(host *engine.Host) { vfxGPU(host, true) }
}

// Use deterministic spawn points and glow masks, which ignore random spin
// and phase. Each layer has its own color channel and material pass so that
// a missing indirect draw cannot be hidden by another working layer.
func vfxGPU(host *engine.Host, cinematic bool) {
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	host.PrimaryCamera().SetFOV(50)
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	left := vfx.Layer{
		Name: "Ballistic", Capacity: 327, Rate: 480, Lifetime: matrix.Vec2{.75, .75},
		Offset: matrix.Vec3{-.65, -.35, 0}, Velocity: matrix.Vec3{0, 1.65, 0},
		Acceleration: matrix.Vec3{.35, -1.2, 0},
		Appearance: vfx.Appearance{Shape: "glow", Blend: "additive", Color: []string{"#ff0000", "#780000"},
			// Both GPU paths should use the same timed curves as CPU playback.
			SizeKeys:  []vfx.CurveKey{{Ease: "bezier", Handles: matrix.Vec4{.1, .7, .3, 1}}, {Time: .32, Ease: "smooth"}, {Time: 1}},
			ColorKeys: []vfx.CurveKey{{Ease: "in"}, {Time: .85}},
			Size:      []matrix.Float{.12, .21, .09}, Opacity: []matrix.Float{.09, .04}},
	}
	right := left.Clone("Wind")
	right.Offset[0] = .65
	right.WindResponse = 1.1
	right.Motion = []vfx.Motion{
		{Type: "drag", Strength: .7},
		{Type: "turbulence", Frequency: 1.8, Strength: 1.4, Speed: .8, Seed: 19},
	}
	right.Appearance.Blend = "weighted"
	right.Appearance.Color = []string{"#0000ff", "#000096"}
	if cinematic {
		// A camera-facing sun makes the lighting independent of random
		// billboard spin. Compare both indirect pipelines against CPU draws.
		view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1,
			SunDirection: matrix.Vec3{0, 0, 1}, SunRadiance: matrix.Vec3{3, 3, 3}})
		left.Appearance.Cinematic = vfx.Cinematic{Lighting: "lit", Shadow: .6, Fresnel: .35}
		right.Appearance.Cinematic = vfx.Cinematic{Lighting: "lit", Scattering: -.2}
	}
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	plan, err := vfx.Compile(vfx.NewEffect("GPU comparison", left, right))
	must(err)
	cpuPool, err := effects.ReserveCPU(host, plan, 1)
	must(err)
	gpuPool, err := effects.ReserveGPU(host, plan, 1)
	must(err)
	cpu, cpuOK := cpuPool.Acquire()
	gpu, gpuOK := gpuPool.Acquire()
	if !cpuOK || !gpuOK || !gpu.GPULayer(0) || !gpu.GPULayer(1) || cpu.GPULayer(0) || cpu.GPULayer(1) {
		panic("vfx-gpu requires GPU simulation and a CPU reference")
	}
	capture := func(next func(*image.RGBA)) {
		host.RunAfterFrames(6, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			next(img)
		})
	}
	var blank *image.RGBA
	var tick int
	stages := [...]struct {
		name  string
		ticks int
	}{
		{"initial", 18},
		{"restart", 18},
		{"single step", 1},
		{"gap", 17},
		{"hidden wrap", 98},
		{"drain", 45},
	}
	var run func(int)
	run = func(i int) {
		if i == len(stages) {
			cpuPool.Close()
			gpuPool.Close()
			os.Exit(0)
		}
		stage := stages[i]
		switch stage.name {
		case "restart":
			// Reach the same tick as the first sample at a different origin.
			cpu.Restart()
			gpu.Restart()
		case "drain":
			cpu.Stop()
			gpu.Stop()
		}
		for range stage.ticks {
			t := matrix.Float(tick)
			wind := matrix.Vec3{2 * matrix.Cos(t*.18), 0, 0}
			origin := matrix.Vec3{.2 * matrix.Sin(t*.12), .05 * matrix.Cos(t*.22), 0}
			if tick%19 == 7 {
				origin[0] = 30 // Mix offscreen particles into the same dispatch.
			}
			for _, b := range []*effects.Playback{&cpu, &gpu} {
				b.SetWind(wind)
				b.Step(vfx.Tick, origin)
			}
			tick++
		}
		for j := range plan.Layers() {
			n, d := cpu.LayerStats(j)
			if live, dropped := gpu.LayerStats(j); live != n || dropped != d {
				panic(fmt.Sprintf("VFX %s layer %d: GPU live/drops %d/%d, CPU %d/%d", stage.name, j, live, dropped, n, d))
			}
		}
		cpu.SetVisible(false)
		show := func() {
			gpu.SetVisible(true)
			capture(func(actual *image.RGBA) {
				gpu.SetVisible(false)
				cpu.SetVisible(true)
				capture(func(reference *image.RGBA) {
					if stage.name == "drain" {
						if !gpu.Finished() || !cpu.Finished() {
							panic("VFX did not drain")
						}
						checkVFXGPUFrame(stage.name, blank, blank, actual)
					} else {
						checkVFXGPUFrame(stage.name, blank, reference, actual)
					}
					run(i + 1)
				})
			})
		}
		if stage.name == "hidden wrap" {
			capture(func(hidden *image.RGBA) {
				checkVFXGPUFrame("hidden", blank, blank, hidden)
				show()
			})
		} else {
			show()
		}
	}
	capture(func(img *image.RGBA) {
		blank = img
		run(0)
	})
}

// Compare against the visible effect's signal, not a screen-sized average
// dominated by empty pixels. Allow small GPU arithmetic and blend differences.
func checkVFXGPUFrame(name string, blank, cpu, gpu *image.RGBA) {
	if cpu.Bounds() != blank.Bounds() || gpu.Bounds() != blank.Bounds() {
		panic("VFX comparison changed resolution")
	}
	for _, channel := range []int{0, 2} {
		var signal, diff int64
		for i := channel; i < len(blank.Pix); i += 4 {
			ref := int64(cpu.Pix[i])
			signal += matrix.Abs(ref - int64(blank.Pix[i]))
			diff += matrix.Abs(ref - int64(gpu.Pix[i]))
		}
		fmt.Printf("VFX GPU %s channel %d: signal %d, absolute error %d\n", name, channel, signal, diff)
		if cpu != blank && signal < 1000 || diff*50 > signal {
			panic("VFX GPU image differs from CPU reference")
		}
	}
}
