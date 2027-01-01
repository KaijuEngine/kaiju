//go:build !android

package windowing

import (
	"math"
	"unsafe"

	"golang.org/x/sys/unix"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/platform/hid"
)

func (wl *waylandWindow) setupSeat() {
	if wl.seat == 0 {
		return
	}
	if wl.device == 0 {
		wl.device = wl.makeProxy(wl.globals["wl_data_device_manager"], 1, "wl_data_device", wl.seat)
	}
	if wl.pointer != 0 {
		if wl.relative == 0 {
			wl.relative = wl.makeProxy(wl.globals["zwp_relative_pointer_manager_v1"], 1, "zwp_relative_pointer_v1", wl.pointer)
		}
		if wl.pinch == 0 {
			wl.pinch = wl.makeProxy(wl.globals["zwp_pointer_gestures_v1"], 1, "zwp_pointer_gesture_pinch_v1", wl.pointer)
		}
		if wl.shape == 0 {
			wl.shape = wl.makeProxy(wl.globals["wp_cursor_shape_manager_v1"], 1, "wp_cursor_shape_device_v1", wl.pointer)
		}
	}
}

func (wl *waylandWindow) capabilities(w *Window, caps uintptr) {
	if caps&1 != 0 && wl.pointer == 0 {
		wl.pointer = wl.makeProxy(wl.seat, 0, "wl_pointer")
	} else if caps&1 == 0 && wl.pointer != 0 {
		wl.setLock(false)
		wl.grab(false)
		for _, p := range []uintptr{wl.relative, wl.pinch, wl.shape} {
			wl.release(p, 0)
		}
		wl.release(wl.pointer, -1)
		wl.pointer, wl.relative, wl.pinch, wl.shape, wl.pointerSerial = 0, 0, 0, 0, 0
		w.cursorLocked = false
	}
	if caps&2 != 0 && wl.keyboard == 0 {
		wl.keyboard = wl.makeProxy(wl.seat, 1, "wl_keyboard")
	} else if caps&2 == 0 && wl.keyboard != 0 {
		wl.release(wl.keyboard, -1)
		wl.keyboard = 0
		clear(wl.keyDown)
		w.Keyboard.Reset()
	}
	if caps&4 != 0 && wl.touch == 0 {
		wl.touch = wl.makeProxy(wl.seat, 2, "wl_touch")
	} else if caps&4 == 0 && wl.touch != 0 {
		wl.cancelTouches(w)
		wl.release(wl.touch, -1)
		wl.touch = 0
	}
	wl.setupSeat()
	var available hid.GestureFields
	if wl.pinch != 0 {
		available = hid.GesturePinch | hid.GesturePan | hid.GestureRotate
	}
	w.Touchpad.SetCapabilities(hid.GestureCapabilities{Available: available})
}

func (wl *waylandWindow) freeKeymap() {
	if wl.state != 0 {
		dynlib.Call1(waylandAPI["xkb_state_unref"], wl.state)
		wl.state = 0
	}
	if wl.keymap != 0 {
		dynlib.Call1(waylandAPI["xkb_keymap_unref"], wl.keymap)
		wl.keymap = 0
	}
}

func (wl *waylandWindow) freeInput() {
	wl.freeKeymap()
	if wl.context != 0 {
		dynlib.Call1(waylandAPI["xkb_context_unref"], wl.context)
	}
	if wl.theme != 0 {
		dynlib.Call1(waylandAPI["wl_cursor_theme_destroy"], wl.theme)
	}
}

func (wl *waylandWindow) setKeymap(format, fd, size uintptr) {
	defer unix.Close(int(fd))
	if format != 1 || size == 0 || size > 16<<20 {
		return
	}
	data, err := unix.Mmap(int(fd), 0, int(size), unix.PROT_READ, unix.MAP_PRIVATE)
	if err != nil {
		return
	}
	defer unix.Munmap(data)
	if data[len(data)-1] != 0 {
		return
	}
	if wl.context == 0 {
		wl.context = dynlib.Call1(waylandAPI["xkb_context_new"], 0)
	}
	if wl.context == 0 {
		return
	}
	keymap := dynlib.Call4(waylandAPI["xkb_keymap_new_from_string"], wl.context, uintptr(unsafe.Pointer(&data[0])), 1, 0)
	if keymap == 0 {
		return
	}
	wl.freeKeymap()
	wl.keymap = keymap
	wl.state = dynlib.Call1(waylandAPI["xkb_state_new"], keymap)
}

func (wl *waylandWindow) toggleKeys() map[hid.KeyboardKey]bool {
	on := func(name string) bool {
		if wl.state == 0 {
			return false
		}
		b := append([]byte(name), 0)
		return int32(dynlib.Call2(waylandAPI["xkb_state_led_name_is_active"], wl.state, uintptr(unsafe.Pointer(&b[0])))) > 0
	}
	return map[hid.KeyboardKey]bool{hid.KeyboardKeyCapsLock: on("Caps Lock"), hid.KeyboardKeyNumLock: on("Num Lock"), hid.KeyboardKeyScrollLock: on("Scroll Lock")}
}

func (wl *waylandWindow) key(w *Window, code uintptr, down bool) {
	if w.scriptedInput || wl.state == 0 {
		return
	}
	key, found := wl.keyDown[code]
	if down {
		// wl_keyboard reports evdev codes. Like X11, use the unshifted
		// keysym, and remember it across a layout change until release.
		var syms uintptr
		layout := dynlib.Call2(waylandAPI["xkb_state_key_get_layout"], wl.state, code+8)
		if int32(dynlib.Call5(waylandAPI["xkb_keymap_key_get_syms_by_level"], wl.keymap, code+8, layout, 0, uintptr(unsafe.Pointer(&syms)))) < 1 {
			return
		}
		key = hid.ToKeyboardKey(int(*(*uint32)(nativePointer(syms))))
		if key == hid.KeyBoardKeyInvalid || w.Keyboard.IsToggleKey(key) {
			return
		}
		wl.keyDown[code] = key
		w.Keyboard.NativeKeyDown(key)
	} else if found {
		delete(wl.keyDown, code)
		w.processKey(key, windowEventButtonTypeUp)
	}
}

// Only a new key press types text. Focus entry just restores held keys.
// A printable keysym need not have a corresponding physical key in hid.
func (wl *waylandWindow) commitKey(w *Window, code uintptr) {
	if w.scriptedInput || wl.state == 0 || w.Keyboard.HasCtrlOrMeta() {
		return
	}
	// A virtual keyboard can send Ctrl through modifiers alone.
	const effective = 1 << 3 // XKB_STATE_MODS_EFFECTIVE
	ctrl := []byte("Control\x00")
	if int32(dynlib.Call3(waylandAPI["xkb_state_mod_name_is_active"], wl.state, uintptr(unsafe.Pointer(&ctrl[0])), effective)) > 0 {
		return
	}
	if sym := dynlib.Call2(waylandAPI["xkb_state_key_get_one_sym"], wl.state, code+8); sym != 0 {
		w.Keyboard.CommitKeysym(sym)
	}
}

func fixed(v uintptr) float32 { return float32(int32(v)) / 256 }
func (wl *waylandWindow) point(x, y uintptr) (int32, int32) {
	return int32(math.Floor(float64(fixed(x) * wl.sx))), int32(math.Floor(float64(fixed(y) * wl.sy)))
}

func (wl *waylandWindow) input(w *Window, e wlEvent) {
	a := e.args
	switch e.target {
	case wl.seat:
		if e.name == "capabilities" {
			wl.capabilities(w, a[0])
		}
	case wl.keyboard:
		switch e.name {
		case "keymap":
			wl.setKeymap(a[0], a[1], a[2])
		case "enter":
			wl.serial(a[0])
			w.becameActive()
			for _, code := range e.states {
				wl.key(w, uintptr(code), true)
			}
		case "leave":
			clear(wl.keyDown)
			w.ReleaseCursor()
			w.becameInactive()
		case "key":
			wl.serial(a[0])
			down := a[3] != 0
			wl.key(w, a[2], down)
			if down {
				wl.commitKey(w, a[2])
			}
		case "modifiers":
			if wl.state != 0 {
				dynlib.Call7(waylandAPI["xkb_state_update_mask"], wl.state, a[1], a[2], a[3], 0, 0, a[4])
				if !w.scriptedInput {
					for k, on := range wl.toggleKeys() {
						state := hid.KeyStateIdle
						if on {
							state = hid.KeyStateToggled
						}
						w.Keyboard.SetToggleKeyState(k, state)
					}
				}
			}
		}
	case wl.pointer:
		switch e.name {
		case "enter", "motion":
			x, y := a[1], a[2]
			if e.name == "enter" {
				wl.pointerSerial = uint32(a[0])
				wl.flushCursor(true)
				x, y = a[2], a[3]
			}
			wl.mouseX, wl.mouseY = wl.point(x, y)
			if !w.cursorLocked {
				w.processMouseMoveEvent(&MouseMoveWindowEvent{wl.mouseX, wl.mouseY})
			}
		case "leave":
			wl.pointerSerial = 0
		case "button":
			wl.serial(a[0])
			// BTN_LEFT, BTN_RIGHT, BTN_MIDDLE, BTN_SIDE, BTN_EXTRA
			buttons := [...]int32{nativeMouseButtonLeft, nativeMouseButtonRight, nativeMouseButtonMiddle, nativeMouseButtonX1, nativeMouseButtonX2}
			if i := a[2] - 0x110; i < uintptr(len(buttons)) {
				action := windowEventButtonTypeDown
				if a[3] == 0 {
					action = windowEventButtonTypeUp
				}
				w.processMouseButtonEvent(&MouseButtonWindowEvent{buttons[i], action, wl.mouseX, wl.mouseY})
			}
		case "axis":
			// Wayland wheel motion is normally 10 surface units per detent.
			delta := fixed(a[2]) / 10
			if a[1] == 0 {
				w.processScroll(0, -delta)
			} else {
				w.processScroll(delta, 0)
			}
		}
	case wl.relative:
		if w.cursorLocked && !w.scriptedInput {
			w.Mouse.SetMoveDelta(fixed(a[4])*wl.sx, -fixed(a[5])*wl.sy)
		}
	case wl.touch:
		switch e.name {
		case "down":
			wl.serial(a[0])
			wl.contacts[int32(a[3])] = [2]float32{fixed(a[4]) * wl.sx, fixed(a[5]) * wl.sy}
			w.directTouch(int64(int32(a[3])), hid.TouchActionDown, fixed(a[4])*wl.sx, fixed(a[5])*wl.sy)
		case "motion":
			wl.contacts[int32(a[1])] = [2]float32{fixed(a[2]) * wl.sx, fixed(a[3]) * wl.sy}
			w.directTouch(int64(int32(a[1])), hid.TouchActionMove, fixed(a[2])*wl.sx, fixed(a[3])*wl.sy)
		case "up":
			last := wl.contacts[int32(a[2])]
			delete(wl.contacts, int32(a[2]))
			w.directTouch(int64(int32(a[2])), hid.TouchActionUp, last[0], last[1])
		case "cancel":
			wl.cancelTouches(w)
		}
	case wl.pinch:
		g := hid.GestureEvent{Source: hid.SourceTouchpad, Fields: hid.GesturePinch, Scale: 1}
		switch e.name {
		case "begin":
			g.Phase = hid.GestureBegin
			wl.pinchScale = 1
		case "update":
			scale := fixed(a[3])
			if scale <= 0 || wl.pinchScale <= 0 {
				return
			}
			g.Phase = hid.GestureUpdate
			g.Scale = matrix.Float(scale) / matrix.Float(wl.pinchScale)
			wl.pinchScale = scale
			g.Fields |= hid.GesturePan | hid.GestureRotate
			g.Pan = matrix.NewVec2(fixed(a[1])*wl.sx, fixed(a[2])*wl.sy)
			g.Rotation = matrix.Deg2Rad(matrix.Float(-fixed(a[4])))
		case "end":
			g.Phase = hid.GestureEnd
			if a[2] != 0 {
				g.Phase = hid.GestureCancel
			}
		}
		w.nativeGesture(g, matrix.Vec2{})
	}
}

func (wl *waylandWindow) cancelTouches(w *Window) {
	for id := range wl.contacts {
		w.directTouch(int64(id), hid.TouchActionCancel, 0, 0)
	}
	clear(wl.contacts)
}

func (wl *waylandWindow) grab(on bool) {
	if !on {
		wl.release(wl.confine, 0)
		wl.confine = 0
	} else if wl.confine == 0 && wl.pointer != 0 && wl.lock == 0 {
		wl.confine = wl.makeProxy(wl.globals["zwp_pointer_constraints_v1"], 2, "zwp_confined_pointer_v1", wl.surface, wl.pointer, 0, 2)
	}
}

func (wl *waylandWindow) setLock(on bool) bool {
	if !on {
		wl.release(wl.lock, 0)
		wl.lock = 0
	} else if wl.relative != 0 && wl.lock == 0 {
		wl.lock = wl.makeProxy(wl.globals["zwp_pointer_constraints_v1"], 1, "zwp_locked_pointer_v1", wl.surface, wl.pointer, 0, 2)
	}
	return wl.lock != 0
}

var cursorShape = map[string]uintptr{"arrow": 1, "hand2": 4, "xterm": 9, "sizing": 13, "sb_h_double_arrow": 26, "sb_v_double_arrow": 27}

func (wl *waylandWindow) flushCursor(entered bool) {
	wl.cursorMu.Lock()
	name, hidden := wl.requestedCursor, wl.requestedHidden
	wl.cursorMu.Unlock()
	if wl.pointerSerial == 0 || !entered && name == wl.cursor && hidden == wl.hidden {
		return
	}
	wl.cursor, wl.hidden = name, hidden
	serial := uintptr(wl.pointerSerial)
	if hidden {
		wlSend(wl.pointer, 0, serial, 0, 0, 0)
		return
	}
	if wl.shape != 0 {
		wlSend(wl.shape, 1, serial, cursorShape[name])
		return
	}
	if wl.globals["wl_shm"] == 0 || waylandAPI["wl_cursor_theme_load"] == 0 {
		return
	}
	if wl.theme == 0 {
		wl.theme = dynlib.Call3(waylandAPI["wl_cursor_theme_load"], 0, 24, wl.globals["wl_shm"])
		if wl.theme == 0 {
			return
		}
		wl.cursorSurface = wl.makeProxy(wl.globals["wl_compositor"], 0, "wl_surface")
	}
	buf := append([]byte(name), 0)
	c := dynlib.Call2(waylandAPI["wl_cursor_theme_get_cursor"], wl.theme, uintptr(unsafe.Pointer(&buf[0])))
	if c == 0 {
		return
	}
	// wl_cursor.images[0], then wl_cursor_image dimensions and hotspot.
	images := (*struct {
		count  uint32
		images **[5]uint32
	})(nativePointer(c))
	if images.count == 0 {
		return
	}
	img := *images.images
	buffer := dynlib.Call1(waylandAPI["wl_cursor_image_get_buffer"], uintptr(unsafe.Pointer(img)))
	if buffer == 0 {
		return
	}
	wlSend(wl.pointer, 0, serial, wl.cursorSurface, uintptr(img[2]), uintptr(img[3]))
	wlSend(wl.cursorSurface, 1, buffer, 0, 0)
	wlSend(wl.cursorSurface, 2, 0, 0, uintptr(img[0]), uintptr(img[1]))
	wlSend(wl.cursorSurface, 6)
}
