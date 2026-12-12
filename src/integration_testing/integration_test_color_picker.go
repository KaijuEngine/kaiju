//go:build editor

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor/editor_overlay/color_picker"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() { tests["color-picker"] = testColorPicker }

func testColorPicker(host *engine.Host) {
	var accepted matrix.Color
	_, err := color_picker.Show(host, color_picker.Config{
		Color:    matrix.ColorRed(),
		OnAccept: func(c matrix.Color) { accepted = c },
	})
	if err != nil {
		panic(err)
	}
	win := host.Window
	w, h := float32(win.Width()), float32(win.Height())
	scale := rendering.UIScale
	// Probe the visible, centered overlay independently of the UI hit test.
	em := 14 * scale
	width := max(w/2, 34*em) - 10*scale
	height := max(h/2, 18*em) - 10*scale
	left, top := (w-width)/2, (h-height)/2
	fieldWidth, fieldHeight := width*0.6, height-3*em
	fieldY := top + 3*em
	move := func(frame int, x, y float32) {
		host.RunAfterFrames(frame, func() { win.Mouse.SetPosition(x, y, w, h) })
	}
	press := func(frame int) {
		host.RunAfterFrames(frame, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	}
	release := func(frame int) {
		host.RunAfterFrames(frame, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}

	// Clicking the hue strip without moving while pressed must immediately
	// change the red preview to green.
	move(10, left+fieldWidth/3, top+1.5*em)
	press(13)
	release(16)
	host.RunAfterFrames(20, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		pixel := img.RGBAAt(int(left+width*0.8), int(top+12.5*em))
		if pixel.G < 245 || pixel.R > 10 || pixel.B > 10 {
			panic(fmt.Errorf("hue click did not turn the preview green: %v", pixel))
		}
	})

	// Drag diagonally and check the visible marker before releasing.
	x, y := left+fieldWidth*0.25, fieldY+fieldHeight*0.55
	move(22, left+fieldWidth*0.7, fieldY+fieldHeight*0.2)
	press(25)
	move(30, x, y)
	host.RunAfterFrames(35, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		// A horizontal and a vertical scan must both cross the black border
		// on either side of the pointer, inside the green gradient.
		for _, dir := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			found := false
			for d := 1; d <= int(0.4*em)+1; d++ {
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
	move(40, left+width-3.75*em, top+height-2.125*em)
	press(43)
	release(46)
	host.RunAfterFrames(51, func() {
		// The picker uses the 8-bit RGB values displayed in its inputs.
		want := matrix.Color8{28, 114, 28, 255}
		if got := accepted.AsColor8(); got != want {
			panic(fmt.Errorf("accepted color %v, want %v", got, want))
		}
		os.Exit(0)
	})
}
