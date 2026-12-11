package vulkan

import (
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/rendering/vulkan_const"
)

func createSurface(instance Instance, command int, info unsafe.Pointer, allocator *AllocationCallbacks, surface *Surface) vulkan_const.Result {
	fn := dispatchFor(instance)[command]
	if fn == 0 {
		return vulkan_const.ErrorExtensionNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(instance), uintptr(info), uintptr(unsafe.Pointer(allocator)), uintptr(unsafe.Pointer(surface)))))
}
