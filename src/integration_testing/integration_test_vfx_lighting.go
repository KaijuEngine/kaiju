package integration_testing

import (
	"fmt"
	"image"
	"os"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-lighting"] = vfxLighting }

// Freeze one surface and one volume under overlapping local lights. Only
// change lighting quality between captures. Critical layers must recover
// the full-quality reference. Repeat the 50% case on GPU-simulated layers.
func vfxLighting(host *engine.Host) {
	host.SetFrameRateLimit(0)
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3{})
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	view.SetClusteredLighting(true)
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	card := vfx.Layer{Name: "Surface", Capacity: 1, Lifetime: matrix.Vec2{1, 1}, Offset: matrix.Vec3{-.85, 0, 0},
		Emission: vfx.Emission{Bursts: []vfx.Burst{{Count: 1}}},
		Appearance: vfx.Appearance{Shape: "glow", Size: []matrix.Float{1.7}, Color: []string{"#ffffff"},
			Cinematic: vfx.Cinematic{Lighting: "lit", Shadow: .25}}}
	fog := card.Clone("Volume")
	fog.Offset[0] = .85
	fog.Appearance.Shape = "smoke"
	fog.Appearance.Cinematic.Volume = true
	fog.Appearance.Cinematic.Density = 3
	effect := vfx.NewEffect("Lighting probes", card, fog)
	for i := range 12 {
		l := vfx.Light(fmt.Sprintf("Fill %d", i))
		angle := matrix.Float(i) * .55
		l.Offset = matrix.Vec3{matrix.Cos(angle), matrix.Sin(angle) * .7, .8}
		l.Appearance.Color = []string{"#386aff"}
		l.Appearance.Opacity = []matrix.Float{1}
		l.Appearance.Size = []matrix.Float{4}
		l.Appearance.Emission = .55
		if i == 11 {
			l.Offset = matrix.Vec3{-.85, 0, .7}
			l.Appearance.Color = []string{"#ff3808"}
			l.Appearance.Emission = 9
		}
		effect.Add(l)
	}
	requests := [...]struct {
		percent       int
		critical, gpu bool
	}{
		{}, {percent: 75}, {percent: 50}, {percent: 25}, {percent: 25, critical: true},
		{gpu: true}, {percent: 50, gpu: true},
	}
	var reference *image.RGBA
	var run func(int)
	run = func(index int) {
		req := requests[index]
		want := req.percent
		if want == 0 {
			want = 100
		}
		for i := range 2 {
			effect.Layers[i].QualityPriority = ""
			if req.critical {
				effect.Layers[i].QualityPriority = "critical"
				want = 100
			} else if req.gpu {
				// Cross the compute threshold without changing the one-particle burst.
				effect.Layers[i].Capacity = 1 << 14
			}
		}
		plan, err := vfx.Compile(effect)
		if err != nil {
			panic(err)
		}
		fx, err := effects.NewBudgeted(host, plan, effects.Budget{FixedPercent: req.percent})
		if err != nil {
			panic(err)
		}
		fx.Step(vfx.Tick, matrix.Vec3{})
		for i := range 2 {
			density := 100
			if req.gpu {
				density = want
			}
			if fx.LayerLightingPercent(i) != want || fx.LayerQualityPercent(i) != density ||
				req.gpu != (fx.LayerExecution(i) == "analytical") {
				panic("unexpected VFX lighting budget")
			}
		}
		const n = 90
		timings := make([]rendering.GPUFrameTiming, n)
		host.RunAfterFrames(24, func() {
			host.RunOnRenderThread(func(g *rendering.GPUDevice) { g.CaptureGPUTimings(timings) })
		})
		host.RunAfterFrames(24+n+12, func() {
			frame, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if reference == nil {
				fmt.Println("Lighting capture size", frame.Bounds().Size())
			}
			// Procedural smoke uses a random phase. CPU and GPU generators
			// have different sequences, so compare against each backend's
			// own full-quality image.
			if req.percent == 0 {
				reference = frame
			}
			if frame.Bounds() != reference.Bounds() {
				panic("view size changed")
			}
			var signal, delta [2]int64
			for y := range frame.Rect.Dy() {
				for x := range frame.Rect.Dx() {
					col := min(1, 2*x/frame.Rect.Dx())
					off := frame.PixOffset(x, y)
					for j := range 3 {
						a, b := int64(frame.Pix[off+j]), int64(reference.Pix[off+j])
						signal[col] += b
						delta[col] += matrix.Abs(a - b)
					}
				}
			}
			var durations [n]time.Duration
			for i, s := range timings {
				for _, pass := range s.Passes[:s.Count] {
					if pass.Name == "transparent" {
						durations[i] = pass.Duration
					}
				}
			}
			slices.Sort(durations[:])
			if device.GPUTiming().Supported && durations[0] == 0 {
				panic("incomplete VFX lighting timing")
			}
			fmt.Printf("Lighting %d%% critical %v, %s, transparent median %v, RGB error / signal (surface, volume) %.3f %.3f\n",
				want, req.critical, fx.LayerExecution(0), durations[n/2], float64(delta[0])/float64(signal[0]), float64(delta[1])/float64(signal[1]))
			for j := range signal {
				if signal[j] < 100000 || delta[j]*5 > signal[j] || (req.critical && delta[j] > signal[j]/1000) ||
					(want < 100 && delta[j] == 0) {
					panic("adaptive lighting missing or layer lost its lighting")
				}
			}
			fx.Close()
			if index+1 < len(requests) {
				run(index + 1)
				return
			}
			os.Exit(0)
		})
	}
	run(0)
}
