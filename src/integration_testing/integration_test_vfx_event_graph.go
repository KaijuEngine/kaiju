package integration_testing

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-event-graph"] = vfxEventGraph }

// The two branches of a moving ring rejoin in a secondary layer. Hide
// all ancestors after timing to verify the leaf can render by itself.
func vfxEventGraph(host *engine.Host) {
	source, err := os.ReadFile("docs/examples/vfx/echo-crown.vfx")
	if err != nil {
		panic(err)
	}
	plan, err := vfx.Parse(source)
	if err != nil {
		panic(err)
	}
	fx, err := effects.New(host, plan)
	if err != nil {
		panic(err)
	}
	for i := range plan.Layers() {
		if !fx.GPUEventSchedule(i) {
			panic("expected device-resident event scheduler on " + plan.LayerName(i))
		}
	}
	host.SetFrameRateLimit(0)
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	cam := host.PrimaryCamera()
	cam.SetFOV(53)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 1.6, 3.7}, matrix.Vec3Zero())
	var before, after runtime.MemStats
	var start time.Time
	const frames = 240
	i := -180
	host.AddAnimationUpdate(func(float64) {
		a := matrix.Float(i) * .043
		fx.Step(vfx.Tick, matrix.Vec3{.18 * matrix.Sin(a), 0, .13 * matrix.Cos(a)})
		i++
		switch i {
		case 0:
			readSettledMemStats(host, &before)
			start = time.Now()
		case frames:
			wall := time.Since(start)
			readSettledMemStats(host, &after)
			requireZeroAllocations(&before, &after)
			total := 0
			for layer := range plan.Layers() {
				n, drops := fx.LayerStats(layer)
				if n == 0 || drops > 0 {
					panic(fmt.Sprintf("layer %d live %d dropped %d", layer, n, drops))
				}
				total += n
			}
			if total != plan.Capacity() {
				panic(fmt.Sprintf("expected %d live, got %d", plan.Capacity(), total))
			}
			fmt.Printf("GPU event graph %d live, %d frames, mean wall %v, 0 mallocs, 0 GCs\n", total, frames, wall/frames)
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err = writeScreenshotImage(img, "integration_test_vfx_event_graph.png"); err != nil {
				panic(err)
			}
			for layer := range plan.Layers() - 1 {
				fx.SetLayerVisible(layer, false)
			}
		case frames + 120:
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			hot := 0
			for j := 0; j < len(img.Pix); j += 4 {
				if img.Pix[j] > 100 {
					hot++
				}
			}
			if hot < 1000 {
				panic("missing isolated GPU event descendants")
			}
			fx.Close()
			os.Exit(0)
		}
	})
}
