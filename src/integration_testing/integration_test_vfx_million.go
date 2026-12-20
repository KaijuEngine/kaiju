package integration_testing

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() {
	tests["vfx-million"] = func(host *engine.Host) { vfxField(host, 1, 1_000_000) }
	tests["vfx-pool"] = func(host *engine.Host) { vfxField(host, 1000, 256) }
}

func vfxBenchmarkNumber(name string, fallback int) int {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 || value > vfx.MaxParticles {
		panic("invalid " + name)
	}
	return value
}

// A steady million tiny additive sparks with one second of continuous
// turnover. Keep the entire ball inside the frustum at the test aspect.
// Collect actual Vulkan pass timestamps independently of wall time.
func vfxField(host *engine.Host, leases, defaultCount int) {
	const warmup, frames = 120, 240
	count := vfxBenchmarkNumber("KAIJU_VFX_COUNT", defaultCount)
	variable := os.Getenv("KAIJU_VFX_VARIABLE") == "1"
	budget := effects.Budget{MaxDrawPerLayer: vfxBenchmarkNumber("KAIJU_VFX_DRAW_LIMIT", 0),
		TargetGPUFrame: time.Microsecond * time.Duration(vfxBenchmarkNumber("KAIJU_VFX_TARGET_US", 0))}
	pass := "vfx_additive"
	layer := vfx.Layer{
		Name: "Field", Capacity: count, Rate: matrix.Float(count), Lifetime: matrix.Vec2{1, 1},
		Radius: 1.3, Emission: vfx.Emission{Shape: "ball"}, Spread: matrix.Vec3{.13, .13, .13},
		Appearance: vfx.Appearance{Shape: "spark", Blend: "additive", Size: []matrix.Float{.006}, Aspect: 2,
			Color: []string{"#602bf0", "#26a6ff"}, Opacity: []matrix.Float{.18}},
	}
	if os.Getenv("KAIJU_VFX_SMOKE") == "1" {
		pass = "transparent"
		switch os.Getenv("KAIJU_VFX_RESOLUTION") {
		case "half":
			budget.Resolution = effects.VFXHalf
		case "quarter":
			budget.Resolution = effects.VFXQuarter
		case "adaptive":
			budget.Resolution = effects.VFXAdaptive
		case "", "full":
		default:
			panic("KAIJU_VFX_RESOLUTION must be full, half, quarter or adaptive")
		}
		layer.Appearance = vfx.Appearance{Shape: "smoke", Size: []matrix.Float{.15},
			Color: []string{"#5686ff"}, Opacity: []matrix.Float{.05}}
	}
	procedural := os.Getenv("KAIJU_VFX_PROCEDURAL") == "1"
	if procedural {
		// Same population, turnover and material as the baseline. Use light
		// guidance so the entire cloud keeps moving through the vector field
		// instead of collapsing onto the spline or morph targets.
		layer.Motion = []vfx.Motion{
			{Type: "spline", Strength: .00015, Points: []matrix.Vec3{
				{-.55, -.3, 0}, {-.25, .35, .3}, {.25, -.35, -.3}, {.55, .3, 0},
			}},
			{Type: "morph", Strength: .015, Points: []matrix.Vec3{
				{0, 1, 0}, {1, 0, 0}, {0, -1, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1},
			}},
			{Type: "attract", Strength: .35, Center: matrix.Vec3{.45, .15, 0}, Radius: 2},
			{Type: "repel", Strength: .45, Center: matrix.Vec3{-.45, -.15, 0}, Radius: 1.3},
			{Type: "field", Strength: .65, Radius: 1.65, Points: []matrix.Vec3{
				{1, -1, 0}, {1, 1, 0}, {-1, -1, 0}, {-1, 1, 0},
				{1, -1, 0}, {1, 1, 0}, {-1, -1, 0}, {-1, 1, 0},
			}},
			{Type: "curl", Strength: .18, Frequency: 2, Speed: 1},
			{Type: "oscillate", Strength: .035, Frequency: 1.25, Axis: matrix.Vec3Up()},
			{Type: "flock", Strength: .35, Radius: 1.1},
		}
	} else if os.Getenv("KAIJU_VFX_MOTION") == "1" {
		layer.Motion = []vfx.Motion{{Type: "drag", Strength: .4}, {Type: "turbulence", Strength: .2, Frequency: 2, Speed: 1}}
	}
	if variable {
		layer.Lifetime[0] = .5
	}
	if leases > 1 {
		layer.Radius = .095
		layer.Appearance.Size = []matrix.Float{.009}
	}
	source := vfx.Effect{Version: vfx.Version, Name: "Spark field", Layers: []vfx.Layer{layer}}
	controlled := os.Getenv("KAIJU_VFX_PARAMETERS") == "1"
	if controlled {
		// Keep lifetime, population and draw count identical to the baseline.
		target := "offset"
		if len(layer.Motion) != 0 {
			target = "acceleration"
		}
		source.Parameters = []vfx.Parameter{
			{Name: "gain", Type: "float", Default: 1, Max: 2},
			{Name: "tint", Type: "color", Color: matrix.ColorWhite()},
			{Name: "drift", Type: "vector"},
		}
		source.Layers[0].Bindings = []vfx.Binding{
			{Parameter: "gain", Target: "emission"},
			{Parameter: "tint", Target: "color"},
			{Parameter: "drift", Target: target},
		}
	}
	plan, err := vfx.Compile(source)
	if err != nil {
		panic(err)
	}
	var pool *effects.Pool
	cpu := os.Getenv("KAIJU_VFX_CPU") == "1"
	if cpu {
		pool, err = effects.ReserveCPU(host, plan, leases)
	} else {
		pool, err = effects.ReserveBudgeted(host, plan, leases, budget)
		if budget.Resolution != effects.VFXFull {
			pass = "vfx_reduced"
		}
	}
	if err != nil {
		panic(err)
	}
	fields := make([]effects.Playback, leases)
	origins := make([]matrix.Vec3, leases)
	for j := range fields {
		var ok bool
		if leases > 1 {
			fields[j], ok = pool.AcquireSeeded(uint64(j + 1))
			origins[j] = matrix.Vec3{(matrix.Float(j%40) - 19.5) * .14, (matrix.Float(j/40) - 12) * .14, 0}
		} else {
			fields[j], ok = pool.Acquire()
		}
		if !ok || ((leases > 1 || variable) && !cpu && !fields[j].GPULayer(0)) {
			panic("failed to acquire field on requested backend")
		}
	}
	field := fields[0]
	if procedural && !cpu && field.LayerExecution(0) != "compute" {
		panic("procedural benchmark requires GPU compute")
	}
	fmt.Printf("VFX GPU execution %t, motion operations %d\n", field.GPULayer(0), len(layer.Motion))
	host.SetFrameRateLimit(0)
	// Additive-only particles need a scene behind them. With a transparent
	// background the final composite would discard their zero coverage.
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	cam := host.PrimaryCamera()
	cam.SetFOV(55)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	samples := make([]rendering.GPUFrameTiming, frames)
	var before, after runtime.MemStats
	var start time.Time
	var wall time.Duration
	low, high := 100, 0
	population := 0
	i := -warmup
	host.AddAnimationUpdate(func(float64) {
		if controlled {
			wave := matrix.Sin(matrix.Float(i) * .05)
			if !field.SetFloat("gain", 1+wave*.15) ||
				!field.SetColor("tint", matrix.Color{1, float32(.8 + wave*.2), 1, 1}) ||
				!field.SetVector("drift", matrix.Vec3{wave * .08, 0, 0}) {
				panic("invalid million-spark parameter update")
			}
		}
		for j := range fields {
			fields[j].Step(vfx.Tick, origins[j])
		}
		i++
		if i == 0 {
			for j := range fields {
				live, dropped := fields[j].LayerStats(0)
				if (!variable && live != layer.Capacity) || live < layer.Capacity/2 || dropped != 0 {
					panic(fmt.Sprintf("unexpected population %d dropped %d", live, dropped))
				}
				population += live
			}
			host.RunOnRenderThread(func(g *rendering.GPUDevice) { g.CaptureGPUTimings(samples) })
			readSettledMemStats(host, &before)
			start = time.Now()
		}
		if i == frames {
			wall = time.Since(start)
			readSettledMemStats(host, &after)
		}
		if i > 0 && i <= frames {
			low, high = min(low, pool.QualityPercent()), max(high, pool.QualityPercent())
		}
		if i <= frames {
			return
		}
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		if samples[frames-1].Sequence == 0 && device.GPUTiming().Supported && i < frames+32 {
			return
		}
		size := device.LogicalDevice.SwapChain.Extent
		fmt.Printf("VFX %d live after warmup, %d leases, quality %d-%d%%, %s %dx%d, %d frames, mean wall %v, %d mallocs, %d bytes, %d GCs\n", population, leases, low, high, device.PhysicalDevice.Properties.DeviceName, size.X(), size.Y(), frames, wall/frames, after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc, after.NumGC-before.NumGC)
		if device.GPUTiming().Supported {
			var times, compute [frames]time.Duration
			var work rendering.GPUInvocationCounts
			for j, s := range samples {
				if s.Statistics.Supported {
					if s.Statistics.Dropped != 0 || s.Statistics.VFX.Vertex == 0 {
						panic("incomplete VFX pipeline statistics")
					}
					work = work.Add(s.Statistics.VFX)
				}
				for _, p := range s.Passes[:s.Count] {
					if p.Name == pass {
						times[j] = p.Duration
					}
					if p.Name == "vfx_compute" {
						compute[j] = p.Duration
					}
				}
				if s.Sequence == 0 || times[j] == 0 || (field.GPULayer(0) && compute[j] == 0) {
					panic("missing VFX GPU sample")
				}
			}
			slices.Sort(times[:])
			fmt.Printf("VFX %s GPU median %v p95 %v\n", pass, times[frames/2], times[frames*95/100])
			if work.Vertex > 0 {
				fmt.Printf("VFX invocations/frame: %d vertices, %d fragments (%.2f per output pixel)\n",
					work.Vertex/frames, work.Fragment/frames, float64(work.Fragment)/frames/float64(size.X()*size.Y()))
			}
			if field.GPULayer(0) {
				slices.Sort(compute[:])
				fmt.Printf("VFX compute GPU median %v p95 %v\n", compute[frames/2], compute[frames*95/100])
			}
		}
		// Read back after timing so an empty image cannot look like a speedup.
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		bright := 0
		for i := 2; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 64 {
				bright++
			}
		}
		fmt.Printf("VFX bright blue pixels %d\n", bright)
		if bright < img.Bounds().Dx()*img.Bounds().Dy()/30 {
			panic("missing million-spark field")
		}
		// The CPU comparison streams host buffers through the renderer.
		// Its process-wide counts are diagnostic. CPU simulation allocations
		// are checked independently by the vfx package tests.
		if field.GPULayer(0) {
			requireZeroAllocations(&before, &after)
		} else {
			fmt.Println("CPU VFX path: reporting process heap activity without the GPU allocation check")
		}
		for j := range fields {
			fields[j].Close()
		}
		pool.Close()
		os.Exit(0)
	})
}
