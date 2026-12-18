// Package jumplist implements Windows shell integration for the editor.
package jumplist

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	setProp         = user32.NewProc("SetPropW")
	removeProp      = user32.NewProc("RemovePropW")
	getProp         = user32.NewProc("GetPropW")
	findWindowEx    = user32.NewProc("FindWindowExW")
	isIconic        = user32.NewProc("IsIconic")
	showWindowAsync = user32.NewProc("ShowWindowAsync")
	setForeground   = user32.NewProc("SetForegroundWindow")
	flashWindowEx   = user32.NewProc("FlashWindowEx")
)

func projectKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToUpper(filepath.Clean(path)))))
}

func windowProperty(path string) *uint16 {
	return windows.StringToUTF16Ptr("Kaiju.Editor.Project." + projectKey(path))
}

// MarkWindow identifies the owner without relying on the project display name.
// The property data is just a sentinel, never a Go pointer.
func MarkWindow(hwnd uintptr, path string) (func(), error) {
	name := windowProperty(path)
	ok, _, err := setProp.Call(hwnd, uintptr(unsafe.Pointer(name)), 1)
	if ok == 0 {
		return nil, err
	}
	return func() { removeProp.Call(hwnd, uintptr(unsafe.Pointer(name))) }, nil
}

func projectWindow(path string) uintptr {
	name := windowProperty(path)
	var hwnd uintptr
	for {
		hwnd, _, _ = findWindowEx.Call(0, hwnd, 0, 0)
		if hwnd == 0 {
			return 0
		}
		value, _, _ := getProp.Call(hwnd, uintptr(unsafe.Pointer(name)))
		if value == 1 {
			return hwnd
		}
	}
}

// Activate runs in the shell-launched process before a second window is made.
func Activate(path string) bool {
	hwnd := projectWindow(path)
	if hwnd == 0 {
		return false
	}
	if minimized, _, _ := isIconic.Call(hwnd); minimized != 0 {
		showWindowAsync.Call(hwnd, windows.SW_RESTORE)
	}
	if ok, _, _ := setForeground.Call(hwnd); ok == 0 {
		if !windows.IsWindow(windows.HWND(hwnd)) {
			return false
		}
		// Windows may deny foreground activation. Request attention instead.
		const flashTray = 2
		info := struct {
			size                  uint32
			hwnd                  uintptr
			flags, count, timeout uint32
		}{hwnd: hwnd, flags: flashTray, count: 3}
		info.size = uint32(unsafe.Sizeof(info))
		flashWindowEx.Call(uintptr(unsafe.Pointer(&info)))
	}
	return true
}
