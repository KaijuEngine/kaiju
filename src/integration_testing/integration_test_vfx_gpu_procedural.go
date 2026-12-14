package integration_testing

import (
	"fmt"
	"image"
	"os"
	"runtime"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-gpu-procedural"] = vfxGPUProcedural }

// Each operation has its own screen cell. Coincident births make the images
// independent of the CPU and GPU random streams except for oscillation.
func proceduralGrid(aspect matrix.Float) vfx.Effect {
	ops := []vfx.Motion{
		{Type: "attract", Center: matrix.Vec3{.6, .3, 0}, Radius: 1.4, Strength: 4},
		{Type: "repel", Center: matrix.Vec3{.3, .2, 0}, Radius: 1.5, Strength: 3},
		{Type: "oscillate", Axis: matrix.Vec3Right(), Frequency: 1, Strength: .23},
		{Type: "curl", Frequency: 1.2, Strength: 1, Speed: .4, Seed: 41},
		{Type: "spline", Strength: 1, Points: []matrix.Vec3{{}, {.16, .38, 0}, {.44, -.1, 0}, {.3, -.4, 0}}},
		{Type: "morph", Strength: 1, Points: []matrix.Vec3{{-.7, .42, 0}}},
		{Type: "field", Strength: 2, Radius: .7, Center: matrix.Vec3{.18, -.12, 0},
			Points: []matrix.Vec3{
				{0, 1, 0}, {1, 2, 0}, {2, 0, 0}, {1, 1, 0},
				{1, 0, 0}, {0, 2, 0}, {1, 1, 0}, {0, 1, 0},
			}},
		{Type: "flock", Strength: 2.2, Radius: 1},
	}
	e := vfx.NewEffect("Procedural compute")
	for i, op := range ops {
		l := vfx.Layer{
			Name: op.Type, Capacity: 16384, Lifetime: matrix.Vec2{1, 1},
			Offset:   matrix.Vec3{(matrix.Float(i%4) - 1.5) * aspect, matrix.Float(1 - 2*(i/4)), 0},
			Motion:   []vfx.Motion{op},
			Emission: vfx.Emission{Bursts: []vfx.Burst{{Time: vfx.Tick, Count: 1}}},
			Appearance: vfx.Appearance{Shape: "glow", Blend: "additive",
				Color: []string{"#ffffff"}, Size: []matrix.Float{.18}},
		}
		switch op.Type {
		case "oscillate":
			l.Emission.Bursts[0].Count = 512
			l.Appearance.Opacity = []matrix.Float{.025}
		case "field":
			// Exercise a nonzero point offset and operation order. The
			// first operation gently steers into the varying vector grid.
			l.Motion = []vfx.Motion{
				{Type: "morph", Strength: .05, Points: []matrix.Vec3{{.32, -.06, 0}}}, op,
			}
		case "flock":
			// Two cohorts in distinct workgroups. Both groups must see the
			// same pre-step neighbors even when only half the flock draws.
			l.Offset[1] -= .28
			l.Emission.Bursts = []vfx.Burst{{Count: 256}, {Time: vfx.Tick, Count: 256}}
			l.Appearance.Opacity = []matrix.Float{1. / 256}
		}
		e.Add(l)
	}
	return e
}

func vfxGPUProcedural(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	host.SetFrameRateLimit(0)
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	cam := host.PrimaryCamera()
	cam.SetFOV(53.13) // View height of 4 units at Z=0.
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	plan, err := vfx.Compile(proceduralGrid(matrix.Float(host.Window.Width()) / matrix.Float(host.Window.Height())))
	must(err)
	cpuPool, err := effects.ReserveCPU(host, plan, 1)
	must(err)
	gpuPool, err := effects.ReserveBudgeted(host, plan, 1, effects.Budget{MaxDrawPerLayer: 256})
	must(err)
	fullPool, err := effects.ReserveGPU(host, plan, 1)
	must(err)
	cpu, ok := cpuPool.Acquire()
	gpu, ready := gpuPool.Acquire()
	full, acquired := fullPool.Acquire()
	if !ok || !ready || !acquired {
		panic("failed to acquire procedural players")
	}
	for i := range plan.Layers() {
		if cpu.LayerExecution(i) != "cpu" || gpu.LayerExecution(i) != "compute" || full.LayerExecution(i) != "compute" {
			panic("missing procedural GPU path or CPU reference for " + plan.LayerName(i))
		}
	}
	cpu.SetVisible(false)
	step := func(p *effects.Playback, tick int) {
		var source matrix.Vec3
		if tick == 0 {
			p.Restart()
			source[1] = .56
		}
		p.Step(vfx.Tick, source)
	}
	screenshot := func() *image.RGBA {
		img, err := captureScreenshotImage(host)
		must(err)
		return img
	}
	var blank, birth, final, reference *image.RGBA
	compare := func(actual, ref *image.RGBA, replay bool) {
		for i := range plan.Layers() {
			want := 1
			if plan.LayerName(i) == "flock" || plan.LayerName(i) == "oscillate" {
				want = 512
			}
			if n, dropped := gpu.LayerStats(i); n != want || dropped != 0 {
				panic(fmt.Sprintf("%s live %d, dropped %d", plan.LayerName(i), n, dropped))
			}
			checkProceduralCell(plan.LayerName(i), i, blank, birth, actual, ref, replay)
		}
	}
	var before, after runtime.MemStats
	frame := 0
	host.AddAnimationUpdate(func(float64) {
		if frame < 320 {
			step(&gpu, frame%32)
		}
		frame++
	})
	host.RunAfterFrames(128, func() { readSettledMemStats(host, &before) })
	host.RunAfterFrames(320, func() {
		readSettledMemStats(host, &after)
		requireZeroAllocations(&before, &after)
		fmt.Println("VFX GPU procedural 192 frames including restarts, 0 allocations, 0 GCs")
		gpu.SetVisible(false)
	})
	// Leave five rendered frames around each capture for queued draws.
	host.RunAfterFrames(325, func() {
		blank = screenshot()
		gpu.SetVisible(true)
		for t := range 2 {
			step(&gpu, t)
		}
	})
	host.RunAfterFrames(330, func() {
		birth = screenshot()
		tick := 2
		host.AddAnimationUpdate(func(float64) {
			if tick < 32 {
				step(&gpu, tick)
				tick++
			}
		})
	})
	host.RunAfterFrames(365, func() {
		final = screenshot()
		gpu.SetVisible(false)
		for t := range 32 {
			step(&cpu, t)
		}
		cpu.SetVisible(true)
	})
	host.RunAfterFrames(370, func() {
		reference = screenshot()
		compare(final, reference, false)
		cpu.SetVisible(false)
		// Replay all ticks in one render after restarting a hidden layer.
		for t := range 32 {
			step(&gpu, t)
		}
		gpu.SetVisible(true)
	})
	host.RunAfterFrames(375, func() {
		compare(final, screenshot(), true)
		gpu.SetVisible(false)
		// With no draw cap, flock integration and output share a dispatch.
		for t := range 32 {
			step(&full, t)
		}
	})
	host.RunAfterFrames(380, func() {
		compare(screenshot(), reference, false)
		fullPool.Close()
		cpuPool.Close()
		gpuPool.Close()
		os.Exit(0)
	})
}

func checkProceduralCell(name string, cell int, blank, birth, gpu, ref *image.RGBA, replay bool) {
	w, h := blank.Rect.Dx(), blank.Rect.Dy()
	col, row := cell%4, cell/4
	var signal, movement, diff int64
	var span [2]int
	for x := col * w / 4; x < (col+1)*w/4; x++ {
		var peak [2]int64
		for y := row * h / 2; y < (row+1)*h/2; y++ {
			at := blank.PixOffset(x, y)
			bg := int64(blank.Pix[at])
			actual, expected := int64(gpu.Pix[at]), int64(ref.Pix[at])
			peak[0] = max(peak[0], actual-bg)
			peak[1] = max(peak[1], expected-bg)
			signal += matrix.Abs(actual - bg)
			movement += matrix.Abs(actual - int64(birth.Pix[at]))
			diff += matrix.Abs(actual - expected)
		}
		for i, v := range peak {
			if v > 10 {
				span[i]++
			}
		}
	}
	fmt.Printf("GPU %s replay=%t signal=%d movement=%d diff=%d widths=%v\n", name, replay, signal, movement, diff, span)
	if signal < 1000 || movement*2 < signal {
		panic("missing GPU motion for " + name)
	}
	if name == "oscillate" && !replay {
		// Hash and PCG phases differ. Check both distributions cover the
		// expected width (four times the amplitude at half a cycle).
		if min(span[0], span[1]) < h/6 || matrix.Abs(span[0]-span[1]) > h/30 {
			panic("unexpected oscillation width")
		}
	} else if diff*20 > signal {
		panic("GPU procedural image mismatch for " + name)
	}
}
