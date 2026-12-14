package integration_testing

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() {
	tests["vfx-pool-alloc"] = func(host *engine.Host) { vfxPoolAlloc(host, false) }
	tests["vfx-spatial-alloc"] = func(host *engine.Host) { vfxPoolAlloc(host, true) }
}

// Complement the single large GPU stream test with many small effects sharing
// one plan. Keep the full grid in view and check rendered coverage after timing.
func vfxPoolAlloc(host *engine.Host, moving bool) {
	const columns, rows = 40, 25
	const warmup, frames = 180, 240
	var plan *vfx.Plan
	var err error
	name := "campfires"
	if moving {
		name = "moving comets"
		source, readErr := os.ReadFile("docs/examples/vfx/comet-trail.vfx")
		if readErr != nil {
			panic(readErr)
		}
		plan, err = vfx.Parse(source)
	} else {
		plan, err = vfx.Campfire()
	}
	if err != nil {
		panic(err)
	}
	pool, err := effects.Reserve(host, plan, columns*rows)
	if err != nil {
		panic(err)
	}
	players := make([]effects.Playback, columns*rows)
	for i := range players {
		// Vary each instance while keeping successive launches comparable.
		player, ok := pool.AcquireSeeded(uint64(i + 1))
		if !ok {
			panic("could not acquire all reserved effects")
		}
		players[i] = player
	}
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	cam := host.PrimaryCamera()
	cam.SetFOV(55)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 44, 58}, matrix.Vec3Zero())
	host.SetFrameRateLimit(0)
	var start time.Time
	var before, after runtime.MemStats
	frame := -warmup
	host.AddAnimationUpdate(func(float64) {
		for i := range players {
			x, z := 2*(i%columns)-(columns-1), 2*(i/columns)-(rows-1)
			pos := matrix.Vec3{matrix.Float(x), 0, matrix.Float(z)}
			if moving {
				angle := matrix.Float((frame+warmup+i)%240) * (2 * math.Pi / 240)
				pose := matrix.Mat4Identity()
				pose.Rotate(matrix.Vec3{0, 0, matrix.Float(frame + i)})
				pose.SetTranslation(pos.Add(matrix.Vec3{matrix.Sin(angle), 0, -matrix.Cos(angle)}))
				players[i].StepTransform(vfx.Tick, pose)
			} else {
				players[i].Step(vfx.Tick, pos)
			}
		}
		frame++
		if frame == 0 {
			readSettledMemStats(host, &before)
			start = time.Now()
		}
		if frame != frames {
			return
		}
		wall := time.Since(start)
		readSettledMemStats(host, &after)
		live := 0
		for i := range players {
			active := 0
			for j := range plan.Layers() {
				n, dropped := players[i].LayerStats(j)
				if dropped != 0 || moving && n == 0 {
					panic(fmt.Sprintf("%s %d, layer %d: %d live, %d dropped births", name, i, j, n, dropped))
				}
				active += n
			}
			if active == 0 {
				panic(fmt.Sprintf("%s %d is empty", name, i))
			}
			live += active
		}
		fmt.Printf("%d pooled %s, %d live, %d frames, mean wall %v, %d mallocs, %d bytes, %d GCs\n",
			len(players), name, live, frames, wall/frames, after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc, after.NumGC-before.NumGC)
		requireZeroAllocations(&before, &after)
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		hot := 0
		for i := 0; i < len(img.Pix); i += 4 {
			if moving && img.Pix[i+2] > 180 && img.Pix[i+1] > 115 || !moving && img.Pix[i] > 230 && img.Pix[i+1] > 115 {
				hot++
			}
		}
		if hot < img.Bounds().Dx()*img.Bounds().Dy()/100 {
			panic(fmt.Sprintf("missing %s grid (%d bright pixels)", name, hot))
		}
		pool.Close()
		os.Exit(0)
	})
}
