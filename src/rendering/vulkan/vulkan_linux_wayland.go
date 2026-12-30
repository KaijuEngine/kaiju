//go:build linux && !android && wayland

/******************************************************************************/
/* vulkan_linux_wayland.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package vulkan

import (
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/rendering/vulkan_const"
)

// Linux Wayland type flags
type WaylandSurfaceCreateFlags uint32

// Linux Wayland type struct
type WaylandSurfaceCreateInfo struct {
	SType   vulkan_const.StructureType
	PNext   unsafe.Pointer
	Flags   WaylandSurfaceCreateFlags
	Display uintptr
	Surface uintptr
}

// CreateWaylandSurface function as declared in https://registry.khronos.org/vulkan/specs/1.3-extensions/man/html/vkCreateWaylandSurfaceKHR.html
func CreateWaylandSurface(instance Instance, info *WaylandSurfaceCreateInfo, pAllocator *AllocationCallbacks, pSurface *Surface) {
	createSurface(instance, vkCreateWaylandSurfaceKHR, unsafe.Pointer(info), pAllocator, pSurface)
}

func GetPhysicalDeviceWaylandPresentationSupport(physicalDevice PhysicalDevice, queueFamilyIndex uint32, display uintptr) bool {
	fn := dispatchFor(physicalDevice)[vkGetPhysicalDeviceWaylandPresentationSupportKHR]
	return fn != 0 && uint32(dynlib.Call3(fn, uintptr(physicalDevice), dynlib.Uint32(queueFamilyIndex), display)) != 0
}
