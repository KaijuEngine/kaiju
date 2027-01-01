//go:build darwin && !ios

/******************************************************************************/
/* window.darwin.vk.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package windowing

func (*Window) getInstanceExtensions() []string {
	return []string{"VK_KHR_surface\x00", "VK_MVK_macos_surface\x00"}
}
