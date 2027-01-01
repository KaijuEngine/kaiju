//go:build !android

package windowing

import (
	"kaijuengine.com/platform/dynlib"
	"strings"
	"time"
	"unsafe"
)

type xClipboard struct {
	selection, targets, utf8, property, incr uintptr
	text                                     string
	outgoing                                 map[[2]uintptr]xTransfer
}
type xTransfer struct {
	target   uintptr
	data     string
	deadline time.Time
}

const xChunk = 128 * 1024

func (s *xWindow) initClipboard() {
	s.clipboard = xClipboard{selection: s.atom("CLIPBOARD"), targets: s.atom("TARGETS"), utf8: s.atom("UTF8_STRING"), property: s.atom("KAIJU_CLIPBOARD"), incr: s.atom("INCR"), outgoing: make(map[[2]uintptr]xTransfer)}
}
func (w *Window) copyToClipboard(text string) {
	if w.wayland() != nil {
		buf := append([]byte(text), 0)
		dynlib.Call1(sdl["SDL_SetClipboardText"], uintptr(unsafe.Pointer(&buf[0])))
		return
	}
	s := w.x11()
	s.clipboard.text = text
	dynlib.Call4(xlib["XSetSelectionOwner"], s.d, s.clipboard.selection, s.id, 0)
	s.flush()
}
func (s *xWindow) putText(win, prop, target uintptr, data string) {
	dynlib.Call8(xlib["XChangeProperty"], s.d, win, prop, target, 8, 0, uintptr(unsafe.Pointer(unsafe.StringData(data))), uintptr(len(data)))
}
func (s *xWindow) clipEvent(e *xEvent) bool {
	c := &s.clipboard
	switch uint32(e[0]) {
	case 28: // PropertyNotify, deletion acknowledges each INCR chunk.
		if uint32(e[7]) != 1 {
			return false
		}
		key := [2]uintptr{e[4], e[5]}
		if tr, ok := c.outgoing[key]; ok {
			n := min(len(tr.data), xChunk)
			s.putText(key[0], key[1], tr.target, tr.data[:n])
			if n == 0 {
				delete(c.outgoing, key)
			} else {
				tr.data = tr.data[n:]
				tr.deadline = time.Now().Add(5 * time.Second)
				c.outgoing[key] = tr
			}
			s.flush()
		}
		return true
	case 29: // SelectionClear
		if dynlib.Call2(xlib["XGetSelectionOwner"], s.d, c.selection) != s.id {
			c.text = ""
		}
		return true
	case 30: // SelectionRequest
		win, target, prop := e[5], e[7], e[8]
		if prop == 0 {
			prop = target
		}
		if e[6] != c.selection {
			prop = 0
		} else if target == c.targets {
			targets := [3]uintptr{c.targets, c.utf8, 31}
			dynlib.Call8(xlib["XChangeProperty"], s.d, win, prop, 4, 32, 0, uintptr(unsafe.Pointer(&targets)), 3)
		} else if target == c.utf8 || target == 31 {
			if len(c.text) > xChunk {
				size := uintptr(len(c.text))
				dynlib.Call3(xlib["XSelectInput"], s.d, win, 1<<22)
				c.outgoing[[2]uintptr{win, prop}] = xTransfer{target, c.text, time.Now().Add(5 * time.Second)}
				dynlib.Call8(xlib["XChangeProperty"], s.d, win, prop, c.incr, 32, 0, uintptr(unsafe.Pointer(&size)), 1)
			} else {
				s.putText(win, prop, target, c.text)
			}
		} else {
			prop = 0
		}
		reply := xEvent{0: 31, 3: s.d, 4: win, 5: e[6], 6: target, 7: prop, 8: e[9]}
		dynlib.Call5(xlib["XSendEvent"], s.d, win, 0, 0, uintptr(unsafe.Pointer(&reply)))
		s.flush()
		return true
	}
	return false
}

// Wait only for clipboard events. Input and resize events stay on the X queue.
func (w *Window) clipboardContents() string {
	if w.wayland() != nil {
		p := dynlib.Call0(sdl["SDL_GetClipboardText"])
		if p == 0 {
			return ""
		}
		defer dynlib.Call1(sdl["SDL_free"], p)
		return dynlib.String(nativePointer(p))
	}
	s := w.x11()
	c := &s.clipboard
	owner := dynlib.Call2(xlib["XGetSelectionOwner"], s.d, c.selection)
	if owner == 0 {
		return ""
	}
	for _, other := range activeWindows {
		if t := other.x11(); t != nil && t.id == owner {
			return t.clipboard.text
		}
	}
	if owner == s.id {
		return c.text
	}
	dynlib.Call6(xlib["XConvertSelection"], s.d, c.selection, c.utf8, c.property, s.id, 0)
	s.flush()
	var out strings.Builder
	var e xEvent
	kind := uintptr(31)
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if dynlib.Call3(xlib["XCheckTypedEvent"], s.d, kind, uintptr(unsafe.Pointer(&e))) == 0 {
			time.Sleep(time.Millisecond)
			continue
		}
		// A drop may also be waiting for SelectionNotify or INCR chunks.
		if w.dropEvent(&e) || s.scaleEvent(&e) || s.clipEvent(&e) {
			continue
		}
		if kind == 31 {
			if e[5] != c.selection {
				continue
			}
			if e[7] != c.property {
				return ""
			}
		} else if e[4] != s.id || e[5] != c.property || uint32(e[7]) != 0 {
			continue
		}
		typ, count, ok := s.readSelectionProperty(c.property, &out)
		if !ok {
			return ""
		}
		if typ == c.incr {
			kind = 28
			continue
		}
		if typ == 0 {
			continue
		}
		if kind == 31 || count == 0 {
			return out.String()
		}
	}
	return ""
}

// Reading with delete=True acknowledges each INCR chunk to the owner.
func (s *xWindow) readSelectionProperty(property uintptr, out *strings.Builder) (typ, count uintptr, ok bool) {
	var after uintptr
	var format int32
	var data unsafe.Pointer
	ret := dynlib.Call12(xlib["XGetWindowProperty"], s.d, s.id, property, 0, 1<<24, 1, 0,
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&format)),
		uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&after)),
		uintptr(unsafe.Pointer(&data)))
	if data != nil {
		defer dynlib.Call1(xlib["XFree"], uintptr(data))
	}
	if ret != 0 || after != 0 {
		return 0, 0, false
	}
	if typ == s.clipboard.incr {
		return typ, count, format == 32
	}
	if typ != 0 && format != 8 {
		return 0, 0, false
	}
	if data != nil && count > 0 {
		out.Write(unsafe.Slice((*byte)(data), count))
	}
	return typ, count, true
}
