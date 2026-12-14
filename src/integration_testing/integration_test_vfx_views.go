package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-views"] = vfxViews }

// Two births in one GPU stream are separated by more than a camera width.
// Their ages make the old birth blue and the new birth red. Check both
// views, then share a frustum and finally retire the first submitting view.
func vfxViews(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	const name = "vfx-views"
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	sky := rendering.SkyEnvironment{Exposure: 1}
	main, _ := host.RenderViews.Default()
	main.SetSkyEnvironment(sky)
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3{})
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{Name: name, Width: 320, Height: 180, Depth: true})
	must(err)
	camera := cameras.NewStandardCamera(320, 180, 320, 180, matrix.Vec3{12, 0, 3})
	camera.SetLookAt(matrix.Vec3{12, 0, 0})
	inset, err := host.RenderViews.Create(rendering.RenderViewOptions{
		Name: name, Target: target, Camera: camera, LayerMask: rendering.RenderLayerWorld, Clear: true, Sky: sky,
	})
	must(err)
	layer := vfx.Layer{
		Name: "Pair", Capacity: 2, Lifetime: matrix.Vec2{1, 1},
		Emission: vfx.Emission{Bursts: []vfx.Burst{{Count: 1}, {Time: .5, Count: 1}}},
		// The old sprite follows a constant spline twelve units to the
		// left of the emitter. Its final position depends on the GPU table.
		Motion: []vfx.Motion{{Type: "spline", Strength: 1, Points: []matrix.Vec3{{-12, 0, 0}, {-12, 0, 0}}}},
		Appearance: vfx.Appearance{Shape: "glow", Blend: "additive", Size: []matrix.Float{1},
			Color: []string{"#ff0000", "#0000ff", "#0000ff"}, Emission: 3},
	}
	plan, err := vfx.Compile(vfx.NewEffect("Two cameras", layer))
	must(err)
	pool, err := effects.ReserveGPU(host, plan, 1)
	must(err)
	play, ok := pool.Acquire()
	if !ok || !play.GPULayer(0) {
		panic("vfx-views requires GPU playback")
	}
	for range 30 {
		play.Step(vfx.Tick, matrix.Vec3{})
	}
	play.Step(vfx.Tick, matrix.Vec3{12, 0, 0})
	var manager ui.Manager
	manager.Init(host)
	var preview *ui.UI
	host.RunAfterFrames(2, func() {
		tex, err := target.Texture(rendering.RenderTargetOutputColor)
		must(err)
		preview = createRenderViewModeImage(&manager, tex, matrix.Vec4{16, 16, 336, 196})
	})
	check := func(passes int, red bool) {
		img, err := captureScreenshotImage(host)
		must(err)
		sample := func(area image.Rectangle, wantRed bool) {
			mid := area.Min.Add(area.Max).Div(2)
			pixel := img.RGBAAt(mid.X, mid.Y)
			if wantRed && (pixel.R < 128 || pixel.B > 64) || !wantRed && (pixel.B < 128 || pixel.R > 64) {
				panic(fmt.Sprintf("unexpected VFX view color at %v: %v, want red=%v", mid, pixel, wantRed))
			}
		}
		sample(img.Bounds(), false)
		if preview != nil {
			sample(elementBoundsRectangle(host, img.Bounds(), preview), red)
		}
		timing := device.GPUTiming()
		if timing.Supported {
			n := 0
			for _, p := range timing.Passes[:timing.Count] {
				if p.Name == "vfx_compute" {
					n++
				}
			}
			if n != passes {
				panic(fmt.Sprintf("vfx-views recorded %d compute passes, expected %d", n, passes))
			}
		}
	}
	host.RunAfterFrames(14, func() {
		check(2, true)
		inset.SetCamera(host.PrimaryCamera())
	})
	host.RunAfterFrames(26, func() {
		check(1, false)
		preview.Hide()
		preview = nil
		must(host.RenderViews.Destroy(name))
	})
	host.RunAfterFrames(38, func() {
		check(1, false)
		pool.Close()
		os.Exit(0)
	})
}
