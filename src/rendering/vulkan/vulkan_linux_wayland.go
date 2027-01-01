//go:build linux && !android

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

// WaylandSurfaceCreateFlags contains the flags for a Wayland surface.
type WaylandSurfaceCreateFlags uint32

// WaylandSurfaceCreateInfo describes the Wayland display and surface.
type WaylandSurfaceCreateInfo struct {
	SType   vulkan_const.StructureType
	PNext   unsafe.Pointer
	Flags   WaylandSurfaceCreateFlags
	Display uintptr
	Surface uintptr
}

// WaylandSurfaceCreateInfoKHRHelper creates a presentation surface using the
// wl_surface and wl_display owned by the window. Report missing extensions
// and driver errors to the renderer just as the Xlib path does.
func WaylandSurfaceCreateInfoKHRHelper(window, display unsafe.Pointer, instance Instance, surface *Surface) vulkan_const.Result {
	info := WaylandSurfaceCreateInfo{
		SType:   vulkan_const.StructureTypeWaylandSurfaceCreateInfo,
		Display: uintptr(display), Surface: uintptr(window),
	}
	return createSurface(instance, vkCreateWaylandSurfaceKHR, unsafe.Pointer(&info), nil, surface)
}

// CreateWaylandSurface calls vkCreateWaylandSurfaceKHR.
func CreateWaylandSurface(instance Instance, info *WaylandSurfaceCreateInfo, pAllocator *AllocationCallbacks, pSurface *Surface) {
	createSurface(instance, vkCreateWaylandSurfaceKHR, unsafe.Pointer(info), pAllocator, pSurface)
}

// GetPhysicalDeviceWaylandPresentationSupport checks whether a queue family
// can present to the given Wayland display.
func GetPhysicalDeviceWaylandPresentationSupport(physicalDevice PhysicalDevice, queueFamilyIndex uint32, display uintptr) bool {
	fn := dispatchFor(physicalDevice)[vkGetPhysicalDeviceWaylandPresentationSupportKHR]
	return fn != 0 && uint32(dynlib.Call3(fn, uintptr(physicalDevice), dynlib.Uint32(queueFamilyIndex), display)) != 0
}
