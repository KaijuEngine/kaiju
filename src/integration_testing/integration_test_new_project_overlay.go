//go:build editor

/******************************************************************************/
/* integration_test_new_project_overlay.go                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"fmt"
	"image"
	"log/slog"
	"math"
	"os"

	"kaijuengine.com/editor/editor_overlay/new_project"
	"kaijuengine.com/engine"
)

const newProjectOverlayScreenshotOutput = "integration_test_new_project_overlay.png"

func init() {
	tests["new-project-overlay"] = IntegrationTestNewProjectOverlay
}

func IntegrationTestNewProjectOverlay(host *engine.Host) {
	if _, err := new_project.Show(host, new_project.Config{
		RecentProjects: []string{
			`C:\KaijuProjects\FoxAnim`,
			`C:\KaijuProjects\TestCompile`,
			`C:\KaijuProjects\physics_mesh`,
			`C:\KaijuProjects\Sudoku`,
		},
		OnCreate: func(name, path, templatePath string, close func()) {},
		OnOpen:   func(path string, close func()) {},
	}); err != nil {
		slog.Error("failed to show new project overlay", "error", err)
		os.Exit(1)
	}

	host.RunAfterFrames(12, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			slog.Error("failed to capture new project overlay screenshot", "error", err)
			os.Exit(1)
		}
		if err = assertNewProjectOverlayScreenshot(img); err != nil {
			_ = writeScreenshotImage(img, newProjectOverlayScreenshotOutput)
			slog.Error("new project overlay screenshot failed smoke check", "path", newProjectOverlayScreenshotOutput, "error", err)
			os.Exit(1)
		}
		if err = writeScreenshotImage(img, newProjectOverlayScreenshotOutput); err != nil {
			slog.Error("failed to write new project overlay screenshot", "path", newProjectOverlayScreenshotOutput, "error", err)
			os.Exit(1)
		}
		slog.Info("Screenshot captured", "path", newProjectOverlayScreenshotOutput)
		os.Exit(0)
	})
}

func assertNewProjectOverlayScreenshot(img image.Image) error {
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return fmt.Errorf("screenshot has invalid bounds %v", bounds)
	}
	redAccentPixels := 0
	brightTextPixels := 0
	var createButton image.Rectangle
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r16, g16, b16, _ := img.At(x, y).RGBA()
			r := int(r16 >> 8)
			g := int(g16 >> 8)
			b := int(b16 >> 8)
			// The Create Project fill uses --ed-row-selected (#682A2D).
			if x >= bounds.Dx()/2 && y >= bounds.Dy()/2 && r == 0x68 && g == 0x2A && b == 0x2D {
				redAccentPixels++
				createButton = createButton.Union(image.Rect(x, y, x+1, y+1))
			}
			if r > 210 && g > 210 && b > 210 {
				brightTextPixels++
			}
		}
	}
	if redAccentPixels < 400 {
		return fmt.Errorf("expected visible red accent/button pixels, found %d", redAccentPixels)
	}
	if brightTextPixels < 400 {
		return fmt.Errorf("expected visible title/control text pixels, found %d", brightTextPixels)
	}
	var caption image.Rectangle
	for y := createButton.Min.Y; y < createButton.Max.Y; y++ {
		for x := createButton.Min.X; x < createButton.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if min(r, g, b) > 180<<8 {
				caption = caption.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	left, right := caption.Min.X-createButton.Min.X, createButton.Max.X-caption.Max.X
	if caption.Empty() || math.Abs(float64(left-right)) > float64(createButton.Dx())*0.04 {
		return fmt.Errorf("Create Project caption %v is not centered in button %v", caption, createButton)
	}
	return nil
}
