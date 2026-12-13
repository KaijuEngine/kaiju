//go:build debug && editor

package integration_testing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

type jungleOpaqueDiff struct {
	Pose, Pixels, Different, LargeErrors, MaxError int
	RMSE                                           float64
}

// Compare the entire presented RGB frame, including sky and foliage edges.
func compareJungleOpaque(pose int, ref, got *image.RGBA) jungleOpaqueDiff {
	if ref.Bounds() != got.Bounds() || ref.Bounds().Empty() {
		panic("opaque comparison requires matching, nonempty images")
	}
	d := jungleOpaqueDiff{Pose: pose}
	var squared uint64
	for y := ref.Rect.Min.Y; y < ref.Rect.Max.Y; y++ {
		for x := ref.Rect.Min.X; x < ref.Rect.Max.X; x++ {
			a, b := ref.RGBAAt(x, y), got.RGBAAt(x, y)
			r, g, bv := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
			squared += uint64(r*r + g*g + bv*bv)
			err := max(r, -r, g, -g, bv, -bv)
			d.MaxError = max(d.MaxError, err)
			d.Pixels++
			if err > 0 {
				d.Different++
			}
			if err > 8 {
				d.LargeErrors++
			}
		}
	}
	d.RMSE = math.Sqrt(float64(squared) / float64(3*d.Pixels))
	return d
}

func (d jungleOpaqueDiff) failed() bool {
	return d.RMSE > 1 || d.LargeErrors*1000 > d.Pixels
}

// Keep readbacks, PNG work and comparisons outside the timed benchmark.
// Disable jitter before the first frame and allow feedback to drain after
// each cut. Every image pair must share the same scene and camera settings.
func checkJungleOpaque(host *engine.Host, view *rendering.RenderView, camera jungle.Camera, r *jungleSceneReport, output, mode string, pose func(int)) {
	if mode != "reference" && mode != "compare" {
		panic("KAIJU_JUNGLE_OPAQUE_CHECK must be reference or compare")
	}
	if jungleShadowCheckEnabled() {
		panic("run Jungle opaque and shadow comparisons separately")
	}
	view.SetTemporalAA(false)
	n := len(camera.Path)
	poses := [...]int{0, n / 4, n / 2, 3 * n / 4, n - 1}
	setup, err := json.Marshal(struct {
		SourceSHA256, ShadowMode string
		Sky                      rendering.SkyEnvironment
		Indirect                 rendering.IndirectLighting
		Clustered                bool
		Camera                   jungle.Camera
		Poses                    [5]int
	}{r.SourceSHA256, r.ShadowMode, r.Sky, r.IndirectLighting, r.ClusteredLighting, camera, poses})
	if err != nil {
		panic(err)
	}
	config := filepath.Join(output, "opaque-reference.json")
	if mode == "compare" {
		src, err := os.ReadFile(config)
		if err != nil {
			panic(err)
		}
		if !bytes.Equal(setup, src) {
			panic("Jungle opaque reference settings mismatch")
		}
	}
	var results []jungleOpaqueDiff
	step, frame := 0, -r.Warmup
	var lastCapture uint64
	failed := false
	host.AddAnimationUpdate(func(float64) {
		frame++
		if frame < 0 {
			if frame == 20-r.Warmup {
				debug.FreeOSMemory()
			}
			return
		}
		host.RunOnRenderThread(func(*rendering.GPUDevice) {})
		s := view.GeometryStats()
		if s.ShadowFrame <= lastCapture || s.PendingPages != 0 || s.UploadedBytes != 0 || s.CachedCascades != 3 {
			if frame > 120 {
				panic(fmt.Sprintf("opaque pose %d did not settle: %+v", poses[step], s))
			}
			return
		}
		r.checkMaskedPrepass(s.Static)
		lastCapture = s.ShadowFrame
		index := poses[step]
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		// Presentation ignores swapchain alpha. Force opaque PNG storage so
		// the encoder never unpremultiplies and changes the raw RGB values.
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
		name := func(kind string) string { return filepath.Join(output, fmt.Sprintf("opaque-%03d-%s.png", index, kind)) }
		if err = writeScreenshotImage(img, name(mode)); err != nil {
			panic(err)
		}
		if mode == "compare" {
			src, err := os.ReadFile(name("reference"))
			if err != nil {
				panic(err)
			}
			decoded, err := png.Decode(bytes.NewReader(src))
			if err != nil {
				panic(err)
			}
			ref := image.NewRGBA(decoded.Bounds())
			draw.Draw(ref, ref.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
			diff := compareJungleOpaque(index, ref, img)
			fmt.Printf("Jungle opaque comparison %+v\n", diff)
			results = append(results, diff)
			failed = failed || diff.failed()
		} else {
			fmt.Printf("Jungle opaque reference pose %d saved\n", index)
		}
		step++
		if step < len(poses) {
			pose(poses[step])
			frame = -32
			return
		}
		if mode == "compare" {
			config = filepath.Join(output, "opaque-comparison.json")
			setup, err = json.MarshalIndent(results, "", "  ")
			if err != nil {
				panic(err)
			}
		}
		if err = os.WriteFile(config, setup, 0644); err != nil {
			panic(err)
		}
		if failed {
			panic("Jungle opaque image regression")
		}
		os.Exit(0)
	})
}
