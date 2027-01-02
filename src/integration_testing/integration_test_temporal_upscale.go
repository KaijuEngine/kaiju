package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() {
	tests["temporal-upscale"] = testTemporalUpscale
}

// The slanted edge spans all subpixel phases. Measure its footprint and
// stability in output pixels, including the first frame after a large move.
func testTemporalUpscale(host *engine.Host) {
	cam := host.PrimaryCamera()
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	// Use the same unjittered display resolve for both native controls.
	view.SetTemporalAA(true)
	view.SetTemporalAAPaused(true)
	view.SetSkyEnvironment(rendering.SkyEnvironment{
		Zenith: matrix.Vec3One(), Horizon: matrix.Vec3One(), Ground: matrix.Vec3One(), Exposure: .25,
	})
	d, m := newPBRTestSphereDrawing(host)
	d.Mesh = rendering.NewMeshQuad(host.MeshCache())
	d.Transform.SetScale(matrix.Vec3{1, 1, 1})
	d.Transform.SetRotation(matrix.Vec3{0, 0, 23})
	m.VertColors = matrix.ColorBlack()
	m.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(d)

	var nativeArea, firstDelta int
	var last *image.RGBA
	var sample func(int)
	sample = func(frame int) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		w, h := img.Rect.Dx(), img.Rect.Dy()
		hi := int(img.RGBAAt(2, 2).G)
		lo := int(img.RGBAAt(w/2, h/2).G)
		area, partial, delta, peak := 0, 0, 0, 0
		for i := 1; i < len(img.Pix); i += 4 {
			v := int(img.Pix[i])
			if v < hi/2 {
				area++
			}
			if v > 5 && v < hi-5 {
				partial++
			}
			if last != nil {
				d := matrix.Abs(v - int(last.Pix[i]))
				delta += d
				peak = max(peak, d)
			}
		}
		fmt.Printf("Upscale frame=%d area=%d partial=%d delta=%d peak=%d center=%d sky=%d\n", frame, area, partial, delta, peak, lo, hi)
		if frame == 0 {
			if hi-lo < 100 || area < h || partial > h/10 {
				panic("invalid native control")
			}
			nativeArea = area
		}
		if matrix.Abs(area-nativeArea) > nativeArea/20 {
			panic("upscaling changed projected size")
		}
		if (frame >= 1 && frame <= 4 || frame >= 7) && (partial < h/2 || partial > h*9) {
			panic("missing reconstruction or excessive blur")
		}
		// Check every jitter transition, including the cycle boundary.
		if frame >= 8 && peak > 2 {
			panic("stationary upscaled edge shimmered")
		}
		last = img
		delay := 1
		switch frame {
		case 0:
			view.SetTemporalAAPaused(false)
			if err := view.SetTemporalScale(.5); err != nil {
				panic(err)
			}
		case 2:
			firstDelta = delta
			delay = 15
		case 4:
			if delta >= firstDelta {
				panic("history failed to stabilize reduced input")
			}
			d.Transform.SetPosition(matrix.Vec3{1.1, 0, 0})
		case 5:
			if lo < hi-4 {
				panic("old foreground remained after movement")
			}
			view.SetTemporalAAPaused(true)
		case 6:
			if partial > h/10 {
				panic("pause failed to return to native raster")
			}
			view.SetTemporalAAPaused(false)
			if err := view.SetTemporalScale(2.0 / 3); err != nil {
				panic(err)
			}
			delay = 32
		case 15:
			os.Exit(0)
		}
		host.RunAfterFrames(delay, func() { sample(frame + 1) })
	}
	host.RunAfterFrames(10, func() { sample(0) })
}
