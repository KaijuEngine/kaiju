package win32

import (
	"runtime"
	"testing"
)

func TestWindowedStyleRestored(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, err := New("window style", 320, 240, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	orig := getWindowLongW(w.hwnd, gwlStyle)
	w.SetFullscreen()
	if getWindowLongW(w.hwnd, gwlStyle)&uint32(wsCaption|wsThickFrame) != 0 {
		t.Fatal("fullscreen kept window decorations")
	}
	w.SetWindowed(320, 240)
	if getWindowLongW(w.hwnd, gwlStyle) != orig {
		t.Fatal("windowed style was not restored")
	}
}
