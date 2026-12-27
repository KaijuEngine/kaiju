package win32

import (
	"unsafe"

	"kaijuengine.com/platform/hid"
)

const (
	wmPointerUpdate         = 0x0245
	wmPointerDown           = 0x0246
	wmPointerUp             = 0x0247
	wmPointerCaptureChanged = 0x024C
	pointerFlagCanceled     = 0x8000
	ptTouch                 = 2
)

var getMessageExtraInfo = user32.NewProc("GetMessageExtraInfo")

// MI_WP_SIGNATURE plus the touch bit. Do not filter pen or real mouse input.
func touchMouseMessage(extra uintptr) bool {
	return extra&0xffffff80 == 0xff515780
}

// Claim the complete WM_POINTER stream for direct contacts. Returning zero
// instead of forwarding to DefWindowProc prevents promotion to mouse clicks.
// Capture loss can arrive after GetPointerType stops recognizing the ID.
func (s *Window) touchMessage(msg, wp, lp uintptr) bool {
	id := uint16(wp)
	if msg == wmPointerDown {
		var kind uint32
		if pointerType.Find() != nil {
			return false
		}
		ok, _, _ := pointerType.Call(uintptr(id), uintptr(unsafe.Pointer(&kind)))
		if ok == 0 || kind != ptTouch {
			return false
		}
		if s.touches == nil {
			s.touches = make(map[uint16]bool)
		}
		s.touches[id] = true
	} else if !s.touches[id] {
		return false
	}
	pos := point{lowWord(lp), highWord(lp)}
	phase := hid.TouchActionCancel
	if msg != wmPointerCaptureChanged && (wp>>16)&pointerFlagCanceled == 0 {
		if ok, _, _ := procScreenToClient.Call(s.hwnd, uintptr(unsafe.Pointer(&pos))); ok != 0 {
			switch msg {
			case wmPointerDown:
				phase = hid.TouchActionDown
			case wmPointerUpdate:
				phase = hid.TouchActionMove
			case wmPointerUp:
				phase = hid.TouchActionUp
			}
		}
	}
	if phase == hid.TouchActionUp || phase == hid.TouchActionCancel {
		delete(s.touches, id)
	}
	s.push(Event{Kind: Touch, ContactID: id, ContactState: phase, X: pos.x, Y: pos.y})
	return true
}
