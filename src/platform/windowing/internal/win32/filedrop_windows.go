//go:build editor || filedrop

package win32

import (
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shell32 = windows.NewLazySystemDLL("shell32.dll")

// Cached function pointers: resolved lazily exactly once, never per call.
var (
	procDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	procDragQueryFileW  = shell32.NewProc("DragQueryFileW")
	procDragQueryPoint  = shell32.NewProc("DragQueryPoint")
	procDragFinish      = shell32.NewProc("DragFinish")
)

func (s *Window) SetFileDropEnabled(enabled bool, onDrop func(x, y int, paths []string)) {
	if s != nil {
		s.onDrop = onDrop
		enabledValue := uintptr(0)
		if enabled {
			enabledValue = 1
		}
		postMessage(s.hwnd, uwmSetFileDrop, enabledValue, 0)
	}
}

func init() {
	fileDropWndProc = func(s *Window, msg, wParam, lParam uintptr) (uintptr, bool) {
		switch msg {
		case uwmSetFileDrop:
			procDragAcceptFiles.Call(s.hwnd, wParam)
			return 0, true
		case wmDropFiles:
			s.processFileDrop(wParam)
			return 0, true
		}
		return 0, false
	}
}

func (s *Window) processFileDrop(hDrop uintptr) {
	fileCount, _, _ := procDragQueryFileW.Call(hDrop, 0xFFFFFFFF, 0, 0)
	var pt point
	procDragQueryPoint.Call(hDrop, uintptr(unsafe.Pointer(&pt)))
	if fileCount == 0 {
		procDragFinish.Call(hDrop)
		return
	}
	paths := make([]string, 0, fileCount)
	for i := uintptr(0); i < fileCount; i++ {
		wideLen, _, _ := procDragQueryFileW.Call(hDrop, i, 0, 0)
		if wideLen == 0 {
			continue
		}
		widePath := make([]uint16, wideLen+1)
		if n, _, _ := procDragQueryFileW.Call(hDrop, i,
			uintptr(unsafe.Pointer(&widePath[0])), wideLen+1); n > 0 {
			// utf16.Decode handles surrogate pairs, matching the C
			// backend's WideCharToMultiByte(CP_UTF8) conversion.
			paths = append(paths, string(utf16.Decode(widePath[:n])))
		}
	}
	if s.onDrop != nil && len(paths) > 0 {
		s.onDrop(int(pt.x), int(pt.y), paths)
	}
	procDragFinish.Call(hDrop)
}
