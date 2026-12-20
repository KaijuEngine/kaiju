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

func init() { tests["vfx-parameters"] = vfxParameters }

// Vary controls on two simultaneous leases. Request GPU execution even for
// the small eligible layers, leaving trails and event receivers on the CPU.
func vfxParameters(host *engine.Host) {
	plan, err := vfx.CompilePreset("arcane-charge")
	if err != nil {
		panic(err)
	}
	pool, err := effects.ReserveGPU(host, plan, 2)
	if err != nil {
		panic(err)
	}
	left, ok := pool.Acquire()
	right, ok2 := pool.Acquire()
	if !ok || !ok2 {
		panic("expected two effect leases")
	}
	host.SetFrameRateLimit(0)
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{
		Exposure: 1, Zenith: matrix.Vec3{.014, .021, .043},
		Horizon: matrix.Vec3{.008, .011, .024}, Ground: matrix.Vec3{.004, .006, .012},
	})
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 3.05, 5.75}, matrix.Vec3{0, 1.05, 0})
	var before, after runtime.MemStats
	tick := 0
	host.AddAnimationUpdate(func(float64) {
		phase := matrix.Float(tick%90) / 90
		if !left.SetFloat("charge", .45+.25*phase) || !right.SetFloat("charge", .95+.5*phase) ||
			!left.SetColor("tint", matrix.Color{.1, float32(.28 + .25*phase), 1, 1}) ||
			!right.SetColor("tint", matrix.Color{1, float32(.12 + .14*phase), .035, 1}) ||
			!left.SetVector("drift", matrix.Vec3{-phase, 0, 0}) ||
			!right.SetVector("drift", matrix.Vec3{phase, 0, 0}) {
			panic("failed to update Arcane Charge")
		}
		if tick%90 == 74 && !right.Trigger("release") {
			panic("failed to release Arcane Charge")
		}
		left.Step(vfx.Tick, matrix.Vec3{-1.75, 0, 0})
		right.Step(vfx.Tick, matrix.Vec3{1.75, 0, 0})
		tick++
	})
	host.RunAfterFrames(180, func() { readSettledMemStats(host, &before) })
	host.RunAfterFrames(540, func() {
		readSettledMemStats(host, &after)
		fmt.Printf("VFX parameters 360 rendered frames: %d mallocs, %d bytes, %d GCs\n",
			after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc, after.NumGC-before.NumGC)
		requireZeroAllocations(&before, &after)
		for i := range plan.Layers() {
			a, da := left.LayerStats(i)
			b, db := right.LayerStats(i)
			name := plan.LayerName(i)
			fmt.Printf("%s (%s): %d left, %d right\n", name, left.LayerExecution(i), a, b)
			triggered := name == "Pulse" || name == "Starburst"
			if da+db != 0 || b == 0 || (a == 0) != triggered || name == "Fireflies" && b <= a {
				panic("unexpected live or dropped counts on " + name)
			}
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err = writeScreenshotImage(img, "integration_test_vfx_charge.png"); err != nil {
			panic(err)
		}
		// Compare the actual rendered tints. A shared curve buffer or a stale
		// capture can give both instances the same color despite correct counts.
		blue, red := 0, 0
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				c := img.RGBAAt(x, y)
				if x < img.Rect.Dx()/2 && c.B > 120 && c.R < c.B/2 {
					blue++
				} else if x >= img.Rect.Dx()/2 && c.R > 120 && c.B < c.R/2 {
					red++
				}
			}
		}
		if min(blue, red) < img.Rect.Dx()*img.Rect.Dy()/1000 {
			panic(fmt.Sprintf("expected separate tints, got %d blue and %d red pixels", blue, red))
		}
		pool.Close()
		os.Exit(0)
	})
}
