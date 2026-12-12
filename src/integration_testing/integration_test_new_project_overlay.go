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
	"math"
	"os"

	"kaijuengine.com/editor/editor_overlay/new_project"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/hid"
)

func init() {
	tests["new-project-overlay"] = IntegrationTestNewProjectOverlay
}

func IntegrationTestNewProjectOverlay(host *engine.Host) {
	projects := []string{
		"D:/Kaiju/Projects/Northstar",
		"D:/Kaiju/Projects/Ember Grove",
		"C:/Dev/Kaiju/Experiments/Orbit",
		"D:/Kaiju/Projects/Tidepool",
		"C:/Dev/Kaiju/Samples/Physics Lab",
	}
	var opened string
	tips := true
	_, err := new_project.Show(host, new_project.Config{
		RecentProjects:               projects,
		ShowFirstTimePopups:          tips,
		OnShowFirstTimePopupsChanged: func(enabled bool) { tips = enabled },
		OnOpen: func(path string, close func()) {
			opened = path
			close()
		},
	})
	if err != nil {
		panic(err)
	}
	win := host.Window
	w, h, scale := float32(win.Width()), float32(win.Height()), host.UIScale()
	// Probe the controls relative to the center of each dialog.
	click := func(frame int, dx, dy float32) {
		host.RunAfterFrames(frame, func() {
			win.Mouse.SetPosition(w/2+dx*scale, h/2+dy*scale, w, h)
		})
		host.RunAfterFrames(frame+2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+4, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	capture := func(frame int, file string, dx, dy float32) {
		host.RunAfterFrames(frame, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err := writeScreenshotImage(img, file); err != nil {
				panic(err)
			}
			center := image.Pt(int(w/2+dx*scale), int(h/2+dy*scale))
			if err := assertNewProjectOverlayScreenshot(img, center); err != nil {
				panic(fmt.Errorf("%s: %w", file, err))
			}
		})
	}
	capture(12, "integration_test_new_project_overlay.png", -206, -100)
	click(14, -52, 218) // New project
	capture(26, "integration_test_new_project_form.png", 156, 170)
	click(28, -213, -170) // Back
	click(40, 180, 218)   // Show first-time tips label
	click(52, -206, -100) // Continue
	host.RunAfterFrames(63, func() {
		if tips {
			panic("clicking the tips label did not toggle the setting")
		}
		if opened != projects[0] {
			panic(fmt.Errorf("Continue opened %q, expected %q", opened, projects[0]))
		}
		if _, err := new_project.Show(host, new_project.Config{}); err != nil {
			panic(err)
		}
	})
	capture(75, "integration_test_new_project_empty.png", -52, 71)
	host.RunAfterFrames(76, func() { os.Exit(0) })
}

func assertNewProjectOverlayScreenshot(img image.Image, center image.Point) error {
	bounds := img.Bounds()
	redAccentPixels := 0
	brightTextPixels := 0
	var button image.Rectangle
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r16, g16, b16, _ := img.At(x, y).RGBA()
			r := int(r16 >> 8)
			g := int(g16 >> 8)
			b := int(b16 >> 8)
			// Allow both the primary action's normal fill and its hover color.
			if (r == 0xB4 && g == 0x47 && b == 0x33) || (r == 0xCA && g == 0x52 && b == 0x3D) {
				redAccentPixels++
				button = button.Union(image.Rect(x, y, x+1, y+1))
			}
			if r > 210 && g > 210 && b > 210 {
				brightTextPixels++
			}
		}
	}
	if redAccentPixels < 400 || !center.In(button) {
		return fmt.Errorf("expected primary action at %v, found %d pixels at %v", center, redAccentPixels, button)
	}
	if brightTextPixels < 400 {
		return fmt.Errorf("expected visible title/control text pixels, found %d", brightTextPixels)
	}
	var caption image.Rectangle
	for y := button.Min.Y; y < button.Max.Y; y++ {
		for x := button.Min.X; x < button.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if min(r, g, b) > 180<<8 {
				caption = caption.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	left, right := caption.Min.X-button.Min.X, button.Max.X-caption.Max.X
	if caption.Empty() || math.Abs(float64(left-right)) > float64(button.Dx())*0.04 {
		return fmt.Errorf("caption %v is not centered in button %v", caption, button)
	}
	return nil
}
