// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func init() {
	tests["temporal-occlusion"] = testTemporalOcclusion
}

// A black card crosses a bright opaque wall. Unlike the sky silhouette
// test, both sides of this edge have valid depth and only the card moves.
func testTemporalOcclusion(host *engine.Host) {
	cam := host.PrimaryCamera()
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: .25})
	view.SetTemporalAA(true)
	display, _ := rendering.ViewportPreset("production")
	if err := view.SetViewportDisplay(display, rendering.GridXZ, 1); err != nil {
		panic(err)
	}
	quad := rendering.NewMeshQuad(host.MeshCache())
	wall := engine.NewEntity(host.WorkGroup())
	wall.Transform.SetPosition(matrix.Vec3{0, 0, -2})
	wall.Transform.SetScale(matrix.Vec3{32, 32, 1})
	addBasicDrawing(host, quad, shader_data_registry.Create("basic"), wall)

	card := engine.NewEntity(host.WorkGroup())
	card.Transform.SetScale(matrix.Vec3{1.4, 1.4, 1})
	card.Transform.SetRotation(matrix.Vec3{0, 0, 23})
	black := shader_data_registry.Create("basic").(*shader_data_registry.ShaderDataStandard)
	black.Color = matrix.ColorBlack()
	addBasicDrawing(host, quad, black, card)

	w, h := host.Window.Width(), host.Window.Height()
	unit := 8 / (matrix.Float(w) * cam.Projection()[0])
	// Compare one pixel of travel at both speeds. Allow two jitter
	// cycles to settle and measure the next two, including both edges.
	const frames = 32
	var previous [4]*image.RGBA
	var residual, peak, start int
	var sample func(int)
	sample = func(n int) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		bright := int(img.RGBAAt(2, 2).G)
		if n == 2*frames+1 {
			// The card jumped left. Check the old right half immediately.
			for y := range h {
				for x := w / 2; x < w; x++ {
					if int(img.RGBAAt(x, y).G) < bright-4 {
						panic("moving card left a trail on the wall")
					}
				}
			}
			os.Exit(0)
		}
		contrast := bright - int(img.RGBAAt(w/2, h/2).G)
		if contrast < 100 {
			panic("missing black card or bright wall")
		}
		span, frame := 1, n
		if n > frames {
			span, frame = 4, n-frames
		}
		if frame >= frames/2 {
			right := w / 2
			for right < w && int(img.RGBAAt(right, h/2).G) < bright-contrast/2 {
				right++
			}
			if frame == frames/2 {
				start = right
			} else {
				partial := 0
				for y := range h {
					for x := 1; x < w; x++ {
						i := img.PixOffset(x, y) + 1
						v := int(img.Pix[i])
						if v > bright-contrast+5 && v < bright-5 {
							partial++
						}
						diff := matrix.Abs(v - int(previous[n%span].Pix[i-4]))
						residual += diff
						peak = max(peak, diff)
					}
				}
				if partial < h/2 || partial > 3*h {
					panic(fmt.Sprintf("missing or blurred edge on frame %d: %d partial pixels", n, partial))
				}
			}
			if frame == frames {
				mean := float64(residual) / float64(frames/2*contrast)
				fmt.Printf("Temporal occlusion span=%d residual=%.2f peak=%d travel=%d\n", span, mean, peak, right-start)
				if matrix.Abs(right-start-frames/2/span) > 1 || peak > contrast/3 || mean > float64(h)/10 {
					panic("unstable or misplaced opaque edge")
				}
				residual, peak = 0, 0
			}
		}
		previous[n%span] = img
		x := matrix.Float(min(n+1, frames)) + .25*matrix.Float(max(n+1-frames, 0))
		if n == 2*frames {
			x = -matrix.Float(w) / 3
		}
		card.Transform.SetPosition(matrix.Vec3{x * unit, 0, 0})
		host.RunNextFrame(func() { sample(n + 1) })
	}
	host.RunAfterFrames(32, func() { sample(0) })
}
