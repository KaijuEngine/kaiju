//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/hid"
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
	scale := host.UIScale()
	left, top := w/2-422*scale, h/2-290*scale
	navY := top + 107*scale
	rowY := top + 204*scale
	click := func(frame int, x, y float32) {
		host.RunAfterFrames(frame, func() { win.Mouse.SetPosition(x, y, w, h) })
		host.RunAfterFrames(frame+3, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+5, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	click(10, left+102*scale, navY)          // Up
	click(21, left+275*scale, rowY)          // First folder
	click(34, left+761*scale, top+543*scale) // Select
	host.RunAfterFrames(36, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_file_browser.png"); err != nil {
			panic(err)
		}
		for i, offset := range []float32{36, 69, 102, 672, 721} {
			x, y, r := int(left+offset*scale), int(navY), int(10*scale)
			// The center band must intersect the icon, including for square icon fonts.
			if !stageTrayHasInk(img, image.Rect(x-r, y-int(2*scale), x+r, y+int(2*scale))) {
				panic(fmt.Errorf("missing file browser toolbar icon %d at %d,%d", i, x, y))
			}
		}
		// A single click must leave the folder highlighted, even when the
		// first click arrives within the double-click interval after launch.
		y := int(rowY)
		if p := img.RGBAAt(int(left+485*scale), y); p.R != 0x4e || p.G != 0x32 || p.B != 0x2c {
			panic("first folder was not highlighted after a single click")
		}
		if !stageTrayHasInk(img, image.Rect(int(left+244*scale), y-int(10*scale), int(left+344*scale), y+int(10*scale))) {
			panic("selected folder name missing")
		}
	})
	host.RunAfterFrames(45, func() {
		if len(selected) != 1 || filepath.Dir(selected[0]) != filepath.Dir(start) || selected[0] == start {
			panic(fmt.Errorf("expected a sibling folder after navigating up and selecting the first row, got %v", selected))
		}
		selected = nil
		start, err = filepath.Abs(filepath.Join("src", "editor", "editor_embedded_content", "editor_content", "editor", "ui", "overlay"))
		if err != nil {
			panic(err)
		}
		_, err = file_browser.Show(host, file_browser.Config{
			OnlyFiles: true, MultiSelect: true, StartingPath: start, ExtFilter: []string{".html"},
			OnConfirm: func(paths []string) { selected = paths },
		})
		if err != nil {
			panic(err)
		}
	})
	click(56, left+275*scale, rowY)
	host.RunAfterFrames(65, func() { win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftShift) })
	click(67, left+275*scale, rowY+39*scale)
	host.RunAfterFrames(75, func() { win.Keyboard.SetKeyUp(hid.KeyboardKeyLeftShift) })
	click(78, left+741*scale, top+162*scale) // Sort by modification time.
	host.RunAfterFrames(80, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		for i := range 2 {
			if p := img.RGBAAt(int(left+485*scale), int(rowY+float32(i)*39*scale)); p.R != 0x4e || p.G != 0x32 || p.B != 0x2c {
				panic("shift selection should highlight both files")
			}
		}
		if err := writeScreenshotImage(img, "integration_test_file_picker.png"); err != nil {
			panic(err)
		}
	})
	click(92, left+761*scale, top+543*scale)
	host.RunAfterFrames(105, func() {
		if len(selected) != 2 || !slices.Contains(selected, filepath.Join(start, "action_palette.go.html")) || !slices.Contains(selected, filepath.Join(start, "color_picker_overlay.go.html")) {
			panic(fmt.Errorf("sorting changed the selected files: %v", selected))
		}
		selected = nil
		_, err = file_browser.Show(host, file_browser.Config{
			OnlyFolders: true, StartingPath: start,
			OnConfirm: func(paths []string) { selected = paths },
		})
		if err != nil {
			panic(err)
		}
	})
	// Exercise a complete shortcut in one frame and enter a relative path.
	editPath := func() {
		modifier := hid.KeyboardKeyLeftCtrl
		if runtime.GOOS == "darwin" {
			modifier = hid.KeyboardKeyLeftMeta
		}
		win.Keyboard.SetKeyDown(modifier)
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyL)
		win.Keyboard.SetKeyUp(modifier)
	}
	host.RunAfterFrames(107, editPath)
	host.RunAfterFrames(111, func() { win.Keyboard.SetKeyDown(hid.KeyboardKeyEscape) })
	host.RunAfterFrames(113, func() { win.Keyboard.SetKeyUp(hid.KeyboardKeyEscape) })
	host.RunAfterFrames(116, editPath)
	host.RunAfterFrames(121, func() {
		for _, key := range []hid.KeyboardKey{hid.KeyboardKeyS, hid.KeyboardKeyR, hid.KeyboardKeyC} {
			win.Keyboard.SetKeyDownUp(key)
		}
	})
	host.RunAfterFrames(124, func() { win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter) })
	click(135, left+761*scale, top+543*scale)
	host.RunAfterFrames(147, func() {
		if !slices.Equal(selected, []string{"src"}) {
			panic(fmt.Errorf("expected current folder after path entry, got %v", selected))
		}
		os.Exit(0)
	})
}
