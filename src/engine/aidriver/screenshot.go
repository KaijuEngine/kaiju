/******************************************************************************/
/* screenshot.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package aidriver

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	"kaijuengine.com/rendering"
)

// The swapchain already has top-left orientation. Encode the CPU copy on
// the request worker, outside the window's presentation lock.
func encodePNG(pixels []byte, width, height int) ([]byte, error) {
	img := &image.RGBA{Pix: pixels, Stride: width * rendering.BytesInPixel, Rect: image.Rect(0, 0, width, height)}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("failed to encode screenshot: %w", err)
	}
	return buf.Bytes(), nil
}

func readDevicePixels(device *rendering.GPUDevice) ([]byte, int, int, error) {
	pixels, err := device.ScreenshotRGBA()
	if err != nil {
		return nil, 0, 0, err
	}
	if len(pixels) == 0 {
		return nil, 0, 0, fmt.Errorf("no pixels were returned for the frame")
	}
	size := device.LogicalDevice.SwapChain.Extent
	width := int(size.X())
	height := int(size.Y())
	expected := width * height * rendering.BytesInPixel
	if len(pixels) != expected {
		return nil, 0, 0, fmt.Errorf("screenshot returned %d bytes, expected %d", len(pixels), expected)
	}
	return pixels, width, height, nil
}
