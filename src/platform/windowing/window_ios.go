package windowing

import (
	"errors"
	"image"
	"unsafe"

	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering/vulkan"
)

// IOSWindow is supplied by the UIKit host. UIKit owns the layer for the
// lifetime of the engine.
type IOSWindow struct {
	Layer         unsafe.Pointer
	Width, Height int
}

// The single full-screen view drives frames. Never block the UIKit thread
// waiting for Vulkan, and drop ticks when rendering takes more than a frame.
var iosFrames = make(chan MonitorResolution, 1)
var iosContacts iosInput

// IOSPointer queues a UIKit contact in view fractions, with a top-left origin.
// StylusActionNone cancels just this contact.
func IOSPointer(id int64, state hid.StylusActionState, pencil bool, x, y, pressure, distance float32) {
	iosContacts.push(motionPoint{id: id, state: state, pen: pencil, x: x, y: y,
		pressure: pressure, distance: distance, cancelContact: state == hid.StylusActionNone})
}

func IOSCancelInput() { iosContacts.cancel() }

func IOSDisplayFrame(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	select {
	case iosFrames <- MonitorResolution{Width: width, Height: height}:
	default:
	}
}

func (w *Window) createWindow(_ string, _, _ int, state any) {
	view, ok := state.(IOSWindow)
	if !ok || view.Layer == nil || view.Width <= 0 || view.Height <= 0 {
		w.fatalFromNativeAPI = true
		return
	}
	w.handle = view.Layer
	w.x, w.y, w.left, w.top = 0, 0, 0, 0
	w.width, w.height = view.Width, view.Height
	w.right, w.bottom = w.width, w.height
	w.isFocused, w.isFullScreen = true, true
}

func (w *Window) poll() {
	size := <-iosFrames
	if size.Width != w.width || size.Height != w.height {
		x, y := int32(size.Width), int32(size.Height)
		w.processWindowResizeEvent(&WindowResizeEvent{width: x, height: y, right: x, bottom: y})
		w.resizedFromNativeAPI = true
	}
	iosKeys.drain()
	iosContacts.drain(w)
}

func getInstanceExtensions() []string                         { return vulkan.GetRequiredInstanceExtensions() }
func destroyWindow(unsafe.Pointer)                            {}
func (*Window) checkToggleKeyState() map[hid.KeyboardKey]bool { return nil }
func (*Window) copyToClipboard(string)                        {}
func (*Window) clipboardContents() string                     { return "" }
func (*Window) invalidateMonitorCache()                       {}
func (*Window) monitorCount() int                             { return 1 }
func (w *Window) monitorResolutions() []MonitorResolution {
	return []MonitorResolution{{Width: w.width, Height: w.height}}
}
func (*Window) dotsPerMillimeter() float64                  { return headlessDotsPerMillimeter }
func (w *Window) sizeMM() (int, int, error)                 { return w.headlessSizeMM() }
func (w *Window) screenSizeMM() (int, int, error)           { return w.sizeMM() }
func (*Window) readApplicationAsset(string) ([]byte, error) { return nil, errors.ErrUnsupported }

// UIKit controls placement and chrome. Desktop cursor operations are inert.
func (w *Window) cHandle() unsafe.Pointer           { return w.handle }
func (w *Window) cInstance() unsafe.Pointer         { return w.instance }
func (w *Window) showWindow()                       {}
func (w *Window) cursorStandard()                   {}
func (w *Window) cursorHand()                       {}
func (w *Window) cursorIbeam()                      {}
func (w *Window) cursorSizeAll()                    {}
func (w *Window) cursorSizeNS()                     {}
func (w *Window) cursorSizeWE()                     {}
func (w *Window) focus()                            {}
func (w *Window) position() (x, y int)              { return 0, 0 }
func (w *Window) setPosition(x, y int)              {}
func (w *Window) setSize(width, height int)         {}
func (w *Window) removeBorder()                     {}
func (w *Window) addBorder()                        {}
func (w *Window) showCursor()                       {}
func (w *Window) hideCursor()                       {}
func (w *Window) lockCursor(x, y int)               {}
func (w *Window) unlockCursor()                     {}
func (w *Window) confineCursor()                    {}
func (w *Window) releaseCursor()                    {}
func (w *Window) setFullscreen()                    {}
func (w *Window) setWindowed(width, height int)     {}
func (w *Window) enableRawMouse()                   {}
func (w *Window) disableRawMouse()                  {}
func (w *Window) setTitle(newTitle string)          {}
func (w *Window) setTitleBarMode(mode TitleBarMode) {}
func (w *Window) getTitleBarMode() TitleBarMode     { return w.titleBarMode }
func (w *Window) setCursorPosition(x, y int)        {}
func (w *Window) setIcon(img image.Image)           {}
func (w *Window) setFileDropEnabled(enabled bool)   {}
