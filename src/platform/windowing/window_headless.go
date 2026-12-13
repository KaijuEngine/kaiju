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
// Only the CPU-side state is real: the size never changes, no events arrive,
// and methods that reach the platform (Poll, SetSize, SetPosition, Destroy,
// cursor, clipboard and DPI queries, dialogs) must not be called.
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
