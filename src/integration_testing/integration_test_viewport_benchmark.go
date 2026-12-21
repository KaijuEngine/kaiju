//go:build debug && editor

package integration_testing

import (
	"fmt"
	"os"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() { tests["viewport-benchmark"] = viewportBenchmark }

// Benchmark the actual editor composite on an empty stage. Keep its material
// and camera path identical for each pair. Quad uses four offscreen outputs
// and disables the swapchain view so it never contributes a fifth combine.
func viewportBenchmark(host *engine.Host) {
	const warmup, samples = 48, 120
	base, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		panic(err)
	}
	host.Drawings.RequireWorldPass(base)
	composite, err := host.MaterialCache().Material("viewport_" + assets.MaterialDefinitionCombine)
	if err != nil {
		panic(err)
	}
	device := host.Window.GpuInstance.PrimaryDevice()
	stop := device.ObserveGPUTiming()
	extent := device.LogicalDevice.SwapChain.Extent
	width, height := int(extent.Width()), int(extent.Height())
	camera := host.PrimaryCamera().(*cameras.StandardCamera)
	camera.SetProperties(60, .05, 1000, float32(width), float32(height))
	single, _ := host.RenderViews.Default()
	single.SetCamera(camera)
	single.SetLayerMask(rendering.RenderLayerWorld)
	single.SetTemporalAA(false)
	var quad [4]*rendering.RenderView
	for i := range quad {
		name := fmt.Sprintf("viewport-benchmark-%d", i)
		target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{
			Name: name, Width: width / 2, Height: height / 2, Depth: true,
		})
		if err != nil {
			panic(err)
		}
		// Share the primary snapshot. Every pane traces precisely the same
		// subpixel motion regardless of wall-clock time or presentation rate.
		o := single.Options()
		o.Name, o.Target = name, target
		quad[i], err = host.RenderViews.Create(o)
		if err != nil {
			panic(err)
		}
		quad[i].SetEnabled(false)
	}
	runs := [...]struct {
		views int
		grid  bool
	}{{1, false}, {1, true}, {4, false}, {4, true}}
	timings := make([]rendering.GPUFrameTiming, samples)
	run, frame := 0, -warmup
	var off [2]time.Duration
	host.Updater.AddUpdate(func(float64) {
		r := runs[run]
		if frame == -warmup {
			d := rendering.DefaultViewportDisplay()
			d.Grid.Visible = r.grid
			single.SetEnabled(r.views == 1)
			for _, v := range quad {
				v.SetEnabled(r.views == 4)
			}
			for _, v := range host.RenderViews.Views() {
				if v.Enabled() {
					if err := v.SetViewportDisplay(d, rendering.GridXZ, 1); err != nil {
						panic(err)
					}
				}
			}
		}
		if frame < samples {
			if frame == 0 {
				host.RunOnRenderThread(func(g *rendering.GPUDevice) {
					if !g.GPUTiming().Supported {
						panic("viewport-benchmark requires GPU timestamp queries")
					}
					g.CaptureGPUTimings(timings)
				})
			}
			angle := matrix.Deg2Rad(360 * matrix.Float(frame) / samples)
			camera.SetPositionAndLookAt(matrix.Vec3{11 * matrix.Sin(angle), 6 + 3*matrix.Cos(angle), 11 * matrix.Cos(angle)}, matrix.Vec3Zero())
			frame++
			return
		}
		// Drain delayed timestamp results before inspecting their output.
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		if timings[samples-1].Sequence == 0 {
			if frame > samples+32 {
				panic("viewport-benchmark GPU queries did not retire")
			}
			frame++
			return
		}
		var sums [samples]time.Duration
		for i := range timings {
			s := &timings[i]
			n := 0
			for _, pass := range s.Passes[:s.Count] {
				switch pass.Name {
				case "combine", "combine_distortion":
					sums[i] += pass.Duration
					n++
				}
			}
			if n != r.views || s.Dropped != 0 || s.Sequence == 0 || sums[i] <= 0 {
				panic(fmt.Sprintf("viewport-benchmark invalid frame %d, expected %d combines, got %+v", i, r.views, s.Passes[:s.Count]))
			}
		}
		// Vulkan combines at the shared attachment size before blitting.
		// D3D12 draws the combine directly into each output.
		outW, outH := width, height
		if r.views == 4 {
			outW, outH = quad[0].Target().Size()
		}
		combineW, combineH := outW, outH
		if device.Backend() == rendering.BackendD3D12 {
			if device.LogicalDevice.SwapChain.Extent != extent || (r.views == 4 && (outW != width/2 || outH != height/2)) {
				panic("viewport-benchmark D3D12 output size changed during measurement")
			}
		} else {
			attachment := composite.RenderPass().SelectOutputAttachment(device)
			if attachment == nil || attachment.Width != width || attachment.Height != height {
				panic("viewport-benchmark combine extent changed during measurement")
			}
			combineW, combineH = attachment.Width, attachment.Height
		}
		slices.Sort(sums[:])
		p50, p95 := sums[samples/2-1], sums[samples*95/100-1]
		fmt.Printf("viewport-benchmark views=%d output=%dx%d combinePerView=%dx%d grid=%t samples=%d GPU sum(combine) p50=%v p95=%v\n",
			r.views, outW, outH, combineW, combineH, r.grid, samples, p50, p95)
		if r.grid {
			fmt.Printf("viewport-benchmark views=%d grid on - off GPU sum(combine) delta p50=%v p95=%v\n", r.views, p50-off[0], p95-off[1])
		} else {
			off = [2]time.Duration{p50, p95}
		}
		run++
		if run == len(runs) {
			stop()
			os.Exit(0)
		}
		frame = -warmup
	})
}
