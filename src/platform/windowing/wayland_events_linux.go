//go:build !android

package windowing

import (
	"math"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/platform/hid"
)

// SDL3 SDL_Event has a common header, followed by a tagged union padded
// to 128 bytes. Use the window ID only for window-scoped events. SDL
// owns drop strings until the next event pump.
type sdlEvent struct {
	kind, reserved uint32
	timestamp      uint64
	window         uint32
	data           [27]uint32
}

const (
	sdlQuit             = 0x100
	sdlWindowResized    = 0x206
	sdlPixelSizeChanged = 0x207
	sdlMinimized        = 0x209
	sdlRestored         = 0x20b
	sdlMouseEnter       = 0x20c
	sdlFocusGained      = 0x20e
	sdlFocusLost        = 0x20f
	sdlCloseRequested   = 0x210
	sdlDisplayChanged   = 0x213
	sdlScaleChanged     = 0x214
	sdlEnterFullscreen  = 0x217
	sdlLeaveFullscreen  = 0x218
	sdlKeyDown          = 0x300
	sdlKeyUp            = 0x301
	sdlMotion           = 0x400
	sdlButtonDown       = 0x401
	sdlButtonUp         = 0x402
	sdlWheel            = 0x403
	sdlFingerDown       = 0x700
	sdlFingerUp         = 0x701
	sdlFingerMotion     = 0x702
	sdlFingerCancel     = 0x703
	sdlPinchBegin       = 0x710
	sdlPinchUpdate      = 0x711
	sdlPinchEnd         = 0x712
	sdlDropFile         = 0x1000
	sdlDropBegin        = 0x1002
	sdlDropComplete     = 0x1003
)

// Most events start with a window ID. SDL_TouchFingerEvent puts it
// after pressure and SDL_PinchFingerEvent puts it after the scale.
func (e *sdlEvent) windowID() uint32 {
	switch e.kind {
	case sdlFingerDown, sdlFingerUp, sdlFingerMotion, sdlFingerCancel:
		return e.data[8]
	case sdlPinchBegin, sdlPinchUpdate, sdlPinchEnd:
		return e.data[0]
	}
	return e.window
}

// SDL shares one queue across windows. A callback can close a window or
// bring it to the front of activeWindows while processing an event.
func (wl *waylandWindow) poll(w *Window) {
	wl.flushCursor(false)
	e := &wl.eventBuffer
	for !w.isDestroyed && uint8(dynlib.Call1(sdl["SDL_PollEvent"], uintptr(unsafe.Pointer(e)))) != 0 {
		if e.kind == sdlQuit {
			for _, target := range slices.Clone(activeWindows) {
				if !target.isDestroyed && !target.isClosed && target.wayland() != nil {
					target.RequestClose()
				}
			}
			continue
		}
		// Display events can affect the monitor list of every window.
		if e.kind >= 0x151 && e.kind <= 0x158 {
			for _, target := range activeWindows {
				if other := target.wayland(); other != nil {
					other.monitors = nil
				}
			}
			continue
		}
		id := e.windowID()
		for _, target := range activeWindows {
			other := target.wayland()
			if other != nil && other.number == id && !target.isDestroyed && !target.isClosed {
				other.event(target, e)
				break
			}
		}
	}
}

func (wl *waylandWindow) point(x, y uint32) (int32, int32) {
	return int32(math.Floor(float64(math.Float32frombits(x) * wl.sx))), int32(math.Floor(float64(math.Float32frombits(y) * wl.sy)))
}

func (wl *waylandWindow) event(w *Window, e *sdlEvent) {
	d := &e.data
	switch e.kind {
	case sdlWindowResized, sdlPixelSizeChanged, sdlRestored, sdlScaleChanged, sdlDisplayChanged:
		wl.refreshSize(w, false)
	case sdlEnterFullscreen, sdlLeaveFullscreen:
		w.isFullScreen = e.kind == sdlEnterFullscreen
	case sdlMinimized:
		w.processWindowResizeEvent(&WindowResizeEvent{})
		w.resizedFromNativeAPI = true
	case sdlMouseEnter:
		wl.flushCursor(true)
	case sdlFocusGained:
		w.becameActive()
	case sdlFocusLost:
		w.ReleaseCursor()
		w.becameInactive()
	case sdlCloseRequested:
		w.RequestClose()
	case sdlKeyDown, sdlKeyUp:
		// SDL_KeyboardEvent includes the keyboard ID before the scancode.
		key := waylandKey(d[1], d[2])
		if key == hid.KeyBoardKeyInvalid {
			return
		}
		action := windowEventButtonTypeDown
		if e.kind == sdlKeyUp {
			action = windowEventButtonTypeUp
		}
		w.processKey(key, action)
	case sdlMotion:
		if w.cursorLocked && !w.scriptedInput {
			w.Mouse.SetMoveDelta(math.Float32frombits(d[4])*wl.sx, -math.Float32frombits(d[5])*wl.sy)
		} else {
			x, y := wl.point(d[2], d[3])
			w.processMouseMoveEvent(&MouseMoveWindowEvent{x, y})
		}
	case sdlButtonDown, sdlButtonUp:
		button := int32(uint8(d[1]))
		if button < 1 || button > 5 {
			return
		}
		action := windowEventButtonTypeDown
		if e.kind == sdlButtonUp {
			action = windowEventButtonTypeUp
		}
		x, y := wl.point(d[2], d[3])
		w.processMouseButtonEvent(&MouseButtonWindowEvent{button - 1, action, x, y})
	case sdlWheel:
		dx, dy := math.Float32frombits(d[1]), math.Float32frombits(d[2])
		if d[3] == 1 {
			dx, dy = -dx, -dy
		}
		w.processScroll(dx, dy)
	case sdlFingerDown, sdlFingerUp, sdlFingerMotion, sdlFingerCancel:
		// SDL_FingerID is unique for the lifetime of the contact.
		id := *(*int64)(unsafe.Pointer(&d[1]))
		phase := [...]hid.TouchAction{hid.TouchActionDown, hid.TouchActionUp, hid.TouchActionMove, hid.TouchActionCancel}[e.kind-sdlFingerDown]
		w.directTouch(id, phase, math.Float32frombits(d[3])*float32(w.width), math.Float32frombits(d[4])*float32(w.height))
	case sdlPinchBegin, sdlPinchUpdate, sdlPinchEnd:
		phase := [...]hid.GesturePhase{hid.GestureBegin, hid.GestureUpdate, hid.GestureEnd}[e.kind-sdlPinchBegin]
		scale := matrix.Float(1)
		if phase == hid.GestureUpdate {
			scale = matrix.Float(math.Float32frombits(e.window))
		}
		w.nativeGesture(hid.GestureEvent{Phase: phase, Fields: hid.GesturePinch, Scale: scale}, matrix.Vec2{})
	case sdlDropBegin, sdlDropFile, sdlDropComplete:
		wl.drop(w, e)
	}
}

func (wl *waylandWindow) warp(x, y int) {
	px, py := float32(x)/wl.sx, float32(y)/wl.sy
	dynlib.CallFloats(sdl["SDL_WarpMouseInWindow"], wl.id, uintptr(math.Float32bits(px)), uintptr(math.Float32bits(py)), 0)
}

func (wl *waylandWindow) grab(on bool) {
	if on == wl.grabbed {
		return
	}
	var enable uintptr
	if on {
		enable = 1
	}
	if uint8(dynlib.Call2(sdl["SDL_SetWindowMouseGrab"], wl.id, enable)) != 0 {
		wl.grabbed = on
	}
}

var systemCursor = map[string]uintptr{
	"arrow": 0, "xterm": 1, "sb_h_double_arrow": 7, "sb_v_double_arrow": 8, "sizing": 9, "hand2": 11,
}

func (wl *waylandWindow) flushCursor(entered bool) {
	wl.cursorMu.Lock()
	name, hidden := wl.requestedCursor, wl.requestedHidden
	wl.cursorMu.Unlock()
	if !entered && wl.hidden == hidden && (hidden || wl.cursor == name) {
		return
	}
	// SDL's cursor belongs to the mouse focus, including when a second
	// window polls the queue or requests a cursor change in the background.
	if focus := dynlib.Call0(sdl["SDL_GetMouseFocus"]); focus != 0 && focus != wl.id {
		return
	}
	if entered || wl.hidden != hidden {
		if hidden {
			dynlib.Call0(sdl["SDL_HideCursor"])
		} else {
			dynlib.Call0(sdl["SDL_ShowCursor"])
		}
		wl.hidden = hidden
	}
	if hidden || (!entered && wl.cursor == name) {
		return
	}
	c, ok := wl.cursors[name]
	if !ok {
		c = dynlib.Call1(sdl["SDL_CreateSystemCursor"], systemCursor[name])
		wl.cursors[name] = c
	}
	if c != 0 {
		dynlib.Call1(sdl["SDL_SetCursor"], c)
	}
	wl.cursor = name
}

// SDL scancodes follow the USB usage page. For printable keys use the
// active layout when possible, as XkbKeycodeToKeysym does on X11.
func waylandKey(scan, symbol uint32) hid.KeyboardKey {
	if symbol >= 32 && symbol <= 126 && scan < 84 {
		if symbol >= 'A' && symbol <= 'Z' {
			symbol += 'a' - 'A'
		}
		if key := hid.ToKeyboardKey(int(symbol)); key != hid.KeyBoardKeyInvalid {
			return key
		}
	}
	switch {
	case scan >= 4 && scan <= 29:
		return hid.KeyboardKeyA + int(scan-4)
	case scan >= 30 && scan <= 38:
		return hid.KeyboardKey1 + int(scan-30)
	case scan >= 58 && scan <= 69:
		return hid.KeyboardKeyF1 + int(scan-58)
	case scan >= 89 && scan <= 97:
		return hid.KeyboardNumKey1 + int(scan-89)
	}
	if key, ok := waylandSpecial[scan]; ok {
		return key
	}
	return hid.KeyBoardKeyInvalid
}

var waylandSpecial = map[uint32]hid.KeyboardKey{
	39: hid.KeyboardKey0, 40: hid.KeyboardKeyEnter, 41: hid.KeyboardKeyEscape, 42: hid.KeyboardKeyBackspace,
	43: hid.KeyboardKeyTab, 44: hid.KeyboardKeySpace, 45: hid.KeyboardKeyMinus, 46: hid.KeyboardKeyEqual,
	47: hid.KeyboardKeyOpenBracket, 48: hid.KeyboardKeyCloseBracket, 49: hid.KeyboardKeyBackSlash,
	51: hid.KeyboardKeySemicolon, 52: hid.KeyboardKeyQuote, 53: hid.KeyboardKeyBackQuote, 54: hid.KeyboardKeyComma,
	55: hid.KeyboardKeyPeriod, 56: hid.KeyboardKeyForwardSlash, 57: hid.KeyboardKeyCapsLock,
	70: hid.KeyboardKeyPrintScreen, 71: hid.KeyboardKeyScrollLock, 72: hid.KeyboardKeyPause,
	73: hid.KeyboardKeyInsert, 74: hid.KeyboardKeyHome, 75: hid.KeyboardKeyPageUp, 76: hid.KeyboardKeyDelete,
	77: hid.KeyboardKeyEnd, 78: hid.KeyboardKeyPageDown, 79: hid.KeyboardKeyRight, 80: hid.KeyboardKeyLeft,
	81: hid.KeyboardKeyDown, 82: hid.KeyboardKeyUp, 83: hid.KeyboardKeyNumLock, 84: hid.KeyboardNumKeyDivide,
	85: hid.KeyboardNumKeyMultiply, 86: hid.KeyboardNumKeySubtract, 87: hid.KeyboardNumKeyAdd,
	88: hid.KeyboardKeyReturn, 98: hid.KeyboardNumKey0, 99: hid.KeyboardNumKeyPeriod,
	224: hid.KeyboardKeyLeftCtrl, 225: hid.KeyboardKeyLeftShift, 226: hid.KeyboardKeyLeftAlt, 227: hid.KeyboardKeyLeftMeta,
	228: hid.KeyboardKeyRightCtrl, 229: hid.KeyboardKeyRightShift, 230: hid.KeyboardKeyRightAlt, 231: hid.KeyboardKeyRightMeta,
}
