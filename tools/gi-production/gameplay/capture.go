// Copyright (c) 2015-present Brent Farris. MIT License.
package gameplay

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

// Readback is confined to a separate diagnostic run. Each callback reads
// the preceding submitted image before the next simulation update.
func recordGallery(host *engine.Host, dir string) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		panic(err)
	}
	frames := 12
	if Route == "tour" {
		frames = 372
	} else if Route == "door" {
		frames = 160
	}
	for tick := 1; tick <= frames; tick++ {
		if tick < 10 || frames == 12 && tick != 12 {
			continue
		}
		host.RunAfterFrames(tick, func() {
			var pixels []byte
			var err error
			var w, h int
			host.RunOnRenderThread(func(g *rendering.GPUDevice) {
				pixels, err = g.ScreenshotRGBA()
				e := g.LogicalDevice.SwapChain.Extent
				w, h = int(e.X()), int(e.Y())
			})
			if err != nil || len(pixels) != w*h*4 {
				panic(fmt.Sprintf("capture %d: %d bytes, %v", tick, len(pixels), err))
			}
			img := &image.RGBA{Pix: pixels, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%03d.png", tick)))
			if err != nil {
				panic(err)
			}
			encoder := png.Encoder{CompressionLevel: png.BestSpeed}
			if err := encoder.Encode(f, img); err != nil {
				panic(err)
			}
			if err := f.Close(); err != nil {
				panic(err)
			}
			if tick == frames {
				host.Close()
			}
		})
	}
}
