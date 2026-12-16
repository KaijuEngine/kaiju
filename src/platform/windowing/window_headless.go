/******************************************************************************/
/* window_headless.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package windowing

import "kaijuengine.com/platform/hid"

// NewHeadless returns a Window that reports a client area of width x height
// pixels and has ready-to-use input devices, but has no native window, GPU
// surface or event pump behind it. It is meant for tests and benchmarks that
// drive engine systems such as UI layout without a display. A bare
// &Window{} has a 0 x 0 client area, which the engine treats as a minimized
// window, and its client size is otherwise only set by the platform.
//
// Only the CPU-side state is real: the size never changes and no events
// arrive. Cursor changes, CSS cursors included, reach no platform, and display
// queries (DotsPerMillimeter, SizeMM, ScreenSizeMM, the monitor queries)
// report one standard 96 DPI display the size of the window, so UI code that
// changes the cursor or measures the display runs headless on every platform.
// A bare &Window{} supports those same queries at 0 x 0. Poll updates the
// cursor from injected input without pumping native events and requires the
// initialized devices from NewHeadless. Other methods that reach the platform
// (SetSize, SetPosition, Destroy, clipboard, dialogs) must not be called.
func NewHeadless(width, height int) *Window {
	w := &Window{
		Keyboard: hid.NewKeyboard(),
		Mouse:    hid.NewMouse(),
		Touch:    hid.NewTouch(),
		Stylus:   hid.NewStylus(),
		Gamepad:  hid.NewGamepad(),
		width:    width,
		height:   height,
		right:    width,
		bottom:   height,
	}
	w.Cursor = hid.NewCursor(&w.Mouse, &w.Touch, &w.Stylus)
	return w
}

// headlessDotsPerMillimeter is the density a window without a native window
// reports: a standard 96 DPI display.
const headlessDotsPerMillimeter = 96 / 25.4

// headlessSizeMM returns the size of w in millimeters at
// headlessDotsPerMillimeter, for a window without a native window.
func (w *Window) headlessSizeMM() (int, int, error) {
	return int(float64(w.width) / headlessDotsPerMillimeter),
		int(float64(w.height) / headlessDotsPerMillimeter), nil
}
