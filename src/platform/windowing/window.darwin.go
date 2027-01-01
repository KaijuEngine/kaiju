//go:build darwin && !ios

package windowing

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"kaijuengine.com/engine/display"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/platform/hid"
)

func (w *Window) checkToggleKeyState() map[hid.KeyboardKey]bool {
	var caps bool
	onMain(func() { caps = send(class("NSEvent"), "modifierFlags")&(1<<16) != 0 })
	return map[hid.KeyboardKey]bool{hid.KeyboardKeyCapsLock: caps}
}
func (w *Window) createWindow(name string, x, y int, _ any) {
	w.Touchpad.SetCapabilities(hid.GestureCapabilities{Available: hid.GesturePan | hid.GesturePinch | hid.GestureRotate | hid.GestureSwipe | hid.GestureLifecycle | hid.GestureMomentum})
	onMain(func() {
		rect := [4]float64{float64(x), float64(y), float64(w.width), float64(w.height)}
		win := dynlib.FloatMessage(send(class("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", rect, 15, 2, 0).Result
		rect[0], rect[1] = 0, 0
		w.game.limits = func() (display.Size, display.Size) {
			var monitor, work display.Size
			onMain(func() { monitor, work = macDisplayLimits(win, w.height) })
			return monitor, work
		}
		if w.game.configured && win != 0 {
			_, work := macDisplayLimits(win, w.height)
			w.fitStartup(work)
			rect[2], rect[3] = float64(w.width), float64(w.height)
			dynlib.FloatMessage(win, "setContentSize:", [4]float64{rect[2], rect[3]})
			if c := w.game.Config; c.Restricted {
				send(win, "setStyleMask:", 7)
			} else if c.Locked {
				ratio := [4]float64{float64(c.Aspect.Width), float64(c.Aspect.Height)}
				dynlib.FloatMessage(win, "setContentAspectRatio:", ratio)
				w.game.constrain = func(int, int) {
					onMain(func() {
						if w.game.preview {
							dynlib.FloatMessage(win, "setResizeIncrements:", [4]float64{1, 1})
						} else {
							dynlib.FloatMessage(win, "setContentAspectRatio:", ratio)
						}
					})
				}
			}
		}
		view := dynlib.FloatMessage(send(viewClass, "alloc"), "initWithFrame:", rect).Result
		if win == 0 || view == 0 {
			send(view, "release")
			send(win, "release")
			w.fatalFromNativeAPI = true
			return
		}
		send(win, "setReleasedWhenClosed:", 0)
		send(win, "setTitle:", ns(strings.TrimRight(name, "\x00")))
		send(win, "setAcceptsMouseMovedEvents:", 1)
		send(view, "setLayer:", send(class("CAMetalLayer"), "layer"))
		send(view, "setWantsLayer:", 1)
		send(win, "setContentView:", view)
		if send(view, "respondsToSelector:", dynlib.Selector("setAllowedTouchTypes:")) != 0 {
			send(view, "setAllowedTouchTypes:", 1<<nsTouchTypeDirect) // NSTouchTypeMaskDirect
		}
		send(win, "setDelegate:", view)
		if x < 0 || y < 0 {
			send(win, "center")
			// Cocoa centers both axes. Restore an explicit coordinate before showing.
			if x >= 0 || y >= 0 {
				frame := dynlib.Rect(win, "frame")
				if x >= 0 {
					frame[0] = float64(x)
				} else {
					frame[1] = float64(y)
				}
				dynlib.FloatMessage(win, "setFrameOrigin:", frame)
			}
		}
		windowsByID[win] = &cocoaWindow{win: win, view: view}
		w.handle = unsafe.Pointer(view)
		w.instance = unsafe.Pointer(win)
	})
	if w.fatalFromNativeAPI {
		w.removeFromActiveWindows()
	}
}
func (w *Window) showWindow() { w.focus() }
func (w *Window) focus()      { onMain(func() { send(uintptr(w.instance), "makeKeyAndOrderFront:", 0) }) }
func destroyWindow(ptr unsafe.Pointer) {
	onMain(func() {
		s := windowsByID[uintptr(ptr)]
		if s == nil {
			return
		}
		s.clearTouches()
		delete(windowsByID, s.win)
		send(s.win, "setDelegate:", 0)
		send(s.win, "close")
		send(s.view, "release")
		send(s.win, "release")
	})
}
func (w *Window) cHandle() unsafe.Pointer   { return w.handle }
func (w *Window) cInstance() unsafe.Pointer { return w.instance }

func (w *Window) poll() {
	var events []cocoaEvent
	var frame, bounds [4]float64
	var changed, focus, resized bool
	onMain(func() {
		s := windowsByID[uintptr(w.instance)]
		if s == nil {
			return
		}
		events, s.events = s.events, nil
		frame = dynlib.Rect(s.win, "frame")
		bounds = dynlib.Rect(s.view, "bounds")
		width, height := int32(bounds[2]), int32(bounds[3])
		resized = width != s.width || height != s.height
		s.width, s.height = width, height
		focus = byte(send(s.win, "isKeyWindow")) != 0
		changed = s.focused != focus
		s.focused = focus
		if !focus {
			s.clearTouches()
		}
	})
	if changed {
		if focus {
			w.becameActive()
		} else {
			w.becameInactive()
		}
	}
	x, y, width, height := int32(frame[0]), int32(frame[1]), int32(bounds[2]), int32(bounds[3])
	if int(x) != w.x || int(y) != w.y {
		w.processWindowMoveEvent(&WindowMoveEvent{x, y})
	}
	if width > 0 && height > 0 && resized {
		w.processWindowResizeEvent(&WindowResizeEvent{width, height, x, y + int32(frame[3]), x + int32(frame[2]), y})
		w.resizedFromNativeAPI = true
	}
	for _, e := range events {
		action := windowEventButtonTypeUp
		if e.down {
			action = windowEventButtonTypeDown
		}
		switch e.kind {
		case cocoaTouch:
			if focus {
				w.directTouch(e.touchID, e.touchPhase, e.dx, e.dy)
			}
		case cocoaClose:
			w.RequestClose()
		case cocoaDrop:
			w.deliverDrop(e)
		case 1, 2, 3, 4, 25, 26:
			w.processMouseButtonEvent(&MouseButtonWindowEvent{e.button, action, e.x, e.y})
		case 5, 6, 7, 27:
			if w.cursorLocked && !w.scriptedInput {
				w.Mouse.SetMoveDelta(e.dx, -e.dy)
			} else {
				w.processMouseMoveEvent(&MouseMoveWindowEvent{e.x, e.y})
			}
		case 10, 11, 12:
			if !e.repeat {
				w.nativeKeyboardButton(&KeyboardButtonWindowEvent{e.button, action})
			}
			if !w.scriptedInput && e.text != "" {
				w.Keyboard.CommitText(e.text)
			}
		case 22, 18, 30, 31:
			if e.gesture.Fields != 0 {
				w.nativeGesture(e.gesture, matrix.NewVec2(e.dx, e.dy))
			} else if !w.scriptedInput {
				w.Mouse.SetScroll(w.Mouse.ScrollX+e.dx, w.Mouse.ScrollY+e.dy)
			}
		}
	}
}
func (w *Window) position() (x, y int) {
	onMain(func() { f := dynlib.Rect(uintptr(w.instance), "frame"); x, y = int(f[0]), int(f[1]) })
	return
}
func (w *Window) setPosition(x, y int) {
	onMain(func() {
		dynlib.FloatMessage(uintptr(w.instance), "setFrameOrigin:", [4]float64{float64(x), float64(y)})
	})
}
func (w *Window) setSize(x, y int) {
	onMain(func() {
		renderMu.Lock()
		defer renderMu.Unlock()
		dynlib.FloatMessage(uintptr(w.instance), "setContentSize:", [4]float64{float64(x), float64(y)})
	})
}
func (w *Window) setTitle(name string) {
	onMain(func() { send(uintptr(w.instance), "setTitle:", ns(name)) })
}
func (w *Window) setTitleBarMode(TitleBarMode)  {}
func (w *Window) getTitleBarMode() TitleBarMode { return w.titleBarMode }
func (w *Window) style(mask uintptr) {
	onMain(func() { renderMu.Lock(); defer renderMu.Unlock(); send(uintptr(w.instance), "setStyleMask:", mask) })
}
func (w *Window) removeBorder() { w.style(0) }
func (w *Window) addBorder()    { w.style(15) }
func (w *Window) setFullscreen() {
	onMain(func() {
		if send(uintptr(w.instance), "styleMask")&(1<<14) == 0 {
			send(uintptr(w.instance), "toggleFullScreen:", 0)
		}
	})
}
func (w *Window) setWindowed(width, height int) {
	onMain(func() {
		if send(uintptr(w.instance), "styleMask")&(1<<14) != 0 {
			send(uintptr(w.instance), "toggleFullScreen:", 0)
		}
	})
	w.setSize(width, height)
}
func (w *Window) setIcon(img image.Image) {
	var b bytes.Buffer
	if png.Encode(&b, img) != nil {
		return
	}
	onMain(func() {
		data := dynlib.Call4(objcSend, class("NSData"), dynlib.Selector("dataWithBytes:length:"), uintptr(unsafe.Pointer(&b.Bytes()[0])), uintptr(b.Len()))
		icon := send(send(class("NSImage"), "alloc"), "initWithData:", data)
		send(app, "setApplicationIconImage:", icon)
		send(icon, "release")
	})
}
func (w *Window) invalidateMonitorCache() {}
func (w *Window) monitorResolutions() (out []MonitorResolution) {
	onMain(func() {
		screens := send(class("NSScreen"), "screens")
		for i := range send(screens, "count") {
			screen := send(screens, "objectAtIndex:", i)
			f := dynlib.Rect(screen, "frame")
			scale := scalar(screen, "backingScaleFactor")
			out = append(out, MonitorResolution{int(f[2] * scale), int(f[3] * scale)})
		}
	})
	return
}
func (w *Window) monitorCount() int { return len(w.monitorResolutions()) }
func (w *Window) dotsPerMillimeter() float64 {
	var scale float64
	onMain(func() { scale = scalar(uintptr(w.instance), "backingScaleFactor") })
	return 96 * max(1, scale) / 25.4
}
func (w *Window) sizeMM() (int, int, error) {
	d := w.dotsPerMillimeter()
	return int(float64(w.width) / d), int(float64(w.height) / d), nil
}
func (w *Window) screenSizeMM() (int, int, error) {
	var f [4]float64
	onMain(func() { f = dynlib.Rect(send(uintptr(w.instance), "screen"), "frame") })
	return int(f[2] * 25.4 / 96), int(f[3] * 25.4 / 96), nil
}
func (w *Window) copyToClipboard(text string) {
	onMain(func() {
		p := send(class("NSPasteboard"), "generalPasteboard")
		send(p, "clearContents")
		send(p, "setString:forType:", ns(text), ns("public.utf8-plain-text"))
	})
}
func (w *Window) clipboardContents() (text string) {
	onMain(func() {
		text = dynlib.GoString(send(send(class("NSPasteboard"), "generalPasteboard"), "stringForType:", ns("public.utf8-plain-text")))
	})
	return
}
func cocoaCursor(name string)     { onMain(func() { send(send(class("NSCursor"), name), "set") }) }
func (w *Window) cursorStandard() { cocoaCursor("arrowCursor") }
func (w *Window) cursorHand()     { cocoaCursor("pointingHandCursor") }
func (w *Window) cursorIbeam()    { cocoaCursor("IBeamCursor") }
func (w *Window) cursorSizeAll()  { cocoaCursor("openHandCursor") }
func (w *Window) cursorSizeNS()   { cocoaCursor("resizeUpDownCursor") }
func (w *Window) cursorSizeWE()   { cocoaCursor("resizeLeftRightCursor") }
func (w *Window) showCursor()     { onMain(func() { send(class("NSCursor"), "unhide") }) }
func (w *Window) hideCursor()     { onMain(func() { send(class("NSCursor"), "hide") }) }
func (w *Window) setCursorPosition(x, y int) {
	onMain(func() {
		win := uintptr(w.instance)
		p := dynlib.FloatMessage(win, "convertPointToScreen:", [4]float64{float64(x), float64(w.height - y)}).Returned
		screen := send(send(class("NSScreen"), "screens"), "firstObject")
		p[1] = dynlib.Rect(screen, "frame")[3] - p[1]
		f := dynlib.DarwinCall{Function: warpMouse, Float: p}
		f.Invoke()
	})
}
func (w *Window) lockCursor(x, y int) {
	// AppKit supplies event deltas in both modes. Disassociation is what
	// keeps the cursor fixed, independent of the raw input preference.
	if !w.cursorLocked {
		onMain(func() { w.cursorLocked = int32(dynlib.Call1(associateMouse, 0)) == 0 })
	}
	if w.cursorLocked {
		w.setCursorPosition(x, y)
	}
}
func (w *Window) unlockCursor() {
	if w.cursorLocked {
		onMain(func() { dynlib.Call1(associateMouse, 1) })
		w.cursorLocked = false
	}
}
func (w *Window) confineCursor()   {}
func (w *Window) releaseCursor()   {}
func (w *Window) enableRawMouse()  {}
func (w *Window) disableRawMouse() {}
func (w *Window) readApplicationAsset(name string) ([]byte, error) {
	var root string
	onMain(func() { root = dynlib.GoString(send(send(class("NSBundle"), "mainBundle"), "resourcePath")) })
	if root != "" {
		if data, err := os.ReadFile(filepath.Join(root, name)); err == nil {
			return data, nil
		}
	}
	return os.ReadFile(name)
}

func macDisplayLimits(win uintptr, height int) (display.Size, display.Size) {
	screen := send(win, "screen")
	if screen == 0 {
		screen = send(class("NSScreen"), "mainScreen")
	}
	f, work := dynlib.Rect(screen, "frame"), dynlib.Rect(screen, "visibleFrame")
	frame := dynlib.Rect(win, "frame")
	return display.Size{Width: int(f[2]), Height: int(f[3])}, display.Size{Width: int(work[2]), Height: int(work[3]) - max(0, int(frame[3])-height)}
}
