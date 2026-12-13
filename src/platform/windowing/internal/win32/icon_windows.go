package win32

import (
	"encoding/binary"
	"image"
	"runtime"
	"syscall"
	"unsafe"
)

var createIconFromResource = user32.NewProc("CreateIconFromResourceEx")
var procDestroyIcon = user32.NewProc("DestroyIcon")
var procDestroyCursor = user32.NewProc("DestroyCursor")

// A Win32 RT_CURSOR contains a hotspot, a bottom-up 32-bit DIB and an AND
// mask. Color.RGBA supplies the premultiplied channels expected by Windows.
func CreateCursor(pixels image.Image, hotX, hotY int) uintptr {
	return createImageHandle(pixels, hotX, hotY, false)
}

func createImageHandle(pixels image.Image, hotX, hotY int, icon bool) uintptr {
	b := pixels.Bounds()
	if b.Empty() {
		return 0
	}
	w, h := b.Dx(), b.Dy()
	maskStride := ((w + 31) / 32) * 4
	data := make([]byte, 44+w*h*4+maskStride*h)
	le := binary.LittleEndian
	le.PutUint16(data, uint16(hotX))
	le.PutUint16(data[2:], uint16(hotY))
	le.PutUint32(data[4:], 40)
	le.PutUint32(data[8:], uint32(w))
	le.PutUint32(data[12:], uint32(h*2))
	le.PutUint16(data[16:], 1)
	le.PutUint16(data[18:], 32)
	mask := data[44+w*h*4:]
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, blue, a := pixels.At(b.Min.X+x, b.Min.Y+y).RGBA()
			at := 44 + ((h-1-y)*w+x)*4
			data[at], data[at+1], data[at+2], data[at+3] = byte(blue>>8), byte(g>>8), byte(r>>8), byte(a>>8)
			if a == 0 {
				mask[(h-1-y)*maskStride+x/8] |= 0x80 >> uint(x%8)
			}
		}
	}
	var isIcon uintptr
	if icon {
		data = data[4:]
		isIcon = 1
	}
	handle, _, _ := createIconFromResource.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), isIcon, 0x30000, uintptr(w), uintptr(h), 0)
	runtime.KeepAlive(data)
	return handle
}

func DestroyCursor(cursor uintptr) { procDestroyCursor.Call(cursor) }

func (s *Window) SetIcon(img image.Image) {
	if s == nil {
		return
	}
	icon := createImageHandle(img, 0, 0, true)
	if icon == 0 {
		return
	}
	const wmSetIcon = 0x0080
	// Both slots share a single owned HICON. The class default is shared
	// with the system and must never be destroyed here.
	procSendMessageW.Call(s.hwnd, wmSetIcon, 1, icon)
	procSendMessageW.Call(s.hwnd, wmSetIcon, 0, icon)
	if s.icon != 0 {
		procDestroyIcon.Call(s.icon)
	}
	s.icon = icon
}

func (s *Window) SetCursorHandle(cursor uintptr) {
	if s != nil {
		postMessage(s.hwnd, uwmSetCursor, 0, cursor)
	}
}

func LoadSharedCursor(resource uintptr) uintptr {
	handle, _, _ := syscall.SyscallN(procLoadCursorW.Addr(), 0, resource)
	return handle
}
