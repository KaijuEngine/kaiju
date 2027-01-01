//go:build !android

/******************************************************************************/
/* window_vk_linux.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package windowing

func (w *Window) getInstanceExtensions() []string {
	if w.wayland() != nil {
		return []string{"VK_KHR_surface\x00", "VK_KHR_wayland_surface\x00"}
	}
	return []string{"VK_KHR_surface\x00", "VK_KHR_xlib_surface\x00"}
}
