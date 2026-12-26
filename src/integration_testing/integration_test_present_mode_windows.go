// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/rendering"
)

func init() { tests["present-mode-restore"] = testPresentModeRestore }

// Exercise a real zero-size drawable. No successful swap is expected
// between minimizing the window and restoring it.
func testPresentModeRestore(host *engine.Host) {
	time.AfterFunc(40*time.Second, func() {
		fmt.Println("present-mode-restore timed out")
		os.Exit(1)
	})
	createRedSphere(host)
	show := windows.NewLazySystemDLL("user32.dll").NewProc("ShowWindow")
	hwnd := uintptr(host.Window.PlatformWindow())
	const minimize, restore = 6, 9
	host.RunAfterRender(func(_ *rendering.GPUDevice, _ engine.RenderFrame) {
		if s := host.PresentationStatus(); !s.Supported || s.Pending || s.Requested != display.PresentModeAuto {
			panic(fmt.Sprintf("unexpected default: %+v", s))
		}
		host.RunOnMainThread(func() {
			show.Call(hwnd, minimize)
			host.RunAfterFrames(3, func() {
				if !host.Window.IsMinimized() {
					panic("window did not minimize")
				}
				if err := host.SetPresentMode(display.PresentModeVSync); err != nil {
					panic(err)
				}
				host.RunAfterFrames(3, func() {
					if s := host.PresentationStatus(); !s.Pending || s.Requested != display.PresentModeVSync {
						panic(fmt.Sprintf("lost minimized request: %+v", s))
					}
					show.Call(hwnd, restore)
					host.RunAfterRender(func(d *rendering.GPUDevice, _ engine.RenderFrame) {
						want := display.PresentationFIFO
						if d.Backend() == rendering.BackendD3D12 {
							want = display.PresentationDXGIVSync
						}
						if s := host.PresentationStatus(); s.Pending || s.Active != want || s.LastError != nil {
							panic(fmt.Sprintf("restore failed: %+v", s))
						}
						fmt.Println("present-mode-restore passed")
						os.Exit(0)
					})
				})
			})
		})
	})
}
