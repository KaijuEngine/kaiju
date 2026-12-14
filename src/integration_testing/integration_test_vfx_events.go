package integration_testing

import (
	"fmt"
	"os"
	"runtime"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-events"] = vfxEvents }

// Measure the complete rendered impact chain. Capture only after the
// measurement so neither readback nor PNG encoding can affect it.
func vfxEvents(host *engine.Host) {
	plan, err := vfx.CompilePreset("silver-rain")
	if err != nil {
		panic(err)
	}
	rain, err := effects.New(host, plan)
	if err != nil {
		panic(err)
	}
	host.SetFrameRateLimit(0)
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{
		Exposure: 1, Zenith: matrix.Vec3{.014, .021, .043},
		Horizon: matrix.Vec3{.008, .011, .024}, Ground: matrix.Vec3{.004, .006, .012},
	})
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{.6, 2.45, 4.95}, matrix.Vec3{0, 1, 0})
	var before, after runtime.MemStats
	host.AddAnimationUpdate(func(float64) { rain.Step(vfx.Tick, matrix.Vec3{}) })
	host.RunAfterFrames(180, func() { readSettledMemStats(host, &before) })
	host.RunAfterFrames(540, func() {
		readSettledMemStats(host, &after)
		total := 0
		for i := range plan.Layers() {
			live, dropped := rain.LayerStats(i)
			if live == 0 || dropped != 0 {
				panic(fmt.Sprintf("%s: live %d dropped %d", plan.LayerName(i), live, dropped))
			}
			total += live
		}
		fmt.Printf("VFX events 360 rendered frames: %d live, %d mallocs, %d bytes, %d GCs\n",
			total, after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc, after.NumGC-before.NumGC)
		requireZeroAllocations(&before, &after)
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err = writeScreenshotImage(img, "integration_test_vfx_rain.png"); err != nil {
			panic(err)
		}
		if path := os.Getenv("KAIJU_VFX_RAIN_VIDEO"); path != "" {
			rec, err := startVideoRecording(host, videoRecordingOptions{OutputPath: path, FPS: 60})
			if err != nil {
				panic(err)
			}
			// Show the first wave of contacts, then shift the impact points
			// by changing the wind while the same fixed step keeps running.
			rain.Restart()
			host.RunAfterFrames(120, func() { rain.SetWind(plan.Wind().Negative()) })
			host.RunAfterFrames(225, func() { rain.SetWind(plan.Wind()) })
			host.RunAfterFrames(300, func() {
				if err := host.WaitForRenderThread(); err != nil {
					panic(err)
				}
				if err := rec.Stop(); err != nil {
					panic(err)
				}
				rain.Close()
				os.Exit(0)
			})
			return
		}
		rain.Close()
		os.Exit(0)
	})
}
