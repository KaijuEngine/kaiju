//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() { tests["file-browser"] = testFileBrowser }

func testFileBrowser(host *engine.Host) {
	start := filepath.Join("src", "editor", "editor_overlay", "file_browser")
	var selected []string
	_, err := file_browser.Show(host, file_browser.Config{
		OnlyFolders:  true,
		StartingPath: start,
		OnConfirm:    func(paths []string) { selected = paths },
	})
	if err != nil {
		panic(err)
	}

	win := host.Window
	w, h := float32(win.Width()), float32(win.Height())
	scale := rendering.UIScale
	// Master centers the dialog at 75% of the viewport, with a 5px border
	// and a 20% sidebar. Probe the expected controls independently of layout.
	left := w/8 + 5*scale + (w*0.75-10*scale)*0.2
	navY := h/8 + (5+28+17.5)*scale
	iconX := func(i int) float32 { return left + (float32(i)+0.5)*38.5*scale }
	click := func(frame int, x, y float32) {
		host.RunAfterFrames(frame, func() { win.Mouse.SetPosition(x, y, w, h) })
		host.RunAfterFrames(frame+3, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+5, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	click(10, iconX(2), navY)                     // Up
	click(21, left+60*scale, navY+36*scale)       // First folder
	click(34, w*0.875-52*scale, h*0.875-22*scale) // Select
	host.RunAfterFrames(36, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_file_browser.png"); err != nil {
			panic(err)
		}
		for i := range 5 {
			x, y, r := int(iconX(i)), int(navY), int(10*scale)
			if !stageTrayHasInk(img, image.Rect(x-r, y-r, x+r, y+r)) {
				panic(fmt.Errorf("missing file browser toolbar icon %d at %d,%d", i, x, y))
			}
		}
		// A single click must leave the folder highlighted, even when the
		// first click arrives within the double-click interval after launch.
		rowY := int(navY + 36*scale)
		if !selectAccent(img.RGBAAt(int(w*0.75), rowY)) {
			panic("first folder was not highlighted after a single click")
		}
		if !stageTrayHasInk(img, image.Rect(int(left+36*scale), rowY-int(10*scale), int(left+100*scale), rowY+int(10*scale))) {
			panic("selected folder name missing")
		}
	})
	host.RunAfterFrames(45, func() {
		if len(selected) != 1 || filepath.Dir(selected[0]) != filepath.Dir(start) || selected[0] == start {
			panic(fmt.Errorf("expected a sibling folder after navigating up and selecting the first row, got %v", selected))
		}
		os.Exit(0)
	})
}
