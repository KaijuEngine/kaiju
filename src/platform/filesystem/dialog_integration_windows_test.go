package filesystem

import (
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Exercise the real modal dialogs only on an interactive test desktop. Scope
// cancellation to the dedicated test thread, never another application's UI.
func TestNativeDialogCancel(t *testing.T) {
	if os.Getenv("KAIJU_TEST_DIALOG") != "1" {
		t.Skip("requires a Windows desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	tid := windows.GetCurrentThreadId()
	user := windows.NewLazySystemDLL("user32.dll")
	enumerate := user.NewProc("EnumThreadWindows")
	className := user.NewProc("GetClassNameW")
	post := user.NewProc("PostMessageW")
	dismiss := windows.NewCallback(func(hwnd, unused uintptr) uintptr {
		var buf [64]uint16
		className.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if windows.UTF16ToString(buf[:]) == "#32770" {
			post.Call(hwnd, 0x0010, 0, 0)
		}
		return 1
	})
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				enumerate.Call(uintptr(tid), dismiss, 0)
			}
		}
	}()
	for _, save := range []bool{false, true} {
		cancelled := 0
		err := showFileDialog(save, os.TempDir(), "", nil, func(string) { t.Error("unexpected selection") }, func() { cancelled++ }, nil)
		if err != nil || cancelled != 1 {
			t.Fatalf("save=%t cancels=%d error=%v", save, cancelled, err)
		}
	}
}
