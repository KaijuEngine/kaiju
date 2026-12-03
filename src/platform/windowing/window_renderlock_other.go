/******************************************************************************/
/* window_renderlock_other.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

//go:build !darwin || ios

package windowing

import "time"

// RenderLock / RenderUnlock are a no-op off macOS. The render/resize
// serialization they provide is only needed for AppKit + CAMetalLayer + MoltenVK;
// other backends do not resize the rendering surface from a separate thread while
// the render loop runs.
func (w *Window) RenderLock()   {}
func (w *Window) RenderUnlock() {}

// IsInLiveResize reports whether the window is currently undergoing an active resize
// or settling from recent resize events. During resize settling, the render thread pauses
// to prevent swapchain thrashing, presentation tearing, and GPU device lost errors.
func (w *Window) IsInLiveResize() bool {
	settle := w.resizeSettleUntilNano.Load()
	if settle == 0 {
		return false
	}
	return time.Now().UnixNano() < settle
}
