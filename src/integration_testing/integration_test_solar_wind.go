package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["solar-wind"] = solarWind }

// Exercise automatic routing, including several layers sharing a material
// and mesh, while the camera views both the disk and polar jets.
func solarWind(host *engine.Host) {
	data, err := os.ReadFile("docs/examples/vfx/solar-wind.vfx")
	if err != nil {
		panic(err)
	}
	plan, err := vfx.Parse(data)
	if err != nil {
		panic(err)
	}
	field, err := effects.New(host, plan)
	if err != nil {
		panic(err)
	}
	cam := host.PrimaryCamera()
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1, Horizon: matrix.Vec3{.002, .003, .014}})
	cam.SetFOV(43)
	cam.SetPositionAndLookAt(matrix.Vec3{1.8, 2.1, 4.9}, matrix.Vec3Zero())
	for range 180 {
		field.Step(vfx.Tick, matrix.Vec3Zero())
	}
	for i := range plan.Layers() {
		n, d := field.LayerStats(i)
		fmt.Printf("%s %s %d live %d dropped\n", plan.LayerName(i), field.LayerExecution(i), n, d)
		if n != plan.LayerCapacity(i) || d != 0 {
			panic("unexpected solar wind population")
		}
	}
	host.RunAfterFrames(8, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		// Check both the warm disk and blue jets away from the CPU core.
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		warm, blue := 0, 0
		for y := range h {
			for x := range w {
				p := img.RGBAAt(x, y)
				if matrix.Abs(x-w/2) > h/4 && p.R > 110 && p.R > p.B {
					warm++
				}
				if matrix.Abs(y-h/2) > h/5 && p.B > 100 && p.B > p.R {
					blue++
				}
			}
		}
		if warm < h || blue < h/4 {
			panic(fmt.Sprintf("missing disk or jets: %d warm, %d blue", warm, blue))
		}
		path := os.Getenv("KAIJU_SOLAR_IMAGE")
		if path == "" {
			path = "solar-wind.png"
		}
		if err := writeScreenshotImage(img, path); err != nil {
			panic(err)
		}
		finish := func() { field.Close(); os.Exit(0) }
		video := os.Getenv("KAIJU_SOLAR_VIDEO")
		if video == "" {
			finish()
			return
		}
		rec, err := startVideoRecording(host, videoRecordingOptions{OutputPath: video, FPS: 60})
		if err != nil {
			panic(err)
		}
		frame := 0
		host.AddAnimationUpdate(func(float64) {
			if frame == 360 {
				if err := host.WaitForRenderThread(); err != nil {
					panic(err)
				}
				if err := rec.Stop(); err != nil {
					panic(err)
				}
				finish()
				return
			}
			a := matrix.Float(frame) * 6.28318530718 / 360
			angle := .352 + .62*matrix.Sin(a)
			cam.SetPositionAndLookAt(matrix.Vec3{5.22 * matrix.Sin(angle), 2.1 - .98*matrix.Sin(a), 5.22 * matrix.Cos(angle)}, matrix.Vec3Zero())
			field.Step(vfx.Tick, matrix.Vec3Zero())
			frame++
		})
	})
}
