/******************************************************************************/
/* window_windows.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package windowing

import (
	"errors"
	"image"
	"log/slog"
	"unsafe"

	"kaijuengine.com/engine/display"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing/internal/win32"
)

func (w *Window) native() *win32.Window {
	return win32.FromHandle(uintptr(w.handle))
}

func (w *Window) createWindow(name string, x, y int, _ any) {
	create := win32.New
	if w.hidden {
		create = win32.NewOffscreen
	}
	native, err := create(name, w.width, w.height, x, y)
	if err != nil {
		slog.Error("Failed to create Win32 window", "error", err)
		w.fatalFromNativeAPI = true
		w.removeFromActiveWindows()
		return
	}
	w.handle = native.Handle()
	w.instance = native.Instance()
	w.displayScale = float32(native.DPI()) / 96
	w.game.limits = func() (display.Size, display.Size) {
		mw, mh, ww, wh := native.DisplayLimits()
		return display.Size{Width: mw, Height: mh}, display.Size{Width: ww, Height: wh}
	}
	if w.game.configured {
		_, work := w.game.limits()
		if work.Valid() {
			w.fitStartup(work)
			native.PlaceScaledClient(w.width, w.height, x, y)
		}
		c := w.game.Config
		native.FixedSize = c.Restricted
		if c.Locked {
			native.AspectWidth, native.AspectHeight = int32(c.Aspect.Width), int32(c.Aspect.Height)
		}
	} else if w.automaticScaling && !w.hidden {
		width := max(1, int(matrix.Round(w.ScalePixels(float32(w.width)))))
		height := max(1, int(matrix.Round(w.ScalePixels(float32(w.height)))))
		native.PlaceScaledClient(width, height, x, y)
	}
}

func (w *Window) showWindow()             { w.native().Show(w.processWin32Event) }
func destroyWindow(handle unsafe.Pointer) { win32.FromHandle(uintptr(handle)).Destroy() }

func (w *Window) poll() {
	defer tracing.NewRegion("Window.poll").End()
	w.native().Poll()
}

func (w *Window) processWin32Event(e win32.Event) {
	switch e.Kind {
	case win32.Close:
		w.RequestClose()
	case win32.Focus:
		w.becameActive()
	case win32.Blur:
		w.becameInactive()
	case win32.Move:
		w.processWindowMoveEvent(&WindowMoveEvent{x: e.X, y: e.Y})
	case win32.DPIChanged:
		old := w.UIScale()
		w.displayScale = float32(e.DPI) / 96
		w.dpmmCache.Store(0)
		if w.UIScale() != old {
			if w.hasNative() && !w.isFullScreen && !w.IsMinimized() {
				if w.game.configured {
					// Display choices are client pixels. Refit against the new monitor and
					// use the new frame metrics instead of scaling the two axes separately.
					if !w.native().Maximized() {
						_, work := w.displayLimits()
						if work.Valid() {
							current := display.Size{Width: w.width, Height: w.height}
							size := w.game.Config.Launch(work, current, current)
							w.native().PlaceScaledClient(size.Width, size.Height, int(e.Bounds.Left), int(e.Bounds.Top))
						}
					}
				} else {
					w.native().SetFrame(e.Bounds)
				}
			}
			w.OnDisplayScaleChanged.Execute()
		}
	case win32.Resize:
		b := e.Bounds
		w.processWindowResizeEvent(&WindowResizeEvent{
			width: b.Width, height: b.Height, left: b.Left, top: b.Top, right: b.Right, bottom: b.Bottom,
		})
		w.resizedFromNativeAPI = true
	case win32.MouseMove:
		if !w.cursorLocked {
			w.processMouseMoveEvent(&MouseMoveWindowEvent{x: e.X, y: e.Y})
		}
	case win32.MouseDelta:
		if w.cursorLocked && !w.scriptedInput {
			w.Mouse.SetMoveDelta(float32(e.X), -float32(e.Y))
		}
	case win32.Touch:
		w.directTouch(int64(e.ContactID), e.ContactState, float32(e.X), float32(e.Y))
	case win32.TouchpadReady:
		w.Touchpad.SetCapabilities(hid.GestureCapabilities{Available: hid.GesturePan | hid.GesturePinch | hid.GestureMomentum | hid.GestureLifecycle})
	case win32.Touchpad:
		g := e.Gesture
		w.nativeGesture(g, matrix.Vec2{g.Pan[0] / 40, g.Pan[1] / 40})
	case win32.MouseScroll:
		if !w.scriptedInput {
			w.Mouse.SetScroll(w.Mouse.ScrollX+e.DeltaX, w.Mouse.ScrollY+e.DeltaY)
		}
	case win32.MouseButton:
		if !e.Down && !w.cursorLocked && !w.scriptedInput {
			// The last sampled move can be several pixels short of the drop.
			w.Mouse.MoveTo(float32(e.X), float32(e.Y), float32(w.width), float32(w.height))
		}
		w.processMouseButtonEvent(&MouseButtonWindowEvent{buttonId: e.Button, action: buttonAction(e.Down), x: e.X, y: e.Y})
	case win32.Text:
		if !w.scriptedInput {
			w.Keyboard.CommitUTF16(uint16(e.Button))
		}
	case win32.Key:
		w.nativeKeyboardButton(&KeyboardButtonWindowEvent{buttonId: e.Button, action: buttonAction(e.Down)})
	case win32.Gamepad:
		c := e.Gamepad
		connection := windowEventGamepadConnectionTypeDisconnected
		if c.Connected {
			connection = windowEventGamepadConnectionTypeConnected
		}
		w.processGamepadStateEvent(&GamepadStateWindowEvent{
			gamepadId: c.ID, connectionType: connection, buttons: c.Buttons,
			leftTrigger: c.LeftTrigger, rightTrigger: c.RightTrigger,
			thumbLX: c.ThumbLX, thumbLY: c.ThumbLY, thumbRX: c.ThumbRX, thumbRY: c.ThumbRY,
		})
	}
}

func buttonAction(down bool) WindowEventButtonType {
	if down {
		return windowEventButtonTypeDown
	}
	return windowEventButtonTypeUp
}

func (w *Window) checkToggleKeyState() map[hid.KeyboardKey]bool {
	caps, num, scroll := win32.ToggleKeys()
	return map[hid.KeyboardKey]bool{
		hid.KeyboardKeyCapsLock:   caps,
		hid.KeyboardKeyNumLock:    num,
		hid.KeyboardKeyScrollLock: scroll,
	}
}

func (w *Window) monitorResolutions() []MonitorResolution {
	native := w.native().MonitorResolutions()
	resolutions := make([]MonitorResolution, len(native))
	for i, r := range native {
		resolutions[i] = MonitorResolution(r)
	}
	return resolutions
}

// errInvalidDPMM is returned when a window, such as a headless one, has no
// size in millimeters. It is made once, so asking does not allocate.
var errInvalidDPMM = errors.New("invalid dpmm")

func (w *Window) sizeMM() (int, int, error) {
	dpmm := w.dotsPerMillimeter()
	if dpmm <= 0 {
		return 0, 0, errInvalidDPMM
	}
	return int(float64(w.width) / dpmm), int(float64(w.height) / dpmm), nil
}

func (w *Window) lockCursor(x, y int) {
	w.cursorLocked = true
	w.native().LockCursor(x, y)
}

func (w *Window) unlockCursor() {
	w.cursorLocked = false
	w.native().UnlockCursor()
}

func (w *Window) confineCursor()                {}
func (w *Window) releaseCursor()                {}
func (w *Window) cHandle() unsafe.Pointer       { return w.handle }
func (w *Window) cInstance() unsafe.Pointer     { return w.instance }
func (w *Window) invalidateMonitorCache()       {}
func (w *Window) getTitleBarMode() TitleBarMode { return w.titleBarMode }
func (w *Window) setTitleBarMode(mode TitleBarMode) {
	if !w.hidden {
		w.native().SetTitleBarMode(int(mode))
	}
}
func (w *Window) cursorStandard()                 { w.native().CursorStandard() }
func (w *Window) cursorHand()                     { w.native().CursorHand() }
func (w *Window) cursorIbeam()                    { w.native().CursorIbeam() }
func (w *Window) cursorSizeAll()                  { w.native().CursorSizeAll() }
func (w *Window) cursorSizeNS()                   { w.native().CursorSizeNS() }
func (w *Window) cursorSizeWE()                   { w.native().CursorSizeWE() }
func (w *Window) copyToClipboard(text string)     { w.native().CopyToClipboard(text) }
func (w *Window) clipboardContents() string       { return w.native().ClipboardContents() }
func (w *Window) dotsPerMillimeter() float64      { return w.native().DotsPerMillimeter() }
func (w *Window) monitorCount() int               { return w.native().MonitorCount() }
func (w *Window) screenSizeMM() (int, int, error) { return w.native().ScreenSizeMM() }
func (w *Window) focus()                          { w.native().Focus() }
func (w *Window) position() (x, y int)            { return w.native().Position() }
func (w *Window) setPosition(x, y int)            { w.native().SetPosition(x, y) }
func (w *Window) setSize(width, height int)       { w.native().SetSize(width, height) }
func (w *Window) removeBorder()                   { w.native().RemoveBorder() }
func (w *Window) addBorder()                      { w.native().AddBorder() }
func (w *Window) showCursor()                     { w.native().ShowCursor() }
func (w *Window) hideCursor()                     { w.native().HideCursor() }
func (w *Window) setFullscreen()                  { w.native().SetFullscreen() }
func (w *Window) setWindowed(width, height int)   { w.native().SetWindowed(width, height) }
func (w *Window) enableRawMouse()                 { w.native().EnableRawMouse() }
func (w *Window) disableRawMouse()                { w.native().DisableRawMouse() }
func (w *Window) setTitle(newTitle string)        { w.native().SetTitle(newTitle) }
func (w *Window) setCursorPosition(x, y int)      { w.native().SetCursorPosition(x, y) }
func (w *Window) setIcon(img image.Image)         { w.native().SetIcon(img) }

func (w *Window) readApplicationAsset(path string) ([]byte, error) {
	return []byte{}, errors.New("windows doesn't support application assets")
}
