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

func init() { tests["vfx-procedural"] = vfxProcedural }

// Exercise ribbons, mesh sampling, noise and timed curves together. Keep
// image readback and the optional video encoder outside the measured frames.
func vfxProcedural(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	plan, err := vfx.CompilePreset("silkwing")
	must(err)
	fx, err := effects.New(host, plan)
	must(err)
	host.SetFrameRateLimit(0)
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{
		Exposure: 1, Zenith: matrix.Vec3{.015, .02, .08},
		Horizon: matrix.Vec3{.003, .005, .018}, Ground: matrix.Vec3{.018, .003, .028},
	})
	cam := host.PrimaryCamera()
	cam.SetFOV(43)
	aim := matrix.Vec3{0, 1.28, 0}
	eye := matrix.Vec3{0, 1.28, 4}
	cam.SetPositionAndLookAt(eye, aim)
	var before, after runtime.MemStats
	host.AddAnimationUpdate(func(float64) { fx.Step(vfx.Tick, matrix.Vec3{}) })
	host.RunAfterFrames(180, func() { readSettledMemStats(host, &before) })
	host.RunAfterFrames(540, func() {
		readSettledMemStats(host, &after)
		requireZeroAllocations(&before, &after)
		total := 0
		for i := range plan.Layers() {
			n, dropped := fx.LayerStats(i)
			if n == 0 || dropped != 0 {
				panic(fmt.Sprintf("%s live %d dropped %d", plan.LayerName(i), n, dropped))
			}
			total += n
		}
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, "integration_test_vfx_silkwing.png"))
		var wings [2]int
		w, h := img.Rect.Dx(), img.Rect.Dy()
		for y := range h {
			for x := range w {
				if x > w*2/5 && x < w*3/5 {
					continue
				}
				c := img.RGBAAt(x, y)
				if c.B > 150 && c.G > 95 {
					wings[2*x/w]++
				}
			}
		}
		fmt.Printf("Silkwing 360 rendered frames, %d live, 0 allocations, 0 GCs, wing pixels %v\n", total, wings)
		if min(wings[0], wings[1]) < w*h/1000 {
			panic("missing wing geometry")
		}
		if path := os.Getenv("KAIJU_SILKWING_VIDEO"); path != "" {
			rec, err := startVideoRecording(host, videoRecordingOptions{OutputPath: path, FPS: 60})
			must(err)
			fx.Restart()
			frame := 0
			host.AddAnimationUpdate(func(float64) {
				t := matrix.Float(frame) / 300
				angle := matrix.Sin(6.2831853 * t)
				cam.SetPositionAndLookAt(eye.Add(matrix.Vec3{.65 * angle, .16 * angle, -.25 * matrix.Sin(3.14159265*t)}), aim)
				frame++
				// This callback runs before drawing the next frame.
				if frame > 300 {
					must(host.WaitForRenderThread())
					must(rec.Stop())
					fx.Close()
					os.Exit(0)
				}
			})
			return
		}
		fx.Close()
		os.Exit(0)
	})
}
