/******************************************************************************/
/* integration_testing_helpers.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

const (
	standardScreenshotOutput = "integration_test.png"
)

// Integration tests run in their own process. Keep editor history out of
// the user's settings directory, including Windows' sibling Local folder.
func isolateEditorSettings() func() {
	root, err := os.MkdirTemp("", "kaiju-editor-settings-*")
	if err != nil {
		panic(err)
	}
	for key, value := range map[string]string{
		"APPDATA": filepath.Join(root, "Roaming"), "HOME": root, "XDG_CONFIG_HOME": root,
	} {
		if err := os.Setenv(key, value); err != nil {
			panic(err)
		}
	}
	return func() { os.RemoveAll(root) }
}

// readSettledMemStats brackets complete host and render thread submissions.
// Use it for both endpoints so warmup work stays outside the interval and
// work from the final queued frame stays inside it.
func readSettledMemStats(host *engine.Host, dst *runtime.MemStats) {
	if err := host.WaitForRenderThread(); err != nil {
		panic(err)
	}
	runtime.ReadMemStats(dst)
}

// Compare totals, not averages. Even a single allocation during a restart or
// resource handoff must fail a warmed zero-allocation scenario.
func requireZeroAllocations(before, after *runtime.MemStats) {
	if after.Mallocs != before.Mallocs || after.TotalAlloc != before.TotalAlloc || after.NumGC != before.NumGC {
		panic(fmt.Sprintf("expected no Go heap activity during measured frames, got %d mallocs, %d bytes, %d GCs",
			after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc, after.NumGC-before.NumGC))
	}
}

func takeScreenshot(host *engine.Host) {
	takeScreenshotToFile(host, standardScreenshotOutput)
}

func takeScreenshotToFile(host *engine.Host, path string) {
	img, err := captureScreenshotImage(host)
	if err != nil {
		slog.Error("Failed to capture the screenshot", "error", err)
		return
	}
	if err = writeScreenshotImage(img, path); err != nil {
		slog.Error("Failed to write the screenshot file", "path", path, "error", err)
		return
	}
	slog.Info("Screenshot captured", "path", path)
}

func captureTemporalPane(host *engine.Host, target *rendering.RenderTarget) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, target.Width(), target.Height()))
	var err error
	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		color, e := target.Texture(rendering.RenderTargetOutputColor)
		if e != nil {
			err = e
			return
		}
		img.Pix, err = device.TextureRead(color)
	})
	if err != nil {
		panic(err)
	}
	return img
}

func captureScreenshotImage(host *engine.Host) (*image.RGBA, error) {
	var pixels []byte
	var width, height int
	err := fmt.Errorf("cannot capture screenshot without a valid renderer")
	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		pixels, width, height, err = captureScreenshotPixels(device)
	})
	if err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	copy(img.Pix, pixels)
	return img, nil
}

func captureScreenshotPixels(device *rendering.GPUDevice) ([]byte, int, int, error) {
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

func writeScreenshotImage(img image.Image, path string) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), os.ModePerm)
}

// moveToPaintedCenter includes CSS transforms used to center modal dialogs.
func moveToPaintedCenter(host *engine.Host, el *ui.UI) image.Point {
	win := host.Window
	model := el.PaintModel()
	point := image.Pt(win.Width()/2+int(model[12]), win.Height()/2-int(model[13]))
	win.Mouse.SetPosition(float32(point.X), float32(point.Y), float32(win.Width()), float32(win.Height()))
	return point
}

func elementBoundsPixels(host *engine.Host, bounds image.Rectangle, elmUI *ui.UI) (float32, float32, float32, float32) {
	pos := elmUI.Entity().Transform.WorldPosition()
	size := elmUI.Layout().PixelSize()
	imgW := float32(bounds.Dx())
	imgH := float32(bounds.Dy())
	scaleX := imgW / float32(host.Window.Width())
	scaleY := imgH / float32(host.Window.Height())
	centerX := (float32(pos.X()) + float32(host.Window.Width())*0.5) * scaleX
	centerY := (float32(host.Window.Height())*0.5 - float32(pos.Y())) * scaleY
	halfW := float32(size.X()) * scaleX * 0.5
	halfH := float32(size.Y()) * scaleY * 0.5
	return centerX - halfW, centerY - halfH, centerX + halfW, centerY + halfH
}

func createRedSphere(host *engine.Host) *engine.Entity {
	sphere := rendering.NewMeshSphere(host.MeshCache(), 1, 32, 32)
	sd := shader_data_registry.Create("basic")
	ball := engine.NewEntity(host.WorkGroup())
	ball.StoreShaderData(sd)
	sd.(*shader_data_registry.ShaderDataStandard).Color = matrix.ColorRed()
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		panic("you've probably got the wrong asset database path")
	}
	tex, err := host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		panic("you've probably got the wrong asset database path")
	}
	draw := rendering.Drawing{
		Material:   mat.CreateInstance([]*rendering.Texture{tex}),
		Mesh:       sphere,
		ShaderData: sd,
		Transform:  &ball.Transform,
		ViewCuller: &host.Cameras.Primary,
	}
	host.Drawings.AddDrawing(draw)
	return ball
}
