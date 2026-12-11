/******************************************************************************/
/* vulkan_ios.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package vulkan

import (
	"unsafe"

	"kaijuengine.com/rendering/vulkan_const"
)

const (
	// UsePlatformIos means enabled support of MoltenVK.
	UsePlatformIos = 1
	// MvkIosSurface as defined in vulkan/vulkan.h:5765
	MvkIosSurface = 1
	// MvkIosSurfaceSpecVersion as defined in vulkan/vulkan.h:5766
	MvkIosSurfaceSpecVersion = 2
	// MvkIosSurfaceExtensionName as defined in vulkan/vulkan.h:5767
	MvkIosSurfaceExtensionName = "VK_MVK_ios_surface"
	// MvkMoltenvkSpecVersion as defined in moltenVK/vk_mvk_moltenvk.h:28
	MvkMoltenvkSpecVersion = 1
	// MvkMoltenvkExtensionName as defined in moltenVK/vk_mvk_moltenvk.h:29
	MvkMoltenvkExtensionName = "VK_MVK_moltenvk"
)

type IOSSurfaceCreateFlagsMVK uint32
type IOSSurfaceCreateInfoMVK struct {
	SType vulkan_const.StructureType
	PNext unsafe.Pointer
	Flags IOSSurfaceCreateFlagsMVK
	PView unsafe.Pointer
}

func GetRequiredInstanceExtensions() []string {
	return []string{
		"VK_KHR_surface\x00",
		"VK_MVK_ios_surface\x00",
	}
}

func CreateWindowSurface(instance Instance, window uintptr, allocator *AllocationCallbacks, surface *Surface) vulkan_const.Result {
	info := IOSSurfaceCreateInfoMVK{SType: vulkan_const.StructureTypeIosSurfaceCreateInfoMvk, PView: unsafe.Pointer(window)}
	return CreateIOSSurfaceMVK(instance, &info, allocator, surface)
}
func CreateIOSSurfaceMVK(instance Instance, info *IOSSurfaceCreateInfoMVK, allocator *AllocationCallbacks, surface *Surface) vulkan_const.Result {
	return createSurface(instance, vkCreateIOSSurfaceMVK, unsafe.Pointer(info), allocator, surface)
}
