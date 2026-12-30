package vulkan

import (
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/rendering/vulkan_const"
)

// LoaderSupports12 is called after Init and before creating the instance.
// The Vulkan 1.0 loader lacks vkEnumerateInstanceVersion.
func LoaderSupports12() bool {
	loaderMu.Lock()
	defer loaderMu.Unlock()
	if resolve == nil {
		return false
	}
	fn := resolve(nil, "vkEnumerateInstanceVersion")
	var version uint32
	return fn != 0 && vulkan_const.Result(dynlib.Call1(fn, uintptr(unsafe.Pointer(&version)))) == vulkan_const.Success &&
		version >= vulkan_const.ApiVersion12
}

func HasRayQueryCommands(pd PhysicalDevice) bool {
	table := dispatchFor(pd)
	if table[vkGetPhysicalDeviceProperties2] == 0 {
		return false
	}
	for i, cmd := range commands {
		if cmd.kind == rayQuery && table[i] == 0 {
			return false
		}
	}
	return true
}

func GetPhysicalDeviceFeatures2(pd PhysicalDevice, features *PhysicalDeviceFeatures2) bool {
	fn := dispatchFor(pd)[vkGetPhysicalDeviceFeatures2]
	if fn == 0 {
		return false
	}
	dynlib.Call2(fn, uintptr(pd), uintptr(unsafe.Pointer(features)))
	return true
}

func GetBufferDeviceAddress(device Device, info *BufferDeviceAddressInfo) DeviceAddress {
	fn := dispatchFor(device).required(vkGetBufferDeviceAddress)
	return DeviceAddress(dynlib.Call2(fn, uintptr(device), uintptr(unsafe.Pointer(info))))
}

func CreateAccelerationStructureKHR(device Device, create *AccelerationStructureCreateInfoKHR, allocator *AllocationCallbacks, result *AccelerationStructureKHR) vulkan_const.Result {
	fn := dispatchFor(device)[vkCreateAccelerationStructureKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(create)), uintptr(unsafe.Pointer(allocator)), uintptr(unsafe.Pointer(result)))))
}

func DestroyAccelerationStructureKHR(device Device, acceleration AccelerationStructureKHR, allocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyAccelerationStructureKHR)
	dynlib.Call3(fn, uintptr(device), uintptr(acceleration), uintptr(unsafe.Pointer(allocator)))
}

func GetAccelerationStructureDeviceAddressKHR(device Device, info *AccelerationStructureDeviceAddressInfoKHR) DeviceAddress {
	fn := dispatchFor(device).required(vkGetAccelerationStructureDeviceAddressKHR)
	return DeviceAddress(dynlib.Call2(fn, uintptr(device), uintptr(unsafe.Pointer(info))))
}

func GetAccelerationStructureBuildSizesKHR(device Device, kind int32, info *AccelerationStructureBuildGeometryInfoKHR, maxCounts *uint32, sizes *AccelerationStructureBuildSizesInfoKHR) {
	fn := dispatchFor(device).required(vkGetAccelerationStructureBuildSizesKHR)
	dynlib.Call5(fn, uintptr(device), uintptr(kind), uintptr(unsafe.Pointer(info)), uintptr(unsafe.Pointer(maxCounts)), uintptr(unsafe.Pointer(sizes)))
}

func CmdBuildAccelerationStructuresKHR(cmd CommandBuffer, count uint32, infos *AccelerationStructureBuildGeometryInfoKHR, ranges **AccelerationStructureBuildRangeInfoKHR) {
	fn := dispatchFor(cmd).required(vkCmdBuildAccelerationStructuresKHR)
	dynlib.Call4(fn, uintptr(cmd), dynlib.Uint32(count), uintptr(unsafe.Pointer(infos)), uintptr(unsafe.Pointer(ranges)))
}
