//go:build (debug || rendererbench) && editor

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
	"kaijuengine.com/vfx"
)

func init() {
	for _, scene := range []string{"instances", "materials", "lighting", "ui", "arch", "pan", "particles", "uploads", "static", "warehouse"} {
		tests["bench-"+scene] = func(host *engine.Host) { rendererBenchmark(host, scene) }
	}
}

// Run both backends with the same frame-dependent inputs. Timing a batch
// between queue drains includes submission and presentation without forcing
// a GPU wait between consecutive frames. Readbacks run after measurement.
// KAIJU_BENCH_GPU=1 is a separate profiling run with timestamp queries.
func rendererBenchmark(host *engine.Host, scene string) {
	const warmup = 120
	n := 300
	if scene == "warehouse" {
		n = warehouseRoute
	}
	host.SetFrameRateLimit(0)
	advance := benchmarkScene(host, scene)
	dev := host.Window.GpuInstance.PrimaryDevice()
	extent := dev.LogicalDevice.SwapChain.Extent
	var gpu []rendering.GPUFrameTiming
	if os.Getenv("KAIJU_BENCH_GPU") == "1" {
		dev.SetGPUTimingEnabled(true)
		gpu = make([]rendering.GPUFrameTiming, n)
	}
	drain := func() {
		host.RunOnRenderThread(func(d *rendering.GPUDevice) { d.LogicalDevice.WaitIdle() })
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
	}
	var clock chrono.HighResolutionTimer
	var prev, total time.Duration
	intervals := make([]time.Duration, n)
	var before, after runtime.MemStats
	var shadowSamples warehouseShadowSamples
	view, _ := host.RenderViews.Default()
	var warmupPeak time.Duration
	lastWarmup := time.Now()
	i := -warmup
	host.Updater.AddUpdate(func(float64) {
		if i <= 0 && scene == "warehouse" {
			now := time.Now()
			warmupPeak = max(warmupPeak, now.Sub(lastWarmup))
			lastWarmup = now
		}
		if i == 0 {
			drain()
			if scene == "warehouse" {
				runtime.ReadMemStats(&before)
			}
			if gpu != nil {
				host.RunOnRenderThread(func(d *rendering.GPUDevice) {
					if !d.GPUTiming().Supported {
						panic("GPU timestamps unavailable")
					}
					d.CaptureGPUTimings(gpu)
				})
			}
			clock.Start()
		} else if i > 0 && i <= n {
			now := clock.Elapsed()
			intervals[i-1], prev = now-prev, now
			if i == n {
				drain()
				total = clock.Elapsed()
				if scene == "warehouse" {
					runtime.ReadMemStats(&after)
				}
			}
			if scene == "warehouse" {
				shadowSamples.add(view.LocalShadowStats())
			}
		}
		if i < n {
			advance(i)
			i++
			return
		}
		if gpu != nil {
			if err := host.WaitForRenderThread(); err != nil {
				panic(err)
			}
			if gpu[n-1].Sequence == 0 {
				if i >= n+32 {
					panic("GPU timestamp queries did not retire")
				}
				i++
				return
			}
		}
		if dev.LogicalDevice.SwapChain.Extent != extent {
			panic("window resized during benchmark")
		}
		if path := os.Getenv("KAIJU_BENCH_CAPTURE"); path != "" {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err = writeScreenshotImage(img, path+".png"); err != nil {
				panic(err)
			}
		}
		if mode := os.Getenv("KAIJU_RAY_TRACING"); mode != "" && mode != "0" && (scene == "lighting" || scene == "static") {
			rays := dev.RayTracingStats()
			caps := dev.RayTracingCapabilities()
			if !rays.Dispatched || rays.TraceWidth != uint32(extent.Width()) || rays.TraceHeight != uint32(extent.Height()) ||
				(mode == "advanced" && (!rays.Reflections || !rays.GlobalIllumination)) ||
				(os.Getenv("KAIJU_RAY_PIPELINE") == "0" && rays.DedicatedPipeline) {
				panic(fmt.Sprintf("ray benchmark fell back: %+v %+v", caps, rays))
			}
			fmt.Printf("BENCH RT mode=%s backend=%s instances=%d materials=%d acceleration_bytes=%d filtered=%t reflections=%t gi=%t\n", mode, caps.ActiveBackend, rays.Instances, rays.Materials, rays.AccelerationBytes, rays.Denoised, rays.Reflections, rays.GlobalIllumination)
		}
		slices.Sort(intervals)
		if scene == "warehouse" {
			shadowSamples.report(n)
			host.RunOnRenderThread(func(d *rendering.GPUDevice) {
				w, h := d.SceneRasterSize(view)
				if w != int(extent.Width()) || h != int(extent.Height()) {
					panic(fmt.Sprintf("warehouse requires native raster, got %dx%d for %dx%d", w, h, extent.Width(), extent.Height()))
				}
				fmt.Printf("BENCH warehouse raster=%dx%d present=%v warmup_peak_ms=%.5f p99_ms=%.5f max_ms=%.5f mallocs=%d bytes=%d gc=%d\n",
					w, h, host.PresentationStatus().Active, float64(warmupPeak)/1e6, float64(intervals[99*n/100-1])/1e6, float64(intervals[n-1])/1e6,
					after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc, after.NumGC-before.NumGC)
			})
		}
		fmt.Printf("BENCH scene=%s api=%s size=%dx%d frames=%d mean_ms=%.5f p50_ms=%.5f p95_ms=%.5f fps=%.2f\n", scene, dev.Backend(), extent.Width(), extent.Height(), n, float64(total)/float64(n)/1e6, float64(intervals[n/2-1])/1e6, float64(intervals[95*n/100-1])/1e6, float64(n)/total.Seconds())
		if gpu != nil {
			samples := make([]time.Duration, n)
			sums := map[string]time.Duration{}
			for j := range gpu {
				s := &gpu[j]
				if s.Duration <= 0 || s.Dropped != 0 || s.Sequence == 0 || (j > 0 && s.Sequence != gpu[j-1].Sequence+1) {
					panic(fmt.Sprintf("invalid timestamp sample %d, sequence %d, %d dropped", j, s.Sequence, s.Dropped))
				}
				samples[j] = s.Duration
				for _, p := range s.Passes[:s.Count] {
					sums[p.Name] += p.Duration
				}
			}
			slices.Sort(samples[:])
			for key, t := range sums {
				sums[key] = t / time.Duration(n)
			}
			fmt.Printf("BENCH GPU scene=%s api=%s p50_ms=%.5f p95_ms=%.5f passes=%v\n", scene, dev.Backend(), float64(samples[n/2-1])/1e6, float64(samples[95*n/100-1])/1e6, sums)
		}
		os.Exit(0)
	})
}

func benchmarkScene(host *engine.Host, scene string) func(int) {

	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 8}, matrix.Vec3{})
	cam.SetFOV(60)
	switch scene {
	case "warehouse":
		return benchmarkWarehouse(host)
	case "ui":
		t := &uiFrameCost{host: host, size: 1}
		t.load()
		return func(i int) { uiFrameCostCases[2].change(t, i) }
	case "particles":
		_, fx := setupVFXEventGraph(host)
		return func(i int) {
			a := matrix.Float(i) * .043
			fx.Step(vfx.Tick, matrix.Vec3{.18 * matrix.Sin(a), 0, .13 * matrix.Cos(a)})
		}
	case "static":
		return benchmarkStatic(host)
	case "lighting":
		benchmarkSun(host)
		var moving *matrix.Transform
		for j := range 96 {
			d, sd := newPBRTestSphereDrawing(host)
			sd.VertColors = matrix.Color{.16, .45 + .04*float32(j%8), .82, 1}
			d.Transform.SetScale(matrix.Vec3{.37, .37, .37})
			d.Transform.SetPosition(matrix.Vec3{matrix.Float(j%12) - 5.5, matrix.Float(j/12) - 3.5, 1})
			if j == 42 {
				moving = d.Transform
			}
			host.Drawings.AddDrawing(d)
		}
		return func(i int) { moving.SetPosition(matrix.Vec3{2 * matrix.Sin(matrix.Float(i)*.035), 0, 2}) }
	case "arch", "pan":
		mat, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
		if err != nil {
			panic(err)
		}
		tex, err := host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
		if err != nil {
			panic(err)
		}
		for section := range 2 {
			verts, indices := fixture.Arch(512, section)
			h, err := vg.Build(verts, indices, nil)
			if err != nil {
				panic(err)
			}
			mesh := host.MeshCache().MeshWithGeometry(fmt.Sprintf("bench-arch-%d", section), verts, indices, h)
			e := engine.NewEntity(host.WorkGroup())
			sd := shader_data_registry.Create("basic").(*shader_data_registry.ShaderDataStandard)
			sd.Color = matrix.ColorWhite()
			host.Drawings.AddDrawing(rendering.Drawing{Material: mat.CreateInstance([]*rendering.Texture{tex}), Mesh: mesh, ShaderData: sd, Transform: &e.Transform, ViewCuller: &host.Cameras.Primary})
		}
		return func(i int) {
			x := matrix.Float(0)
			if scene == "pan" {
				x = matrix.Sin(matrix.Float(i)*.03) * 4
			}
			cam.SetPositionAndLookAt(matrix.Vec3{x, 0, 24}, matrix.Vec3{})
		}
	}
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	if err != nil {
		panic(err)
	}
	if scene == "uploads" {
		return benchmarkUploads(host, mat)
	}
	mesh := rendering.NewMeshTexturableCube(host.MeshCache())
	var inst *rendering.Material
	for i := range 1024 {
		if i == 0 || scene == "materials" && i%4 == 0 {
			tex, err := host.TextureCache().InsertRawTexture(fmt.Sprintf("bench%d.raw", i), cratePixels(32), 32, 32, textures.TextureFilterLinear)
			if err != nil {
				panic(err)
			}
			inst = mat.CreateInstance([]*rendering.Texture{tex})
		}
		e := engine.NewEntity(host.WorkGroup())
		e.Transform.SetPosition(matrix.Vec3{(matrix.Float(i%32) - 15.5) * .45, (matrix.Float(i/32) - 15.5) * .25, 0})
		e.Transform.SetScale(matrix.Vec3{.22, .22, .22})
		sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
		sd.Color = matrix.Color{.8, .6, .25, 1}
		sd.UVs = matrix.Vec4{0, 0, 1, 1}
		host.Drawings.AddDrawing(rendering.Drawing{Material: inst, Mesh: mesh, ShaderData: sd, Transform: &e.Transform, ViewCuller: &host.Cameras.Primary})
	}
	return func(i int) {
		cam.SetPositionAndLookAt(matrix.Vec3{matrix.Sin(matrix.Float(i) * .03), 0, 8}, matrix.Vec3{})
	}
}

// Refresh independent vertex buffers and one shared material texture each
// frame. Rotate the patch color and move one corner of every quad.
func benchmarkUploads(host *engine.Host, mat *rendering.Material) func(int) {
	tex, err := host.TextureCache().InsertRawTexture("bench-update.raw", cratePixels(64), 64, 64, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	inst := mat.CreateInstance([]*rendering.Texture{tex})
	cache := host.MeshCache()
	var keys [32]string
	var verts [32][]rendering.Vertex
	for j := range keys {
		keys[j] = fmt.Sprintf("upload%d", j)
		v, indices := rendering.MeshQuadData()
		verts[j] = v
		mesh := cache.DynamicMesh(keys[j], v, indices)
		e := engine.NewEntity(host.WorkGroup())
		e.Transform.SetPosition(matrix.Vec3{(matrix.Float(j%8) - 3.5) * 1.9, (matrix.Float(j/8) - 1.5) * 2, 0})
		e.Transform.SetScale(matrix.Vec3{1.6, 1.6, 1})
		sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
		sd.Color = matrix.ColorWhite()
		sd.UVs = matrix.Vec4{0, 0, 1, 1}
		host.Drawings.AddDrawing(rendering.Drawing{Material: inst, Mesh: mesh, ShaderData: sd, Transform: &e.Transform, ViewCuller: &host.Cameras.Primary})
	}
	var patches [2][]rendering.GPUImageWriteRequest
	for j := range patches {
		data := make([]byte, 32*32*4)
		for k := 0; k < len(data); k += 4 {
			data[k+j], data[k+3] = 255, 255
		}
		patches[j] = []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{16, 16, 32, 32}, Pixels: data}}
	}
	// Texture writes access the render thread's pending upload queue.
	var paint [2]func(*rendering.GPUDevice)
	for j := range paint {
		paint[j] = func(dev *rendering.GPUDevice) { dev.TextureWritePixels(tex, patches[j]) }
	}
	return func(i int) {
		if i < -115 {
			return
		}
		for j, key := range keys {
			verts[j][0].Position[2] = matrix.Sin(matrix.Float(i+j) * .17)
			cache.UpdateMeshVertices(key, verts[j])
		}
		host.RunOnRenderThread(paint[i&1])
	}
}
