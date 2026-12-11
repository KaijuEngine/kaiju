package integration_testing

import (
	"log/slog"
	"runtime"
	"time"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/windowing"
)

// RunWindowOnlyTest is the -win32test startup path. It owns the message
// loop directly so window behavior can be checked before GPU or audio setup.
func RunWindowOnlyTest() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	win, err := windowing.New("Kaiju - Win32 window-only test", 1280, 720, 100, 100, assets.NewMockDB(nil), nil)
	if err != nil {
		panic(err)
	}
	defer win.Destroy()
	slog.Info("Window-only test started", "width", win.Width(), "height", win.Height(), "monitors", win.MonitorCount())
	for !win.IsClosed() && !win.IsCrashed() {
		win.Poll()
		win.EndUpdate()
		time.Sleep(time.Millisecond)
	}
	slog.Info("Window-only test closed")
}
