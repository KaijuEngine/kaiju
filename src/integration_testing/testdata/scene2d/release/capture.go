// The release test copies this hook into a disposable game project.
// There is no driver, editor connection or loose Content directory at runtime.
package main

import (
	"fmt"
	"image"
	"image/png"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/rendering"
)

// Set the size before swapchain creation. Asynchronous window resizing
// can otherwise leave a fast release build capturing its initial frame.
func (Game) WindowGeometry() (int, int, int, int) { return 640, 360, -1, -1 }

func captureRelease(host *engine.Host, stage stages.LoadResult) {
	if len(stage.Entities) == 0 {
		panic("empty packaged stage")
	}

	host.RunAfterFrames(24, func() {
		var frame *image.RGBA
		var err error
		host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			size := device.LogicalDevice.SwapChain.Extent
			pixels, e := device.ScreenshotRGBA()
			if e != nil {
				err = e
				return
			}
			frame = image.NewRGBA(image.Rect(0, 0, int(size.X()), int(size.Y())))
			if len(pixels) != len(frame.Pix) {
				err = fmt.Errorf("unexpected framebuffer length %d", len(pixels))
				return
			}
			copy(frame.Pix, pixels)
		})
		if err != nil {
			panic(err)
		}
		f, err := os.Create("release.png")
		if err != nil {
			panic(err)
		}
		if err = png.Encode(f, frame); err != nil {
			panic(err)
		}
		if err = f.Close(); err != nil {
			panic(err)
		}
		fmt.Printf("packaged stage: %d entities, %v pixels\n", len(stage.Entities), frame.Bounds().Size())
		host.Close()
	})
}
