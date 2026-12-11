//go:build windows

/******************************************************************************/
/* vulkan_windows.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package vulkan

import (
	"unsafe"

	"kaijuengine.com/rendering/vulkan_const"
)

type win32Info struct {
	SType           vulkan_const.StructureType
	PNext           unsafe.Pointer
	Flags           uint32
	HInstance, HWND unsafe.Pointer
}

func Win32SurfaceCreateInfoKHRHelper(hwnd, hInstance unsafe.Pointer, instance Instance, surface *Surface) vulkan_const.Result {
	info := win32Info{SType: vulkan_const.StructureTypeWin32SurfaceCreateInfo, HInstance: hInstance, HWND: hwnd}
	return createSurface(instance, vkCreateWin32SurfaceKHR, unsafe.Pointer(&info), nil, surface)
}
