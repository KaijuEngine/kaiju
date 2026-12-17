//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor/editor_overlay/color_picker"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["color-picker"] = testColorPicker }

func testColorPicker(host *engine.Host) {
	var accepted matrix.Color
	canceled := 0
	var doc *document.Document
	show := func() {
		previous := markup.InspectDocument
		markup.InspectDocument = func(_ string, d *document.Document) { doc = d }
		_, err := color_picker.Show(host, color_picker.Config{
			Color:    matrix.ColorRed(),
			OnAccept: func(c matrix.Color) { accepted = c },
			OnCancel: func() { canceled++ },
		})
		markup.InspectDocument = previous
		if err != nil {
			panic(err)
		}
	}
	show()
	win := host.Window
	w, h := float32(win.Width()), float32(win.Height())
	scale := host.UIScale()
	// Aim at painted control bounds, including the modal's centering transform.
	point := func(id string, x, y float32) (float32, float32) {
		el, _ := doc.GetElementById(id)
		m := el.UI.PaintModel()
		size := el.UI.Layout().PixelSize()
		return w/2 + m[12] + (x-0.5)*size.X(), h/2 - m[13] + (y-0.5)*size.Y()
	}
	move := func(frame int, id string, x, y float32) {
		host.RunAfterFrames(frame, func() {
			px, py := point(id, x, y)
			win.Mouse.SetPosition(px, py, w, h)
		})
	}
	press := func(frame int) {
		host.RunAfterFrames(frame, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	}
	release := func(frame int) {
		host.RunAfterFrames(frame, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}

	// Clicking the hue strip without moving while pressed must immediately
	// change the red preview to green.
	move(10, "colorPicker", 1.0/3, 0.5)
	press(13)
	release(16)
	host.RunAfterFrames(20, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		x, y := point("preview", 0.5, 0.5)
		pixel := img.RGBAAt(int(x), int(y))
		if pixel.G < 245 || pixel.R > 10 || pixel.B > 10 {
			panic(fmt.Errorf("hue click did not turn the preview green: %v", pixel))
		}
	})

	// Drag diagonally and check the visible marker before releasing.
	move(22, "colorPickerValue", 0.7, 0.2)
	press(25)
	move(30, "colorPickerValue", 0.25, 0.55)
	host.RunAfterFrames(35, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_color_picker.png"); err != nil {
			panic(err)
		}
		x, y := point("colorPickerValue", 0.25, 0.55)
		// A horizontal and a vertical scan must both cross the black border
		// on either side of the pointer, inside the green gradient.
		for _, dir := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			found := false
			for d := 1; d <= int(6*scale)+1; d++ {
				pixel := img.RGBAAt(int(x)+dir[0]*d, int(y)+dir[1]*d)
				if pixel.G < 20 {
					found = true
					break
				}
			}
			if !found {
				panic(fmt.Errorf("missing value marker around (%g, %g) in direction %v", x, y, dir))
			}
		}
	})
	release(37)
	move(40, "accept", 0.5, 0.5)
	press(43)
	release(46)
	host.RunAfterFrames(51, func() {
		// The picker uses the 8-bit RGB values displayed in its inputs.
		want := matrix.Color8{28, 114, 28, 255}
		if got := accepted.AsColor8(); got != want {
			panic(fmt.Errorf("accepted color %v, want %v", got, want))
		}
		accepted = matrix.Color{}
		show()
	})
	host.RunAfterFrames(55, func() {
		hex, _ := doc.GetElementById("hex")
		hex.UI.ToInput().Focus()
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
	})
	host.RunAfterFrames(59, func() {
		if len(doc.Elements) != 0 || canceled != 1 {
			panic(fmt.Errorf("Escape left %d elements and fired %d cancellations", len(doc.Elements), canceled))
		}
		show()
	})
	host.RunAfterFrames(63, func() { win.Keyboard.SetKeyDown(hid.KeyboardKeyEscape) })
	host.RunAfterFrames(66, func() { win.Keyboard.SetKeyUp(hid.KeyboardKeyEscape) })
	host.RunAfterFrames(69, func() {
		if len(doc.Elements) != 0 || canceled != 2 || accepted != (matrix.Color{}) {
			panic("Holding Escape should cancel the reopened picker exactly once without accepting")
		}
		os.Exit(0)
	})
}
