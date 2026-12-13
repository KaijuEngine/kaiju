//go:build debug && editor

package integration_testing

import (
	"fmt"
	"os"
	"runtime"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func init() { tests["current-depth"] = testCurrentDepth }

// Keep all camera and static placement inputs unchanged. Moving only the
// occluder must expose the masked field in the very first rendered frame.
func testCurrentDepth(host *engine.Host) {
	adaptive := os.Getenv("KAIJU_HIZ_CURRENT") == "adaptive"
	if !adaptive && os.Getenv("KAIJU_HIZ_CURRENT") != "1" {
		panic("current-depth requires KAIJU_HIZ_CURRENT=1 or adaptive")
	}
	cam := host.PrimaryCamera()
	cam.SetProperties(60, .1, 20, float32(host.Window.Width()), float32(host.Window.Height()))
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()

	sphere, red := newPBRTestSphereDrawing(host)
	front := matrix.Vec3{0, 0, 2}
	sphere.Transform.SetPosition(front)
	host.Drawings.AddDrawing(sphere)

	// Tile the central square with an odd number of quads so the sampled
	// center falls inside a card in either odd or even framebuffer sizes.
	const side = 65
	const step = matrix.Float(1.0 / 64)
	quad := rendering.NewMeshUnitQuad(host.MeshCache())
	models := make([]matrix.Mat4, side*side)
	for i := range models {
		x, y := matrix.Float(i%side-side/2), matrix.Float(i/side-side/2)
		models[i] = matrix.Mat4Identity()
		models[i].Scale(matrix.Vec3{step / 2, step / 2, 1})
		models[i].Translate(matrix.Vec3{x * step, y * step, 0})
	}
	instances, err := rendering.NewStaticInstances(quad, models)
	if err != nil {
		panic(err)
	}
	masked, err := host.MaterialCache().Material("pbr_masked.material")
	if err != nil {
		panic(err)
	}
	green := shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
	green.VertColors = matrix.ColorGreen()
	host.Drawings.AddDrawing(rendering.Drawing{
		Mesh: quad, Static: instances, ShaderData: green,
		Material: masked.CreateInstance(sphere.Material.Textures),
	})

	checkPixel := func(covered bool) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		p := img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
		if (covered && p.R <= p.G) || (!covered && p.G <= p.R) {
			panic(fmt.Sprintf("current-depth covered=%t, unexpected center pixel %v", covered, p))
		}
	}
	checkCounts := func(covered bool) {
		stats := view.GeometryStats().Static
		want := 0
		if covered {
			want = len(models)
		}
		fmt.Printf("Current depth covered=%t, static %+v\n", covered, stats)
		if stats.Placements != len(models) || stats.Visible != len(models)-want || stats.Occluded != want ||
			stats.IndirectDraws == 0 || stats.DirectDraws != 0 {
			panic("current-depth visibility mismatch")
		}
	}
	// A synchronous screenshot on the next update sees the first frame
	// after each move. Statistics arrive later through a fenced slot.
	var coveredTotals rendering.OcclusionTotals
	host.RunAfterFrames(24, func() {
		checkPixel(true)
		checkCounts(true)
		coveredTotals = view.OcclusionTotals()
		// Keep the occluder in view so both phases continue to run.
		sphere.Transform.SetPosition(matrix.Vec3{1.75, 0, 2})
		host.RunNextFrame(func() { checkPixel(false) })
	})
	// Leave the field exposed long enough to enter cooldown and reprobe.
	// Restore the occluder during a bypass, then allow fenced feedback to
	// re-enable culling. Every intermediate frame must still draw correctly.
	restore, finish := 36, 48
	if adaptive {
		restore, finish = 108, 180
	}
	if os.Getenv("KAIJU_HIZ_MEASURE") == "1" {
		// Sample a settled, exposed field for both policies. Keep screenshots
		// and the occluder's transitions outside the measurement window.
		measureExposedField(host, view, adaptive)
		restore, finish = 480, 552
	}
	var exposedTotals rendering.OcclusionTotals
	host.RunAfterFrames(restore, func() {
		checkCounts(false)
		exposedTotals = view.OcclusionTotals()
		if adaptive {
			d := exposedTotals.Since(coveredTotals)
			fmt.Printf("Exposed field decisions %+v\n", d)
			if d.DepthBypasses <= d.DepthSplits || d.DepthProbes == 0 {
				panic("adaptive depth did not bypass and reprobe the exposed field")
			}
		}
		sphere.Transform.SetPosition(front)
		host.RunNextFrame(func() { checkPixel(true) })
	})
	host.RunAfterFrames(finish, func() {
		checkCounts(true)
		if adaptive {
			d := view.OcclusionTotals().Since(exposedTotals)
			fmt.Printf("Covered field decisions %+v\n", d)
			if d.DepthProbes == 0 || d.DepthSplits <= d.DepthProbes {
				panic("adaptive depth did not resume after the occluder returned")
			}
		}
		red.Destroy()
		green.Destroy()
		os.Exit(0)
	})
}

func measureExposedField(host *engine.Host, view *rendering.RenderView, adaptive bool) {
	const warmup, frames = 96, 360
	host.SetFrameRateLimit(0)
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	var timings [frames]rendering.GPUFrameTiming
	var before, after runtime.MemStats
	var start rendering.OcclusionTotals
	profile := os.Getenv("KAIJU_HIZ_PROFILE") == "1"
	if profile {
		runtime.MemProfileRate = 1
	}
	frame := -warmup
	host.AddAnimationUpdate(func(float64) {
		frame++
		if frame < 0 || frame > frames {
			return
		}
		if frame == 0 {
			if profile {
				writeJungleHeap(jungleOutput("."), "exposed-before")
			}
			readSettledMemStats(host, &before)
			start = view.OcclusionTotals()
			return
		}
		timings[frame-1] = device.GPUTiming()
		if frame != frames {
			return
		}
		readSettledMemStats(host, &after)
		if profile {
			fmt.Printf("Exposed profile mallocs=%d bytes=%d\n", after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc)
			writeJungleHeap(jungleOutput("."), "exposed-after")
			os.Exit(0)
		}
		d := view.OcclusionTotals().Since(start)
		gpu := summarizeGPU(timings[8 : frames-8])
		fmt.Printf("Exposed field adaptive=%t decisions=%+v samples=%d medianMS=%g passes=%v mallocs=%d bytes=%d\n",
			adaptive, d, gpu.Samples, gpu.MedianMS, gpu.PassMedianMS, after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc)
		if junglePipelineMode(device) == "enabled" {
			p := gpu.PipelineTotals
			fmt.Printf("Exposed field pipeline totals %+v\n", p)
			// Forced splits always render the field late. An adaptive run
			// also exercises the unsplit path between probes.
			if p == nil || p.Dropped != 0 || p.Samples != gpu.Samples ||
				p.EarlySolid.Fragment == 0 || p.LateMasked.Fragment == 0 ||
				(p.EarlyMasked.Fragment > 0) != adaptive {
				panic("unexpected exposed-field pipeline statistics")
			}
		}
		if d.DepthSplits+d.DepthBypasses != frames || d.DepthSplits == 0 ||
			adaptive != (d.DepthBypasses > d.DepthSplits && d.DepthProbes != 0) ||
			gpu.Samples == 0 || gpu.PassMedianMS["opaque"] <= 0 || after.Mallocs != before.Mallocs || after.TotalAlloc != before.TotalAlloc {
			panic("invalid exposed-field benchmark")
		}
	})
}
