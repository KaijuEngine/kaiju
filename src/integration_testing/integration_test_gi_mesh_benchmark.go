//go:build debug && editor && !F64

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/integration_testing/gilab/meshgi"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering"
)

// ABBA order, same camera path in every block. GPU timestamps bracket the
// renderer. The CPU interval includes presentation and the last interval
// also includes the final queue drain. Readback happens outside all blocks.
func meshBenchmark(host *engine.Host, dir string, advance meshAdvance, scene *meshgi.Scene, solver *meshgi.Solver, camera meshgi.Camera, cfg meshgi.Config) {
	const warmup, n = 32, 96
	order := [...]int{0, 1, 1, 0}
	meshMust(os.MkdirAll(dir, 0755))
	host.SetFrameRateLimit(0)
	dev := host.Window.GpuInstance.PrimaryDevice()
	extent := dev.LogicalDevice.SwapChain.Extent
	dev.SetGPUTimingEnabled(true)
	drain := func() {
		host.RunOnRenderThread(func(d *rendering.GPUDevice) { d.LogicalDevice.WaitIdle() })
		meshMust(host.WaitForRenderThread())
	}
	var clock chrono.HighResolutionTimer
	var prev time.Duration
	var intervals [n]time.Duration
	var frames [n]meshFrame
	var gpu []rendering.GPUFrameTiming
	var captures [3]*image.RGBA
	var csv bytes.Buffer
	fmt.Fprintln(&csv, "block,gi,frame,width,height,frame_ms,gpu_ms,solve_ms,pack_ms,submit_ms,upload_bytes,samples,pack_drops,clipped_channels,resident,fresh,replayed,discovery,direct,persistent,energy,light_discovery,differential,transfer_regions,changed_sources,transfer_edges,corrected,rebuilt,selective,retained_links,invalidated_links,pruned,scanned_links,affected_jobs,indexed,ray_checks,ray_slots,camera_checks,index_bytes,index_fallbacks")
	block, i := 0, -warmup
	host.Updater.AddUpdate(func(float64) {
		if dev.LogicalDevice.SwapChain.Extent != extent {
			panic("window resized during benchmark")
		}
		if block == len(order) {
			// Settle at the same pose, then freeze identical samples for all
			// comparisons. Leave several presents between mode transitions.
			modes := [...]int{0, 1, 2}
			names := [...]string{"direct", "combined", "indirect"}
			if i < 0 {
				advance(0, 1, true)
				i++
				return
			}
			if i > 0 && i%6 == 0 {
				drain()
				img, err := captureScreenshotImage(host)
				meshMust(err)
				captures[i/6-1] = img
				meshMust(writeScreenshotImage(img, filepath.Join(dir, names[i/6-1]+".png")))
				if i == 6*len(modes) {
					meshVerify(camera, scene, solver, captures)
					meshMust(os.WriteFile(filepath.Join(dir, "frames.csv"), csv.Bytes(), 0644))
					fmt.Printf("GI mesh captures saved to %s\n", dir)
					os.Exit(0)
				}
			}
			advance(0, modes[i/6], false)
			i++
			return
		}
		mode := order[block]
		if i == 0 {
			drain()
			gpu = make([]rendering.GPUFrameTiming, n)
			host.RunOnRenderThread(func(d *rendering.GPUDevice) {
				if !d.GPUTiming().Supported {
					panic("GPU timestamps unavailable")
				}
				d.CaptureGPUTimings(gpu)
			})
			prev = 0
			clock.Start()
		} else if i > 0 && i <= n {
			if i == n {
				drain()
			}
			now := clock.Elapsed()
			intervals[i-1], prev = now-prev, now
		}
		if i < n {
			f := advance(matrix.Float(i)*(6.2831853/n), mode, mode != 0)
			if i >= 0 {
				frames[i] = f
			}
			i++
			return
		}
		meshMust(host.WaitForRenderThread())
		if gpu[n-1].Sequence == 0 {
			if i >= n+32 {
				panic("GPU queries failed to retire")
			}
			i++
			return
		}
		var gpuTotal time.Duration
		for j, f := range frames {
			g := &gpu[j]
			if g.Duration <= 0 || g.Dropped != 0 || g.Sequence == 0 || (j > 0 && g.Sequence != gpu[j-1].Sequence+1) {
				panic("invalid GPU timestamps")
			}
			gpuTotal += g.Duration
			s := f.stats
			fmt.Fprintf(&csv, "%d,%d,%d,%d,%d,%.6f,%.6f,%.6f,%.6f,%.6f,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%t,%d,%t,%d,%d,%d,%d,%d,%t,%d,%d,%d,%d,%d,%t,%d,%d,%d,%d,%d\n",
				block, mode, j, extent.Width(), extent.Height(), float64(intervals[j])/1e6, float64(g.Duration)/1e6, float64(f.solve)/1e6, float64(f.pack)/1e6, float64(f.upload)/1e6,
				f.bytes, f.samples, f.dropped, f.clipped, s.Resident, s.Fresh, s.Replayed, s.Discovery, s.Direct, cfg.Persistent, cfg.Energy, s.LightDiscovery, cfg.Differential,
				s.TransferRegions, s.ChangedSources, s.TransferEdges, s.Corrected, s.Rebuilt,
				cfg.Selective, s.RetainedLinks, s.InvalidatedLinks, s.Pruned, s.ScannedLinks, s.AffectedJobs,
				cfg.Indexed, s.RayChecks, s.RaySlots, s.CameraChecks, s.IndexBytes, s.IndexFallbacks)
		}
		fmt.Printf("GI mesh block=%d api=%s gi=%d size=%dx%d mean_ms=%.4f gpu_ms=%.4f\n", block, dev.Backend(), mode, extent.Width(), extent.Height(), float64(prev)/n/1e6, float64(gpuTotal)/n/1e6)
		block++
		i = -warmup
	})
}

// A sparse pixel-center cross-check exercises the real Vulkan readback,
// including the table upload, interpolation, shader and display mapping.
// Quantized samples, rasterized silhouettes and ray hits need not agree
// exactly. Report the actual errors rather than comparing image hashes.
func meshVerify(cam meshgi.Camera, scene *meshgi.Scene, solver *meshgi.Solver, captures [3]*image.RGBA) {
	direct, combined, indirect := captures[0], captures[1], captures[2]
	changed := 0
	for i := 0; i < len(direct.Pix); i += 4 {
		if combined.Pix[i] > direct.Pix[i] || combined.Pix[i+1] > direct.Pix[i+1] || combined.Pix[i+2] > direct.Pix[i+2] {
			changed++
		}
	}
	hits, errSum, outliers := 0, 0, 0
	covered, cpuLit, gpuLit, lost, extra := 0, 0, 0, 0, 0
	var cpuLuma, gpuLuma float64
	luma := [...]float64{.2126, .7152, .0722}
	forward := cam.Target.Subtract(cam.Eye).Normal()
	right := forward.Cross(cam.Up).Normal()
	up := right.Cross(forward)
	width, height := matrix.Float(indirect.Rect.Dx()), matrix.Float(indirect.Rect.Dy())
	pixel := 2 * matrix.Tan(matrix.Deg2Rad(cam.FovY)*.5) / height
	for y := 4; y < indirect.Rect.Dy(); y += 8 {
		for x := 4; x < indirect.Rect.Dx(); x += 8 {
			ray := forward.Add(right.Scale((matrix.Float(x) + .5 - width*.5) * pixel)).Add(up.Scale((height*.5 - matrix.Float(y) - .5) * pixel))
			hit, ok := scene.Trace(cam.Eye, ray, matrix.FloatMax)
			if !ok {
				continue
			}
			hits++
			offset := indirect.PixOffset(x, y)
			v, ok := solver.Lookup(hit)
			if ok {
				covered++
			}
			var expected, actual byte
			for j, c := range v {
				// Compare luminance after tone mapping, before gamma.
				// Inverting the tone curve at byte 255 is undefined.
				tone := 2 * c / (1 + 2*c)
				cpuLuma += luma[j] * float64(tone)
				gpuLuma += luma[j] * float64(matrix.Pow(matrix.Float(indirect.Pix[offset+j])/255, 2.2))
				want := meshByte(matrix.Pow(tone, 1/2.2))
				expected = max(expected, want)
				actual = max(actual, indirect.Pix[offset+j])
				delta := int(want) - int(indirect.Pix[offset+j])
				errSum += max(delta, -delta)
				if max(delta, -delta) > 8 {
					outliers++
				}
			}
			// Count visibly lit samples separately from covered dark ones.
			// The same threshold on both sides discounts quantization noise.
			if expected > 8 {
				cpuLit++
				if actual <= 8 {
					lost++
				}
			}
			if actual > 8 {
				gpuLit++
				if expected <= 8 {
					extra++
				}
			}
		}
	}
	mae := float64(errSum) / float64(max(1, 3*hits))
	fmt.Printf("GI mesh changed_pixels=%d sampled_hits=%d cpu_gpu_mae_8bit=%.4f channels_over_8=%d\n", changed, hits, mae, outliers)
	fmt.Printf("GI mesh cpu_covered=%d cpu_lit=%d gpu_lit=%d cpu_only_lit=%d gpu_only_lit=%d cpu_tone_luma=%.8f gpu_tone_luma=%.8f\n",
		covered, cpuLit, gpuLit, lost, extra, cpuLuma/float64(max(1, hits)), gpuLuma/float64(max(1, hits)))
	if hits == 0 || changed == 0 || mae > 8 {
		panic("mesh GI readback diverged from CPU lookup")
	}
}
