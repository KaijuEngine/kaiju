//go:build !windows

package vulkan

import "kaijuengine.com/rendering/vulkan_const"

// There is no foreign-thread callback bridge on Unix. The validation layer
// still logs normally. Never pass a Go function pointer to a driver.
func prepareDebug(*DebugReportCallbackCreateInfo) (*nativeDebugInfo, uintptr, bool) {
	return nil, 0, false
}
func finishDebug(uintptr, vulkan_const.Result, *DebugReportCallback) {}
func forgetDebug(DebugReportCallback)                                {}
