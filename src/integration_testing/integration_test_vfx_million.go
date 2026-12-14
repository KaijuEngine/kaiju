package integration_testing

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-million"] = vfxMillion }

// A steady million tiny additive sparks with one second of continuous
// turnover. Keep the entire ball inside the frustum at the test aspect.
// Collect actual Vulkan pass timestamps independently of wall time.
func vfxMillion(host *engine.Host) {
	const warmup, frames = 120, 240
	plan, err := vfx.Compile(vfx.Effect{Version: vfx.Version, Name: "Million sparks", Layers: []vfx.Layer{{
		Name: "Field", Capacity: 1_000_000, Rate: 1_000_000, Lifetime: matrix.Vec2{1, 1},
		Radius: 1.3, Emission: vfx.Emission{Shape: "ball"}, Spread: matrix.Vec3{.13, .13, .13},
		Appearance: vfx.Appearance{Shape: "spark", Blend: "additive", Size: []matrix.Float{.006}, Aspect: 2,
			Color: []string{"#602bf0", "#26a6ff"}, Opacity: []matrix.Float{.18}},
	}}})
	if err != nil {
		panic(err)
	}
	field, err := effects.New(host, plan)
	if err != nil {
		panic(err)
	}
	host.SetFrameRateLimit(0)
	cam := host.PrimaryCamera()
	cam.SetFOV(55)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	samples := make([]rendering.GPUFrameTiming, frames)
	var before, after runtime.MemStats
	var start time.Time
	var wall time.Duration
	i := -warmup
	host.AddAnimationUpdate(func(float64) {
		field.Step(vfx.Tick, matrix.Vec3Zero())
		i++
		if i == 0 {
			host.RunOnRenderThread(func(g *rendering.GPUDevice) { g.CaptureGPUTimings(samples) })
			readSettledMemStats(host, &before)
			start = time.Now()
		}
		if i == frames {
			wall = time.Since(start)
			readSettledMemStats(host, &after)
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
		fmt.Printf("VFX million: %s %dx%d, %d frames, mean wall %v, %d mallocs, %d bytes, %d GCs\n", device.PhysicalDevice.Properties.DeviceName, size.X(), size.Y(), frames, wall/frames, after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc, after.NumGC-before.NumGC)
		if device.GPUTiming().Supported {
			var times [frames]time.Duration
			for j, s := range samples {
				for _, p := range s.Passes[:s.Count] {
					if p.Name == "vfx_additive" {
						times[j] = p.Duration
					}
				}
				if s.Sequence == 0 || times[j] == 0 {
					panic("missing VFX GPU sample")
				}
			}
			slices.Sort(times[:])
			fmt.Printf("VFX additive GPU median %v p95 %v\n", times[frames/2], times[frames*95/100])
		}
		field.Close()
		os.Exit(0)
	})
}
