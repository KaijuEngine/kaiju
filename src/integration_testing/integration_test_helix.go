package integration_testing

import (
	"fmt"
	"image"
	"os"
	"runtime"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() {
	tests["helix-conduit"] = func(host *engine.Host) { helixConduit(host, false) }
	tests["helix-alloc"] = func(host *engine.Host) { helixConduit(host, true) }
}

// Exercise the same source used by the artist. Freeze the clock while
// toggling each renderer so image comparisons isolate its contribution.
func helixConduit(host *engine.Host, profile bool) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	data, err := os.ReadFile("docs/examples/vfx/helix-conduit.vfx")
	must(err)
	plan, err := vfx.Parse(data)
	must(err)
	fx, err := effects.New(host, plan)
	must(err)
	ascensionTemple(host)
	// A PBR stone inset under the emitter receives both light and the decal.
	draw, material := newPBRTestSphereDrawing(host)
	draw.Mesh = rendering.NewMeshCube(host.MeshCache())
	material.VertColors = matrix.Color{.31, .31, .4, 1}
	material.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	draw.Transform.SetPosition(matrix.Vec3{-1.65, -.065, 0})
	draw.Transform.SetScale(matrix.Vec3{1.45, .18, 1.45})
	host.Drawings.AddDrawing(draw)
	view, _ := host.RenderViews.Default()
	view.SetClusteredLighting(true)
	cam := host.PrimaryCamera()
	eye, aim := matrix.Vec3{.65, 2.75, 5.15}, matrix.Vec3{0, 1, 0}
	cam.SetFOV(42)
	cam.SetPositionAndLookAt(eye, aim)
	step := func(n int) {
		for range n {
			fx.Step(vfx.Tick, matrix.Vec3{})
		}
	}
	if profile {
		// Include full bursts, the transition back to the normal compositor
		// and light removal/re-registration across repeated plays.
		const cycle = 240
		var before, after runtime.MemStats
		frame := 0
		host.SetFrameRateLimit(0)
		host.AddAnimationUpdate(func(float64) {
			if frame == cycle {
				readSettledMemStats(host, &before)
			}
			if frame == 3*cycle {
				readSettledMemStats(host, &after)
				fmt.Printf("Helix %d rendered frames: %d mallocs, %d bytes, %d GCs\n", 2*cycle, after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc, after.NumGC-before.NumGC)
				fx.Close()
				material.Destroy()
				os.Exit(0)
			}
			if frame%cycle == 0 {
				fx.Restart()
			}
			step(1)
			frame++
		})
		return
	}
	step(61)
	capture := func() *image.RGBA {
		img, err := captureScreenshotImage(host)
		must(err)
		return img
	}
	finish := func() { fx.Close(); material.Destroy(); os.Exit(0) }
	video := func() {
		path := os.Getenv("KAIJU_HELIX_VIDEO")
		if path == "" {
			finish()
			return
		}
		fx.Restart()
		rec, err := startVideoRecording(host, videoRecordingOptions{OutputPath: path, FPS: 60})
		must(err)
		frame := 0
		host.AddAnimationUpdate(func(float64) {
			if frame == 192 {
				must(host.WaitForRenderThread())
				must(rec.Stop())
				finish()
				return
			}
			a := matrix.Float(frame) / 192 * 6.2831853
			cam.SetPositionAndLookAt(eye.Add(matrix.Vec3{-.95 * matrix.Sin(a), -.37 * matrix.Sin(a*.5), .16 * matrix.Cos(a)}), aim)
			step(1)
			frame++
		})
	}
	host.RunAfterFrames(15, func() {
		base := capture()
		path := os.Getenv("KAIJU_HELIX_IMAGE")
		if path == "" {
			path = "helix-conduit.png"
		}
		must(writeScreenshotImage(base, path))
		names := []string{"Conduit", "Ion helix", "Ignition", "Source light", "Crystal fragments", "Contact", "Lens"}
		var check func(int)
		check = func(index int) {
			if index == len(names) {
				fx.SetTarget(matrix.Vec3{.1, 2.4, 0})
			} else {
				for i := range plan.Layers() {
					fx.SetLayerVisible(i, plan.LayerName(i) != names[index])
				}
			}
			host.RunAfterFrames(7, func() {
				img := capture()
				diff := 0
				for i := 0; i < len(img.Pix); i += 4 {
					for k := range 3 {
						delta := int(img.Pix[i+k]) - int(base.Pix[i+k])
						if delta > 8 || delta < -8 {
							diff++
							break
						}
					}
				}
				label := "moving endpoint"
				if index < len(names) {
					label = names[index]
				}
				fmt.Printf("Helix %s: %d changed pixels\n", label, diff)
				if diff < 8 {
					panic("no contribution from " + label)
				}
				if index == len(names) {
					fx.ClearTarget()
					video()
					return
				}
				fx.SetVisible(true)
				check(index + 1)
			})
		}
		check(0)
	})
}
