//go:build js

/******************************************************************************/
/* window_js.go                                                               */
/******************************************************************************/
/* Copyright (c) 2015-present Brent Farris, (John 4:13-14)                    */
/******************************************************************************/

package windowing

import (
	"errors"
	"image"
	"strconv"
	"strings"
	"sync"
	"syscall/js"
	"unsafe"

	"kaijuengine.com/platform/hid"
)

// webWindowState holds the js/wasm side of a Window. A pointer to it is stored
// in Window.handle so destroyWindow(handle) can recover it, mirroring how the
// native backends treat the handle as an opaque pointer.
//
// All DOM event listeners funnel into a mutex-protected pending queue. The
// queue is drained inside poll(), which keeps all hid state mutation on the
// frame loop goroutine, exactly like native platforms that post events from C
// callbacks and process them in goProcessEventsCommon.
type webWindowState struct {
	canvas       js.Value
	owned        bool
	locked       bool
	cursorHidden bool
	cursor       string
	padConnected [hid.GamepadMaxDevices]bool
	navigator    js.Value
	noGamepads   bool

	eventsMu sync.Mutex
	pending  []func()

	cleanup []func()
}

func (w *Window) web() *webWindowState {
	if w.handle == nil {
		return nil
	}
	return (*webWindowState)(w.handle)
}

// queueEvent appends work for the frame loop. Called from js/wasm DOM
// listener goroutines.
func (w *Window) queueEvent(fn func()) {
	st := w.web()
	if st == nil {
		return
	}
	st.eventsMu.Lock()
	st.pending = append(st.pending, fn)
	st.eventsMu.Unlock()
}

// addListener registers a DOM listener and remembers it for cleanup on
// destroy.
func (w *Window) addListener(target js.Value, event string, fn func(this js.Value, args []js.Value) any) {
	st := w.web()
	f := js.FuncOf(fn)
	target.Call("addEventListener", event, f)
	st.cleanup = append(st.cleanup, func() {
		target.Call("removeEventListener", event, f)
		f.Release()
	})
}

func (w *Window) checkToggleKeyState() map[hid.KeyboardKey]bool {
	return map[hid.KeyboardKey]bool{}
}

func (w *Window) createWindow(windowName string, x, y int, platformState any) {
	doc := js.Global().Get("document")
	canvas, ok := platformState.(js.Value)
	if !ok || !canvas.Truthy() {
		canvas = doc.Call("getElementById", "kaiju")
	}
	owned := !canvas.Truthy()
	if owned {
		canvas = doc.Call("createElement", "canvas")
		canvas.Set("id", "kaiju")
		canvas.Get("style").Set("width", "100vw")
		canvas.Get("style").Set("height", "100vh")
		doc.Get("body").Call("appendChild", canvas)
	}
	canvas.Set("tabIndex", 0)
	style := canvas.Get("style")
	style.Set("display", "block")
	style.Set("touchAction", "none")
	style.Set("outline", "none")
	// Match the backing store to the CSS viewport. Game coordinates, mouse,
	// and render targets then agree even when the browser zoom changes.
	if cw, ch := canvas.Get("clientWidth").Int(), canvas.Get("clientHeight").Int(); cw > 0 && ch > 0 {
		w.width, w.height = cw, ch
	}
	canvas.Set("width", w.width)
	canvas.Set("height", w.height)
	w.right, w.bottom = w.width, w.height
	st := &webWindowState{canvas: canvas, owned: owned, cursor: "default"}
	w.handle = unsafe.Pointer(st)
	w.lookupId = nextLookupId.Add(1)
	windowLookup.Store(w.lookupId, w)

	title := strings.TrimRight(w.title, "\x00")
	doc.Set("title", title)

	w.setupCanvasListeners(canvas, doc)
	w.setupGlobalListeners(doc)
	canvas.Call("focus")
	w.isFocused = doc.Call("hasFocus").Bool()
}

// setupCanvasListeners wires input events for the canvas. The canvas is both
// the drawing surface and the "window"; all coordinates are CSS pixels
// relative to the canvas top-left.
func (w *Window) setupCanvasListeners(canvas, doc js.Value) {
	// --- Mouse ---------------------------------------------------------------
	w.addListener(canvas, "mousedown", func(this js.Value, args []js.Value) any {
		evt := args[0]
		canvas.Call("focus")
		x, y := w.eventPosition(evt)
		button := evt.Get("button").Int()
		if button < 0 || button > 4 {
			return nil
		}
		w.queueEvent(func() {
			w.processMouseButtonEvent(&MouseButtonWindowEvent{
				buttonId: int32(button),
				action:   windowEventButtonTypeDown,
				x:        int32(x),
				y:        int32(y),
			})
		})
		return nil
	})
	w.addListener(js.Global(), "mouseup", func(this js.Value, args []js.Value) any {
		evt := args[0]
		x, y := w.eventPosition(evt)
		button := evt.Get("button").Int()
		if button < 0 || button > 4 {
			return nil
		}
		w.queueEvent(func() {
			w.processMouseButtonEvent(&MouseButtonWindowEvent{
				buttonId: int32(button),
				action:   windowEventButtonTypeUp,
				x:        int32(x),
				y:        int32(y),
			})
		})
		return nil
	})
	w.addListener(canvas, "mousemove", func(this js.Value, args []js.Value) any {
		evt := args[0]
		st := w.web()
		if st.locked {
			mx, my := float32(evt.Get("movementX").Float()), float32(evt.Get("movementY").Float())
			w.queueEvent(func() {
				if !w.scriptedInput {
					w.Mouse.SetMoveDelta(mx, -my)
				}
			})
			return nil
		}
		x, y := w.eventPosition(evt)
		w.queueEvent(func() {
			w.processMouseMoveEvent(&MouseMoveWindowEvent{x: int32(x), y: int32(y)})
		})
		return nil
	})
	w.addListener(canvas, "wheel", func(this js.Value, args []js.Value) any {
		evt := args[0]
		evt.Call("preventDefault")
		x, y := w.eventPosition(evt)
		dx := normalizeWheelDelta(evt.Get("deltaX").Float(), evt.Get("deltaMode").Int())
		dy := normalizeWheelDelta(evt.Get("deltaY").Float(), evt.Get("deltaMode").Int())
		w.queueEvent(func() {
			w.processMouseScrollEvent(&MouseScrollWindowEvent{
				deltaX: int32(dx),
				deltaY: -int32(dy),
				x:      int32(x),
				y:      int32(y),
			})
		})
		return nil
	})
	w.addListener(canvas, "contextmenu", func(this js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		return nil
	})

	// --- Keyboard (canvas is focusable via tabIndex) ------------------------
	w.addListener(canvas, "keydown", func(this js.Value, args []js.Value) any {
		evt := args[0]
		code := hid.BrowserKey(evt.Get("code").String())
		if code == hid.KeyBoardKeyInvalid {
			return nil
		}
		preventDefaultForCode(evt, code)
		if evt.Get("repeat").Bool() {
			return nil
		}
		w.queueEvent(func() {
			w.processKeyboardButtonEvent(&KeyboardButtonWindowEvent{
				buttonId: int32(code),
				action:   windowEventButtonTypeDown,
			})
		})
		return nil
	})
	w.addListener(canvas, "keyup", func(this js.Value, args []js.Value) any {
		evt := args[0]
		code := hid.BrowserKey(evt.Get("code").String())
		if code == hid.KeyBoardKeyInvalid {
			return nil
		}
		w.queueEvent(func() {
			w.processKeyboardButtonEvent(&KeyboardButtonWindowEvent{
				buttonId: int32(code),
				action:   windowEventButtonTypeUp,
			})
		})
		return nil
	})

	// --- Touch ----------------------------------------------------------------
	w.addListener(canvas, "touchstart", func(this js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		w.queueTouchEvent(args[0], touchActionStateMove)
		return nil
	})
	w.addListener(canvas, "touchmove", func(this js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		w.queueTouchEvent(args[0], touchActionStateMove)
		return nil
	})
	w.addListener(canvas, "touchend", func(this js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		w.queueTouchEvent(args[0], touchActionStateUp)
		return nil
	})
	w.addListener(canvas, "touchcancel", func(this js.Value, args []js.Value) any {
		w.queueEvent(func() {
			w.processTouchStateEvent(&TouchStateWindowEvent{actionState: touchActionStateCancel})
		})
		return nil
	})

	// --- Stylus / pen (pointer events) ---------------------------------------
	w.addListener(canvas, "pointerdown", func(this js.Value, args []js.Value) any {
		evt := args[0]
		if !isPen(evt) {
			return nil
		}
		evt.Call("preventDefault")
		w.queueStylusEvent(evt, stylusActionStateDown)
		return nil
	})
	w.addListener(canvas, "pointermove", func(this js.Value, args []js.Value) any {
		evt := args[0]
		if !isPen(evt) {
			return nil
		}
		if evt.Get("buttons").Int() > 0 {
			w.queueStylusEvent(evt, stylusActionStateMove)
		} else {
			w.queueStylusEvent(evt, stylusActionStateHoverMove)
		}
		return nil
	})
	w.addListener(canvas, "pointerup", func(this js.Value, args []js.Value) any {
		evt := args[0]
		if !isPen(evt) {
			return nil
		}
		w.queueStylusEvent(evt, stylusActionStateUp)
		return nil
	})
	w.addListener(canvas, "pointerover", func(this js.Value, args []js.Value) any {
		evt := args[0]
		if !isPen(evt) {
			return nil
		}
		w.queueStylusEvent(evt, stylusActionStateHoverEnter)
		return nil
	})
	w.addListener(canvas, "pointerleave", func(this js.Value, args []js.Value) any {
		evt := args[0]
		if !isPen(evt) {
			return nil
		}
		w.queueStylusEvent(evt, stylusActionStateHoverExit)
		return nil
	})

	// --- Pointer lock ---------------------------------------------------------
	w.addListener(doc, "pointerlockchange", func(this js.Value, args []js.Value) any {
		locked := doc.Get("pointerLockElement").Equal(canvas)
		if st := w.web(); st != nil {
			st.locked = locked
			w.queueEvent(func() {
				w.cursorLocked = locked
				if !locked {
					w.cursorDrag.End()
				}
			})
		}
		return nil
	})

	// --- Resize ---------------------------------------------------------------
	observeResize := func() {
		st := w.web()
		ro := js.Global().Get("ResizeObserver")
		if ro.IsUndefined() || ro.IsNull() {
			return
		}
		f := js.FuncOf(func(this js.Value, args []js.Value) any {
			w.handleCanvasResize(canvas)
			return nil
		})
		obs := ro.New(f)
		obs.Call("observe", canvas)
		st.cleanup = append(st.cleanup, func() {
			obs.Call("disconnect")
			f.Release()
		})
	}
	observeResize()
}

// Activity changes reset held input, including after a hidden tab resumes.
func (w *Window) setupGlobalListeners(doc js.Value) {
	jsWin := js.Global()
	w.addListener(jsWin, "focus", func(this js.Value, args []js.Value) any {
		w.queueEvent(func() {
			w.processWindowActivityEvent(&WindowActivityEvent{activityType: windowEventActivityTypeFocus})
		})
		return nil
	})
	w.addListener(jsWin, "blur", func(this js.Value, args []js.Value) any {
		w.queueEvent(func() {
			w.processWindowActivityEvent(&WindowActivityEvent{activityType: windowEventActivityTypeBlur})
		})
		return nil
	})
	w.addListener(doc, "visibilitychange", func(this js.Value, args []js.Value) any {
		hidden := doc.Get("hidden").Bool()
		w.queueEvent(func() {
			if hidden {
				w.processWindowActivityEvent(&WindowActivityEvent{activityType: windowEventActivityTypeBlur})
			} else {
				w.processWindowActivityEvent(&WindowActivityEvent{activityType: windowEventActivityTypeFocus})
			}
		})
		return nil
	})
}

// handleCanvasResize updates the canvas backing store and queues a resize
// event so the shared Poll path fires OnResize.
func (w *Window) handleCanvasResize(canvas js.Value) {
	cw := int(canvas.Get("clientWidth").Float())
	ch := int(canvas.Get("clientHeight").Float())
	if cw <= 0 || ch <= 0 {
		return
	}
	w.queueEvent(func() {
		if cw == w.width && ch == w.height {
			return
		}
		canvas.Set("width", cw)
		canvas.Set("height", ch)
		w.processWindowResizeEvent(&WindowResizeEvent{
			width:  int32(cw),
			height: int32(ch),
			left:   0,
			top:    0,
			right:  int32(cw),
			bottom: int32(ch),
		})
		w.resizedFromNativeAPI = true
	})
}

// --- Event helpers -----------------------------------------------------------

// eventPosition returns the event coordinates in CSS pixels relative to the
// canvas top-left corner.
func (w *Window) eventPosition(evt js.Value) (int, int) {
	st := w.web()
	if st == nil {
		return 0, 0
	}
	rect := st.canvas.Call("getBoundingClientRect")
	x := int(evt.Get("clientX").Float() - rect.Get("left").Float())
	y := int(evt.Get("clientY").Float() - rect.Get("top").Float())
	return x, y
}

func (w *Window) queueTouchEvent(evt js.Value, action TouchActionState) {
	changed := evt.Get("changedTouches")
	for i := 0; i < changed.Length(); i++ {
		t := changed.Index(i)
		id := int(t.Get("identifier").Int())
		x, y := w.eventPosition(t)
		var pressure float32
		if force := t.Get("force"); force.Type() == js.TypeNumber {
			pressure = float32(force.Float())
		}
		w.queueEvent(func() {
			if w.scriptedInput {
				return
			}
			// Touch.SetMoved starts a contact when the identifier is new.
			w.processTouchStateEvent(&TouchStateWindowEvent{
				x:           float32(x),
				y:           float32(y),
				pressure:    pressure,
				index:       int32(id),
				actionState: action,
			})
			if action == touchActionStateMove {
				w.Touch.SetPressure(int64(id), pressure)
			}
		})
	}
}

func (w *Window) queueStylusEvent(evt js.Value, action StylusActionState) {
	x, y := w.eventPosition(evt)
	pressure := float32(evt.Get("pressure").Float())
	w.queueEvent(func() {
		// If a move arrives without a prior down (pen entered while pressed),
		// send Down first so the state machine is consistent.
		if action == stylusActionStateMove && w.Stylus.Pressed() == false && w.Stylus.Held() == false {
			w.processStylusStateEvent(&StylusStateWindowEvent{
				x: float32(x), y: float32(y), pressure: pressure,
				actionState: stylusActionStateDown,
			})
		}
		w.processStylusStateEvent(&StylusStateWindowEvent{
			x:           float32(x),
			y:           float32(y),
			pressure:    pressure,
			distance:    0,
			actionState: action,
		})
	})
}

func isPen(evt js.Value) bool {
	return evt.Get("pointerType").String() == "pen"
}

func normalizeWheelDelta(delta float64, mode int) float64 {
	switch mode {
	case 1: // lines
		return delta * 40
	case 2: // pages
		return delta * 160
	default: // pixels
		return delta
	}
}

func preventDefaultForCode(evt js.Value, code int) {
	switch code {
	case hid.KeyboardKeySpace, hid.KeyboardKeyTab, hid.KeyboardKeyLeft,
		hid.KeyboardKeyUp, hid.KeyboardKeyRight, hid.KeyboardKeyDown:
		evt.Call("preventDefault")
	}
}

// --- Platform methods ---------------------------------------------------------

func (*Window) getInstanceExtensions() []string { return nil }
func (*Window) confineCursor()                  {}
func (*Window) releaseCursor()                  {}
func (w *Window) showWindow() {
	// The canvas is appended during createWindow; nothing else to do.
}

func destroyWindow(handle unsafe.Pointer) {
	st := (*webWindowState)(handle)
	if st == nil {
		return
	}
	for i := len(st.cleanup) - 1; i >= 0; i-- {
		st.cleanup[i]()
	}
	if st.owned {
		st.canvas.Call("remove")
	}
	st.eventsMu.Lock()
	st.pending = nil
	st.eventsMu.Unlock()
}

// Browsers may expose navigator.getGamepads in an embedded page but reject
// its use with SecurityError. Keep keyboard, pointer and touch usable.
func (st *webWindowState) browserGamepads() (result js.Value) {
	// Cache the capability, never the changing gamepad array.
	if st.navigator.IsUndefined() {
		st.navigator = js.Global().Get("navigator")
		if !st.navigator.Truthy() || st.navigator.Get("getGamepads").Type() != js.TypeFunction {
			return js.Undefined()
		}
	}
	defer func() {
		if err := recover(); err != nil {
			if e, ok := err.(js.Error); !ok || e.Get("name").String() != "SecurityError" {
				panic(err)
			}
			result = js.Undefined()
		}
	}()
	return st.navigator.Call("getGamepads")
}

func (w *Window) pollGamepad() {
	st := w.web()
	if st == nil || st.noGamepads {
		return
	}
	pads := st.browserGamepads()
	if !pads.Truthy() {
		st.noGamepads = true
		return
	}
	present := [hid.GamepadMaxDevices]bool{}
	limit := min(pads.Length(), len(present))
	for i := 0; i < limit; i++ {
		pad := pads.Index(i)
		if pad.IsNull() || pad.IsUndefined() {
			continue
		}
		present[i] = true
		evt := w.readGamepadState(i, pad)
		w.processGamepadStateEvent(&evt)
	}
	for i := range st.padConnected {
		if st.padConnected[i] && !present[i] {
			st.padConnected[i] = false
			w.processGamepadStateEvent(&GamepadStateWindowEvent{
				gamepadId:      uint8(i),
				connectionType: windowEventGamepadConnectionTypeDisconnected,
			})
		} else if present[i] {
			st.padConnected[i] = true
		}
	}
}

func (w *Window) readGamepadState(index int, pad js.Value) GamepadStateWindowEvent {
	evt := GamepadStateWindowEvent{
		gamepadId:      uint8(index),
		connectionType: windowEventGamepadConnectionTypeConnected,
	}
	buttons := pad.Get("buttons")
	for b := 0; b < buttons.Length() && b < 16; b++ {
		btn := buttons.Index(b)
		if btn.Get("pressed").Bool() || btn.Get("value").Float() > 0.5 {
			evt.buttons |= 1 << uint(b)
		}
		switch b {
		case 6:
			evt.leftTrigger = uint8(btn.Get("value").Float() * 255)
		case 7:
			evt.rightTrigger = uint8(btn.Get("value").Float() * 255)
		}
	}
	axes := pad.Get("axes")
	if axes.Length() >= 4 {
		evt.thumbLX = axisToInt16(axes.Index(0).Float())
		evt.thumbLY = axisToInt16(-axes.Index(1).Float()) // web axes are positive-down
		evt.thumbRX = axisToInt16(axes.Index(2).Float())
		evt.thumbRY = axisToInt16(-axes.Index(3).Float())
	}
	return evt
}

func axisToInt16(v float64) int16 {
	if v > 1 {
		v = 1
	}
	if v < -1 {
		v = -1
	}
	return int16(v * 32767)
}

func (w *Window) pollEvents() {
	st := w.web()
	if st == nil {
		return
	}
	st.eventsMu.Lock()
	pending := st.pending
	st.pending = nil
	st.eventsMu.Unlock()
	for i := range pending {
		pending[i]()
	}
}

func (w *Window) poll() {
	w.pollEvents()
	if w.isFocused && !w.scriptedInput {
		w.pollGamepad()
	}
}

func init() {
	applyPlatformCSSCursor = func(w *Window, c *CSSCursor) bool {
		value := c.Fallback
		if c.Pixels != nil {
			value = c.CSS
		}
		w.setCanvasCursor(value)
		return true
	}
}

func (w *Window) cursorStandard() { w.setCanvasCursor("default") }
func (w *Window) cursorHand()     { w.setCanvasCursor("pointer") }
func (w *Window) cursorIbeam()    { w.setCanvasCursor("text") }
func (w *Window) cursorSizeAll()  { w.setCanvasCursor("move") }
func (w *Window) cursorSizeNS()   { w.setCanvasCursor("ns-resize") }
func (w *Window) cursorSizeWE()   { w.setCanvasCursor("ew-resize") }

func (w *Window) setCanvasCursor(cursor string) {
	if st := w.web(); st != nil {
		st.cursor = cursor
		if !st.cursorHidden {
			st.canvas.Get("style").Set("cursor", cursor)
		}
	}
}

func (w *Window) copyToClipboard(text string) {
	navigator := js.Global().Get("navigator")
	clipboard := navigator.Get("clipboard")
	if clipboard.IsUndefined() || clipboard.IsNull() {
		return
	}
	clipboard.Call("writeText", text)
}

func (w *Window) clipboardContents() string {
	// Browsers only expose clipboard reads through an async permission-gated
	// API; there is no synchronous read.
	return ""
}

func (w *Window) invalidateMonitorCache() {}

func (w *Window) dotsPerMillimeter() float64 {
	return 96.0 / 25.4
}

func (w *Window) monitorCount() int {
	return 1
}

func (w *Window) monitorResolutions() []MonitorResolution {
	screen := js.Global().Get("screen")
	return []MonitorResolution{{
		Width:  screen.Get("width").Int(),
		Height: screen.Get("height").Int(),
	}}
}

func (w *Window) sizeMM() (int, int, error) {
	dpmm := w.dotsPerMillimeter()
	if dpmm <= 0 {
		return 0, 0, errors.New("invalid dpmm")
	}
	return int(float64(w.width) / dpmm), int(float64(w.height) / dpmm), nil
}

func (w *Window) screenSizeMM() (int, int, error) {
	dpmm := w.dotsPerMillimeter()
	if dpmm <= 0 {
		return 0, 0, errors.New("invalid dpmm")
	}
	screen := js.Global().Get("screen")
	sw := screen.Get("width").Float()
	sh := screen.Get("height").Float()
	if sw <= 0 || sh <= 0 {
		return 0, 0, errors.New("failed to read the screen size")
	}
	return int(sw / dpmm), int(sh / dpmm), nil
}

func (w *Window) cHandle() unsafe.Pointer   { return nil }
func (w *Window) cInstance() unsafe.Pointer { return nil }

// WebCanvas returns the DOM canvas that backs this window. The WebGPU backend
// uses this surface instead of PlatformWindow/PlatformInstance.
func (w *Window) WebCanvas() js.Value {
	if st := w.web(); st != nil {
		return st.canvas
	}
	return js.Undefined()
}

func (w *Window) focus() {
	if st := w.web(); st != nil {
		st.canvas.Call("focus")
	}
}

func (w *Window) position() (x, y int) {
	return 0, 0
}

func (w *Window) setPosition(x, y int) {
	// A browser has no notion of positioning a canvas within the page; the
	// canvas always fills the viewport flow.
}

func (w *Window) setSize(width, height int) {
	st := w.web()
	if st == nil {
		return
	}
	canvas := st.canvas
	if width <= 0 {
		width = w.width
	}
	if height <= 0 {
		height = w.height
	}
	canvas.Get("style").Set("width", strconv.Itoa(width)+"px")
	canvas.Get("style").Set("height", strconv.Itoa(height)+"px")
	w.handleCanvasResize(canvas)
}

func (w *Window) removeBorder() {}
func (w *Window) addBorder()    {}

func (w *Window) showCursor() {
	if st := w.web(); st != nil {
		st.cursorHidden = false
		st.canvas.Get("style").Set("cursor", st.cursor)
	}
}

func (w *Window) hideCursor() {
	if st := w.web(); st != nil {
		st.cursorHidden = true
		st.canvas.Get("style").Set("cursor", "none")
	}
}

func (w *Window) lockCursor(x, y int) {
	st := w.web()
	if st == nil {
		return
	}
	if !w.cursorLocked && st.canvas.Get("requestPointerLock").Type() == js.TypeFunction {
		st.canvas.Call("requestPointerLock")
	}
}

func (w *Window) unlockCursor() {
	w.cursorLocked = false
	doc := js.Global().Get("document")
	if !doc.Get("exitPointerLock").IsUndefined() {
		doc.Call("exitPointerLock")
	}
}

func (w *Window) setFullscreen() {
	st := w.web()
	if st == nil {
		return
	}
	if !st.canvas.Get("requestFullscreen").IsUndefined() {
		st.canvas.Call("requestFullscreen")
	}
}

func (w *Window) setWindowed(width, height int) {
	doc := js.Global().Get("document")
	if !doc.Get("exitFullscreen").IsUndefined() {
		doc.Call("exitFullscreen")
	}
	if width > 0 && height > 0 {
		w.setSize(width, height)
	}
}

func (w *Window) enableRawMouse()  {}
func (w *Window) disableRawMouse() {}

func (w *Window) setTitle(newTitle string) {
	js.Global().Get("document").Set("title", strings.TrimRight(newTitle, "\x00"))
}

func (w *Window) setTitleBarMode(mode TitleBarMode) {}
func (w *Window) getTitleBarMode() TitleBarMode     { return w.titleBarMode }

func (w *Window) setCursorPosition(x, y int) {
	// There is no way to move an OS cursor from a web page.
}

func (w *Window) setIcon(img image.Image) {}

func (w *Window) readApplicationAsset(path string) ([]byte, error) {
	return []byte{}, errors.New("web doesn't support application assets")
}
