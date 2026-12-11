package vulkan

import (
	"unsafe"

	"kaijuengine.com/rendering/vulkan_const"
)

// A Go func value is not a native procedure. Only pass the native trampoline
// and a numeric registration ID across the driver boundary.
type nativeDebugInfo struct {
	SType           vulkan_const.StructureType
	PNext           unsafe.Pointer
	Flags           DebugReportFlags
	Callback, Token uintptr
}
