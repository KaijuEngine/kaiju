//go:build editor && debug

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
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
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
	var doc *document.Document
	previous := markup.InspectDocument
	markup.InspectDocument = func(_ string, d *document.Document) { doc = d }
	_, err := new_project.Show(host, new_project.Config{
		RecentProjects:      projects,
		ShowFirstTimePopups: tips,
		OnRemoveRecent: func(path string) ([]string, error) {
			if path != projects[0] {
				panic("wrong project removed")
			}
			return projects[1:], nil
		},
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
	click := func(frame int, class string) {
		host.RunAfterFrames(frame, func() {
			moveToPaintedCenter(host, doc.GetElementsByClass(class)[0].UI)
		})
		host.RunAfterFrames(frame+2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+4, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	capture := func(frame int, file, primary string) {
		host.RunAfterFrames(frame, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err := writeScreenshotImage(img, file); err != nil {
				panic(err)
			}
			if primary != "createBtn" {
				art := doc.GetElementsByClass("terrain")
				if len(art) != 1 || !art[0].UI.IsActive() || art[0].UIPanel.Background() == nil {
					panic("project picker is missing its release artwork")
				}
				bounds := elementBoundsRectangle(host, img.Bounds(), art[0].UI)
				location := elementBoundsRectangle(host, img.Bounds(), doc.GetElementsByClass("location")[0].UI)
				if bounds.Empty() || bounds.Overlaps(location) {
					panic(fmt.Errorf("project artwork %v should sit beside project path %v", bounds, location))
				}
			}
			control := doc.GetElementsByClass(primary)[0].UI
			model := control.PaintModel()
			center := img.Bounds().Max.Div(2).Add(image.Pt(int(model[12]), -int(model[13])))
			size := control.Layout().PixelSize()
			half := image.Pt(int(size.X()/2)+1, int(size.Y()/2)+1)
			if err := assertNewProjectOverlayScreenshot(img, image.Rectangle{Min: center.Sub(half), Max: center.Add(half)}); err != nil {
				panic(fmt.Errorf("%s: %w", file, err))
			}
		})
	}
	capture(12, "integration_test_new_project_overlay.png", "resume")
	click(14, "newProject")
	capture(26, "integration_test_new_project_form.png", "createBtn")
	host.RunAfterFrames(26, func() {
		name, _ := doc.GetElementById("nameInput")
		folder, _ := doc.GetElementById("folder")
		if doc.FocusedUI() != name.UI || !name.UI.ToInput().IsFocused() {
			panic("New project did not focus Project name")
		}
		if folder.UI.ToInput().Cursor().Base().IsActive() {
			panic("unfocused Project folder has a visible caret")
		}
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyA)
	})
	host.RunAfterFrames(28, func() {
		name, _ := doc.GetElementById("nameInput")
		if txt := name.UI.ToInput().Text(); txt != "a" && txt != "A" {
			panic(fmt.Errorf("expected typing to reach Project name, got %q", txt))
		}
	})
	click(28, "back")
	click(40, "actionCheckLabel")
	click(50, "removeLast")
	host.RunAfterFrames(59, func() {
		check, _ := doc.GetElementById("showFirstTimePopups")
		if opened != "" || check.UI.ToCheckbox().IsChecked() || len(doc.GetElementsByClass("removeRecent")) != len(projects)-1 {
			panic("removing a recent project should refresh the list without opening or changing preferences")
		}
	})
	click(60, "resume")
	host.RunAfterFrames(71, func() {
		if tips {
			panic("clicking the tips label did not toggle the setting")
		}
		if opened != projects[1] {
			panic(fmt.Errorf("Continue opened %q, expected %q", opened, projects[1]))
		}
		if _, err := new_project.Show(host, new_project.Config{}); err != nil {
			panic(err)
		}
		markup.InspectDocument = previous
	})
	capture(83, "integration_test_new_project_empty.png", "newProject")
	host.RunAfterFrames(84, func() { os.Exit(0) })
}

func assertNewProjectOverlayScreenshot(img image.Image, action image.Rectangle) error {
	bounds := img.Bounds()
	center := action.Min.Add(action.Max).Div(2)
	redAccentPixels := 0
	brightTextPixels := 0
	accent := editor_theme.Red.AsColor8()
	var button image.Rectangle
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r16, g16, b16, _ := img.At(x, y).RGBA()
			r := int(r16 >> 8)
			g := int(g16 >> 8)
			b := int(b16 >> 8)
			// The tips checkbox also uses the accent. Only count the primary
			// action's normal or hover fill inside its own painted bounds.
			if image.Pt(x, y).In(action) && ((r == int(accent[0]) && g == int(accent[1]) && b == int(accent[2])) || (r == 0xE4 && g == 0x23 && b == 0x40)) {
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
