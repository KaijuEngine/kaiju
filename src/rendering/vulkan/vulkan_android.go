/******************************************************************************/
/* vulkan_android.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package vulkan

import (
	"unsafe"

	"kaijuengine.com/rendering/vulkan_const"
)

const (
	// UsePlatformAndroid as defined in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html
	UsePlatformAndroid = 1
	// KhrAndroidSurface as defined in vulkan/vulkan.h:3669
	KhrAndroidSurface = 1
	// KhrAndroidSurfaceSpecVersion as defined in vulkan/vulkan.h:3672
	KhrAndroidSurfaceSpecVersion = 6
	// KhrAndroidSurfaceExtensionName as defined in vulkan/vulkan.h:3673
	KhrAndroidSurfaceExtensionName = "VK_KHR_android_surface"
)

type ANativeWindow struct{ _ [0]byte }

func CreateAndroidSurfaceHelper(window unsafe.Pointer, instance Instance, surface *Surface) vulkan_const.Result {
	info := AndroidSurfaceCreateInfo{SType: vulkan_const.StructureTypeAndroidSurfaceCreateInfo, Window: (*ANativeWindow)(window)}
	return CreateAndroidSurface(instance, &info, nil, surface)
}

type AndroidSurfaceCreateFlags uint32
type AndroidSurfaceCreateInfo struct {
	SType  vulkan_const.StructureType
	PNext  unsafe.Pointer
	Flags  AndroidSurfaceCreateFlags
	Window *ANativeWindow
}

func GetRequiredInstanceExtensions() []string {
	return []string{
		"VK_KHR_surface\x00",
		"VK_KHR_android_surface\x00",
	}
}

func CreateWindowSurface(instance Instance, window uintptr, allocator *AllocationCallbacks, surface *Surface) vulkan_const.Result {
	info := AndroidSurfaceCreateInfo{SType: vulkan_const.StructureTypeAndroidSurfaceCreateInfo, Window: (*ANativeWindow)(unsafe.Pointer(window))}
	return CreateAndroidSurface(instance, &info, allocator, surface)
}
func CreateAndroidSurface(instance Instance, info *AndroidSurfaceCreateInfo, allocator *AllocationCallbacks, surface *Surface) vulkan_const.Result {
	return createSurface(instance, vkCreateAndroidSurfaceKHR, unsafe.Pointer(info), allocator, surface)
}
