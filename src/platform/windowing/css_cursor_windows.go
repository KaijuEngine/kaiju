package windowing

import (
	"encoding/binary"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var cssUser32 = windows.NewLazySystemDLL("user32.dll")
var cssLoadCursor = cssUser32.NewProc("LoadCursorW")
var cssPostMessage = cssUser32.NewProc("PostMessageW")
var createIconFromResource = cssUser32.NewProc("CreateIconFromResourceEx")
var destroyCSSCursor = cssUser32.NewProc("DestroyCursor")

// A Win32 RT_CURSOR contains a hotspot, a bottom-up 32-bit DIB and an AND
// mask. Color.RGBA supplies the premultiplied channels expected by Windows.
func createCSSCursor(c *CSSCursor) uintptr {
	b := c.Pixels.Bounds()
	w, h := b.Dx(), b.Dy()
	maskStride := ((w + 31) / 32) * 4
	data := make([]byte, 44+w*h*4+maskStride*h)
	le := binary.LittleEndian
	le.PutUint16(data, uint16(c.HotX))
	le.PutUint16(data[2:], uint16(c.HotY))
	le.PutUint32(data[4:], 40)
	le.PutUint32(data[8:], uint32(w))
	le.PutUint32(data[12:], uint32(h*2))
	le.PutUint16(data[16:], 1)
	le.PutUint16(data[18:], 32)
	mask := data[44+w*h*4:]
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, blue, a := c.Pixels.At(b.Min.X+x, b.Min.Y+y).RGBA()
			at := 44 + ((h-1-y)*w+x)*4
			data[at], data[at+1], data[at+2], data[at+3] = byte(blue>>8), byte(g>>8), byte(r>>8), byte(a>>8)
			if a == 0 {
				mask[(h-1-y)*maskStride+x/8] |= 0x80 >> uint(x%8)
			}
		}
	}
	handle, _, _ := createIconFromResource.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, 0x30000, uintptr(w), uintptr(h), 0)
	runtime.KeepAlive(data)
	return handle
}

func init() {
	releaseCSSCursors = func(w *Window) {
		for _, h := range w.cssCursors {
			if h != 0 {
				destroyCSSCursor.Call(h)
			}
		}
		w.cssCursors = nil
	}
	applyPlatformCSSCursor = func(w *Window, c *CSSCursor) bool {
		if w.handle == nil {
			return false
		}
		var handle uintptr
		if c.Pixels != nil {
			if w.cssCursors == nil {
				w.cssCursors = make(map[string]uintptr)
			}
			var cached bool
			if handle, cached = w.cssCursors[c.CSS]; !cached {
				handle = createCSSCursor(c)
				w.cssCursors[c.CSS] = handle
			}
		} else {
			var resource uintptr
			switch c.Fallback {
			case "not-allowed":
				resource = 32648
			case "help":
				resource = 32651
			default:
				return false
			}
			handle, _, _ = cssLoadCursor.Call(0, resource)
		}
		if handle == 0 {
			return false
		}
		cssPostMessage.Call(uintptr(w.handle), 0x0401, 0, handle)
		return true
	}
}
