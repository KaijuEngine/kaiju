//go:build linux && !android

/******************************************************************************/
/* vulkan_xlib.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package vulkan

import (
	"unsafe"

	"kaijuengine.com/rendering/vulkan_const"
)

type xlibInfo struct {
	SType   vulkan_const.StructureType
	PNext   unsafe.Pointer
	Flags   uint32
	Display unsafe.Pointer
	Window  uintptr
}

func XlibSurfaceCreateInfoKHRHelper(window, display unsafe.Pointer, instance Instance, surface *Surface) vulkan_const.Result {
	info := xlibInfo{SType: vulkan_const.StructureTypeXlibSurfaceCreateInfo, Display: display, Window: *(*uintptr)(window)}
	return createSurface(instance, vkCreateXlibSurfaceKHR, unsafe.Pointer(&info), nil, surface)
}
