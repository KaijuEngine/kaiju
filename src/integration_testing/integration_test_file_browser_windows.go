//go:build editor

package integration_testing

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/hid"
)

func init() {
	tests["file-browser-system"] = func(host *engine.Host) {
		// Launch can run on a different goroutine than the window's message pump.
		host.RunNextFrame(func() { testSystemBrowser(host) })
	}
}

type pickerEditor struct{ settings editor_settings.Settings }

func (ed *pickerEditor) Settings() *editor_settings.Settings { return &ed.settings }

// Respond only to this test's named dialogs on the engine's own window thread.
func testSystemBrowser(host *engine.Host) {
	cleanup := isolateEditorSettings()
	const title = "Kaiju system browser test"
	tid := windows.GetCurrentThreadId()
	user := windows.NewLazySystemDLL("user32.dll")
	enumerate := user.NewProc("EnumThreadWindows")
	getTitle := user.NewProc("GetWindowTextW")
	post := user.NewProc("PostMessageW")
	var dismissed, accept atomic.Bool
	dismiss := windows.NewCallback(func(hwnd, unused uintptr) uintptr {
		var buf [64]uint16
		getTitle.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if windows.UTF16ToString(buf[:]) == title {
			dismissed.Store(true)
			if accept.Load() {
				post.Call(hwnd, 0x0111, 1, 0) // WM_COMMAND, IDOK (current folder)
			} else {
				post.Call(hwnd, 0x0010, 0, 0)
			}
		}
		return 1
	})
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		timeout := time.After(20 * time.Second)
		for {
			select {
			case <-ticker.C:
				enumerate.Call(uintptr(tid), dismiss, 0)
			case <-timeout:
				panic("timed out waiting for system browser")
			}
		}
	}()

	ed := &pickerEditor{}
	host.SetGame(ed)
	start := filepath.Join("src", "editor", "editor_overlay", "file_browser")
	var selected []string
	cancels := 0
	config := file_browser.Config{
		Title: title, OnlyFolders: true, StartingPath: start,
		OnConfirm: func(paths []string) { selected = paths },
		OnCancel:  func() { cancels++ },
	}
	if fb, err := file_browser.Show(host, config); err != nil || fb == nil {
		panic("expected Kaiju browser")
	}
	win := host.Window
	w, h := float32(win.Width()), float32(win.Height())
	scale := host.UIScale()
	click := func(frame int, x, y float32) {
		host.RunAfterFrames(frame, func() { win.Mouse.SetPosition(w/2+(x-422)*scale, h/2+(y-260)*scale, w, h) })
		host.RunAfterFrames(frame+3, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+5, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	click(10, 70, 50)   // Navigate up.
	click(21, 275, 107) // Select a sibling folder.
	click(34, 750, 16)  // Open the system picker and cancel.
	host.RunAfterFrames(50, func() {
		if !dismissed.Swap(false) || len(selected) != 0 || cancels != 0 {
			panic("nested cancellation escaped the overlay")
		}
	})
	click(54, 780, 500)
	host.RunAfterFrames(68, func() {
		if !slices.Equal(selected, []string{filepath.Join(filepath.Dir(start), "action_palette")}) || cancels != 0 {
			panic("selection or navigation lost after cancellation")
		}
		ed.settings.UseSystemFileBrowser = true
		win.EnableRawMouseInput()
		win.LockCursorCenter()
		if fb, err := file_browser.Show(host, config); err != nil || fb != nil {
			panic("expected direct native dialog")
		}
	})
	host.RunAfterFrames(82, func() {
		if !dismissed.Load() || cancels != 1 || !win.IsCursorLocked() || !win.IsRawMouseEnabled() {
			panic("direct cancellation did not restore input")
		}
		win.UnlockCursor()
		win.DisableRawMouseInput()
		config.OnlyFolders = false
		config.MultiSelect = true
		if fb, err := file_browser.Show(host, config); err != nil || fb == nil {
			panic("expected mixed selection to use Kaiju")
		}
	})
	click(92, 750, 16)
	host.RunAfterFrames(104, func() {
		if !context_menu.IsOpen() {
			panic("expected separate system file and folder actions")
		}
	})
	click(108, 320, 30) // Dismiss the menu, then cancel the Kaiju overlay from the keyboard.
	host.RunAfterFrames(121, func() { win.Keyboard.SetKeyDown(hid.KeyboardKeyEscape) })
	host.RunAfterFrames(123, func() { win.Keyboard.SetKeyUp(hid.KeyboardKeyEscape) })
	var background []byte
	host.RunAfterFrames(130, func() {
		if context_menu.IsOpen() || cancels != 2 {
			panic("Kaiju keyboard focus was not restored")
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		background = img.Pix
		// Open folder from Kaiju, then accept the nested system dialog.
		// The callback alone cannot tell us whether the paused browser is
		// still drawn over the project.
		accept.Store(true)
		ed.settings.UseSystemFileBrowser = false
		selected = nil
		config.OnlyFolders, config.MultiSelect = true, false
		if fb, err := file_browser.Show(host, config); err != nil || fb == nil {
			panic("expected Kaiju folder browser")
		}
	})
	click(142, 750, 16)
	host.RunAfterFrames(162, func() {
		want, err := filepath.Abs(start)
		if err != nil || !slices.Equal(selected, []string{want}) || cancels != 2 {
			panic("nested dialog did not return the selected folder")
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if !bytes.Equal(background, img.Pix) {
			panic("Kaiju browser still visible after accepting a system folder")
		}
		cleanup()
		os.Exit(0)
	})
}
