/******************************************************************************/
/* vulkan.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package vulkan

import (
	"math"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/rendering/vulkan_const"
)

// Keep pointer conversions in the dynlib.CallN expression. Its uintptrescapes
// contract gives the driver stable input and output storage for the entire
// call, including variable-length arrays and nested create-info pointers.

// CreateInstance function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateInstance.html
func CreateInstance(pCreateInfo *InstanceCreateInfo, pAllocator *AllocationCallbacks, pInstance *Instance) vulkan_const.Result {
	table := globalDispatch()
	fn := table[vkCreateInstance]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pInstance)))))
}

// DestroyInstance function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyInstance.html
func DestroyInstance(instance Instance, pAllocator *AllocationCallbacks) {
	table := dispatchFor(instance)
	fn := table[vkDestroyInstance]
	if fn == 0 {
		fn = destroyProc(instance)
		if fn == 0 {
			return
		}
	}
	dynlib.Call2(fn, uintptr(instance), uintptr(unsafe.Pointer(pAllocator)))
	release(table, nil, NullCommandPool)
}

// EnumeratePhysicalDevices function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkEnumeratePhysicalDevices.html
func EnumeratePhysicalDevices(instance Instance, pPhysicalDeviceCount *uint32, pPhysicalDevices *PhysicalDevice) vulkan_const.Result {
	table := dispatchFor(instance)
	fn := table[vkEnumeratePhysicalDevices]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	res := vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(instance), uintptr(unsafe.Pointer(pPhysicalDeviceCount)), uintptr(unsafe.Pointer(pPhysicalDevices)))))
	if pPhysicalDevices != nil && (res == vulkan_const.Success || res == vulkan_const.Incomplete) {
		for _, pd := range unsafe.Slice(pPhysicalDevices, *pPhysicalDeviceCount) {
			bind(pd, table, nil, NullCommandPool)
		}
	}
	return res
}

// GetPhysicalDeviceFeatures function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetPhysicalDeviceFeatures.html
func GetPhysicalDeviceFeatures(physicalDevice PhysicalDevice, pFeatures *PhysicalDeviceFeatures) {
	fn := dispatchFor(physicalDevice).required(vkGetPhysicalDeviceFeatures)
	dynlib.Call2(fn, uintptr(physicalDevice), uintptr(unsafe.Pointer(pFeatures)))
}

// GetPhysicalDeviceFormatProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetPhysicalDeviceFormatProperties.html
func GetPhysicalDeviceFormatProperties(physicalDevice PhysicalDevice, format vulkan_const.Format, pFormatProperties *FormatProperties) {
	fn := dispatchFor(physicalDevice).required(vkGetPhysicalDeviceFormatProperties)
	dynlib.Call3(fn, uintptr(physicalDevice), uintptr(format), uintptr(unsafe.Pointer(pFormatProperties)))
}

// GetPhysicalDeviceImageFormatProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetPhysicalDeviceImageFormatProperties.html
func GetPhysicalDeviceImageFormatProperties(physicalDevice PhysicalDevice, format vulkan_const.Format, kind vulkan_const.ImageType, tiling vulkan_const.ImageTiling, usage ImageUsageFlags, flags ImageCreateFlags, pImageFormatProperties *ImageFormatProperties) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkGetPhysicalDeviceImageFormatProperties]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call7(fn, uintptr(physicalDevice), uintptr(format), uintptr(kind), uintptr(tiling), dynlib.Uint32(usage), dynlib.Uint32(flags), uintptr(unsafe.Pointer(pImageFormatProperties)))))
}

// GetPhysicalDeviceProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetPhysicalDeviceProperties.html
func GetPhysicalDeviceProperties(physicalDevice PhysicalDevice, pProperties *PhysicalDeviceProperties) {
	fn := dispatchFor(physicalDevice).required(vkGetPhysicalDeviceProperties)
	dynlib.Call2(fn, uintptr(physicalDevice), uintptr(unsafe.Pointer(pProperties)))
}

// GetPhysicalDeviceProperties2 returns false on Vulkan 1.0 loaders.
func GetPhysicalDeviceProperties2(physicalDevice PhysicalDevice, properties *PhysicalDeviceProperties2) bool {
	fn := dispatchFor(physicalDevice)[vkGetPhysicalDeviceProperties2]
	if fn == 0 {
		return false
	}
	dynlib.Call2(fn, uintptr(physicalDevice), uintptr(unsafe.Pointer(properties)))
	return true
}

// GetPhysicalDeviceQueueFamilyProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetPhysicalDeviceQueueFamilyProperties.html
func GetPhysicalDeviceQueueFamilyProperties(physicalDevice PhysicalDevice, pQueueFamilyPropertyCount *uint32, pQueueFamilyProperties *QueueFamilyProperties) {
	fn := dispatchFor(physicalDevice).required(vkGetPhysicalDeviceQueueFamilyProperties)
	dynlib.Call3(fn, uintptr(physicalDevice), uintptr(unsafe.Pointer(pQueueFamilyPropertyCount)), uintptr(unsafe.Pointer(pQueueFamilyProperties)))
}

// GetPhysicalDeviceMemoryProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetPhysicalDeviceMemoryProperties.html
func GetPhysicalDeviceMemoryProperties(physicalDevice PhysicalDevice, pMemoryProperties *PhysicalDeviceMemoryProperties) {
	fn := dispatchFor(physicalDevice).required(vkGetPhysicalDeviceMemoryProperties)
	dynlib.Call2(fn, uintptr(physicalDevice), uintptr(unsafe.Pointer(pMemoryProperties)))
}

// CreateDevice function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateDevice.html
func CreateDevice(physicalDevice PhysicalDevice, pCreateInfo *DeviceCreateInfo, pAllocator *AllocationCallbacks, pDevice *Device) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkCreateDevice]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	res := vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(physicalDevice), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pDevice)))))
	if res == vulkan_const.Success {
		bind(*pDevice, table, *pDevice, NullCommandPool)
	}
	return res
}

// DestroyDevice function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyDevice.html
func DestroyDevice(device Device, pAllocator *AllocationCallbacks) {
	table := dispatchFor(device)
	fn := table.required(vkDestroyDevice)
	dynlib.Call2(fn, uintptr(device), uintptr(unsafe.Pointer(pAllocator)))
	release(table, device, NullCommandPool)
}

// EnumerateInstanceExtensionProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkEnumerateInstanceExtensionProperties.html
func EnumerateInstanceExtensionProperties(pLayerName *string, pPropertyCount *uint32, pProperties *ExtensionProperties) vulkan_const.Result {
	table := globalDispatch()
	fn := table[vkEnumerateInstanceExtensionProperties]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(unsafe.Pointer(stringPtr(pLayerName))), uintptr(unsafe.Pointer(pPropertyCount)), uintptr(unsafe.Pointer(pProperties)))))
}

// EnumerateDeviceExtensionProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkEnumerateDeviceExtensionProperties.html
func EnumerateDeviceExtensionProperties(physicalDevice PhysicalDevice, pLayerName *string, pPropertyCount *uint32, pProperties *ExtensionProperties) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkEnumerateDeviceExtensionProperties]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(physicalDevice), uintptr(unsafe.Pointer(stringPtr(pLayerName))), uintptr(unsafe.Pointer(pPropertyCount)), uintptr(unsafe.Pointer(pProperties)))))
}

// EnumerateInstanceLayerProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkEnumerateInstanceLayerProperties.html
func EnumerateInstanceLayerProperties(pPropertyCount *uint32, pProperties *LayerProperties) vulkan_const.Result {
	table := globalDispatch()
	fn := table[vkEnumerateInstanceLayerProperties]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call2(fn, uintptr(unsafe.Pointer(pPropertyCount)), uintptr(unsafe.Pointer(pProperties)))))
}

// EnumerateDeviceLayerProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkEnumerateDeviceLayerProperties.html
func EnumerateDeviceLayerProperties(physicalDevice PhysicalDevice, pPropertyCount *uint32, pProperties *LayerProperties) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkEnumerateDeviceLayerProperties]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(physicalDevice), uintptr(unsafe.Pointer(pPropertyCount)), uintptr(unsafe.Pointer(pProperties)))))
}

// GetDeviceQueue function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetDeviceQueue.html
func GetDeviceQueue(device Device, queueFamilyIndex uint32, queueIndex uint32, pQueue *Queue) {
	table := dispatchFor(device)
	fn := table.required(vkGetDeviceQueue)
	dynlib.Call4(fn, uintptr(device), dynlib.Uint32(queueFamilyIndex), dynlib.Uint32(queueIndex), uintptr(unsafe.Pointer(pQueue)))
	bind(*pQueue, table, device, NullCommandPool)
}

// QueueSubmit function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkQueueSubmit.html
func QueueSubmit(queue Queue, submitCount uint32, pSubmits *SubmitInfo, fence Fence) vulkan_const.Result {
	table := dispatchFor(queue)
	fn := table[vkQueueSubmit]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(queue), dynlib.Uint32(submitCount), uintptr(unsafe.Pointer(pSubmits)), uintptr(fence))))
}

// QueueWaitIdle function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkQueueWaitIdle.html
func QueueWaitIdle(queue Queue) vulkan_const.Result {
	table := dispatchFor(queue)
	fn := table[vkQueueWaitIdle]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call1(fn, uintptr(queue))))
}

// DeviceWaitIdle function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDeviceWaitIdle.html
func DeviceWaitIdle(device Device) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkDeviceWaitIdle]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call1(fn, uintptr(device))))
}

// AllocateMemory function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkAllocateMemory.html
func AllocateMemory(device Device, pAllocateInfo *MemoryAllocateInfo, pAllocator *AllocationCallbacks, pMemory *DeviceMemory) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkAllocateMemory]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pAllocateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pMemory)))))
}

// FreeMemory function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkFreeMemory.html
func FreeMemory(device Device, memory DeviceMemory, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkFreeMemory)
	dynlib.Call3(fn, uintptr(device), uintptr(memory), uintptr(unsafe.Pointer(pAllocator)))
}

// MapMemory function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkMapMemory.html
func MapMemory(device Device, memory DeviceMemory, offset DeviceSize, size DeviceSize, flags MemoryMapFlags, ppData *unsafe.Pointer) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkMapMemory]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call6(fn, uintptr(device), uintptr(memory), uintptr(offset), uintptr(size), dynlib.Uint32(flags), uintptr(unsafe.Pointer(ppData)))))
}

// UnmapMemory function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkUnmapMemory.html
func UnmapMemory(device Device, memory DeviceMemory) {
	fn := dispatchFor(device).required(vkUnmapMemory)
	dynlib.Call2(fn, uintptr(device), uintptr(memory))
}

// FlushMappedMemoryRanges function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkFlushMappedMemoryRanges.html
func FlushMappedMemoryRanges(device Device, memoryRangeCount uint32, pMemoryRanges *MappedMemoryRange) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkFlushMappedMemoryRanges]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(device), dynlib.Uint32(memoryRangeCount), uintptr(unsafe.Pointer(pMemoryRanges)))))
}

// InvalidateMappedMemoryRanges function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkInvalidateMappedMemoryRanges.html
func InvalidateMappedMemoryRanges(device Device, memoryRangeCount uint32, pMemoryRanges *MappedMemoryRange) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkInvalidateMappedMemoryRanges]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(device), dynlib.Uint32(memoryRangeCount), uintptr(unsafe.Pointer(pMemoryRanges)))))
}

// GetDeviceMemoryCommitment function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetDeviceMemoryCommitment.html
func GetDeviceMemoryCommitment(device Device, memory DeviceMemory, pCommittedMemoryInBytes *DeviceSize) {
	fn := dispatchFor(device).required(vkGetDeviceMemoryCommitment)
	dynlib.Call3(fn, uintptr(device), uintptr(memory), uintptr(unsafe.Pointer(pCommittedMemoryInBytes)))
}

// BindBufferMemory function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkBindBufferMemory.html
func BindBufferMemory(device Device, buffer Buffer, memory DeviceMemory, memoryOffset DeviceSize) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkBindBufferMemory]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(buffer), uintptr(memory), uintptr(memoryOffset))))
}

// BindImageMemory function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkBindImageMemory.html
func BindImageMemory(device Device, image Image, memory DeviceMemory, memoryOffset DeviceSize) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkBindImageMemory]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(image), uintptr(memory), uintptr(memoryOffset))))
}

// GetBufferMemoryRequirements function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetBufferMemoryRequirements.html
func GetBufferMemoryRequirements(device Device, buffer Buffer, pMemoryRequirements *MemoryRequirements) {
	fn := dispatchFor(device).required(vkGetBufferMemoryRequirements)
	dynlib.Call3(fn, uintptr(device), uintptr(buffer), uintptr(unsafe.Pointer(pMemoryRequirements)))
}

// GetImageMemoryRequirements function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetImageMemoryRequirements.html
func GetImageMemoryRequirements(device Device, image Image, pMemoryRequirements *MemoryRequirements) {
	fn := dispatchFor(device).required(vkGetImageMemoryRequirements)
	dynlib.Call3(fn, uintptr(device), uintptr(image), uintptr(unsafe.Pointer(pMemoryRequirements)))
}

// GetImageSparseMemoryRequirements function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetImageSparseMemoryRequirements.html
func GetImageSparseMemoryRequirements(device Device, image Image, pSparseMemoryRequirementCount *uint32, pSparseMemoryRequirements *SparseImageMemoryRequirements) {
	fn := dispatchFor(device).required(vkGetImageSparseMemoryRequirements)
	dynlib.Call4(fn, uintptr(device), uintptr(image), uintptr(unsafe.Pointer(pSparseMemoryRequirementCount)), uintptr(unsafe.Pointer(pSparseMemoryRequirements)))
}

// GetPhysicalDeviceSparseImageFormatProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetPhysicalDeviceSparseImageFormatProperties.html
func GetPhysicalDeviceSparseImageFormatProperties(physicalDevice PhysicalDevice, format vulkan_const.Format, kind vulkan_const.ImageType, samples vulkan_const.SampleCountFlagBits, usage ImageUsageFlags, tiling vulkan_const.ImageTiling, pPropertyCount *uint32, pProperties *SparseImageFormatProperties) {
	fn := dispatchFor(physicalDevice).required(vkGetPhysicalDeviceSparseImageFormatProperties)
	dynlib.Call8(fn, uintptr(physicalDevice), uintptr(format), uintptr(kind), uintptr(samples), dynlib.Uint32(usage), uintptr(tiling), uintptr(unsafe.Pointer(pPropertyCount)), uintptr(unsafe.Pointer(pProperties)))
}

// QueueBindSparse function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkQueueBindSparse.html
func QueueBindSparse(queue Queue, bindInfoCount uint32, pBindInfo *BindSparseInfo, fence Fence) vulkan_const.Result {
	table := dispatchFor(queue)
	fn := table[vkQueueBindSparse]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(queue), dynlib.Uint32(bindInfoCount), uintptr(unsafe.Pointer(pBindInfo)), uintptr(fence))))
}

// CreateFence function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateFence.html
func CreateFence(device Device, pCreateInfo *FenceCreateInfo, pAllocator *AllocationCallbacks, pFence *Fence) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateFence]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pFence)))))
}

// DestroyFence function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyFence.html
func DestroyFence(device Device, fence Fence, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyFence)
	dynlib.Call3(fn, uintptr(device), uintptr(fence), uintptr(unsafe.Pointer(pAllocator)))
}

// ResetFences function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkResetFences.html
func ResetFences(device Device, fenceCount uint32, pFences *Fence) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkResetFences]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(device), dynlib.Uint32(fenceCount), uintptr(unsafe.Pointer(pFences)))))
}

// GetFenceStatus function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetFenceStatus.html
func GetFenceStatus(device Device, fence Fence) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkGetFenceStatus]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call2(fn, uintptr(device), uintptr(fence))))
}

// WaitForFences function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkWaitForFences.html
func WaitForFences(device Device, fenceCount uint32, pFences *Fence, waitAll Bool32, timeout uint64) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkWaitForFences]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call5(fn, uintptr(device), dynlib.Uint32(fenceCount), uintptr(unsafe.Pointer(pFences)), dynlib.Uint32(waitAll), uintptr(timeout))))
}

// CreateSemaphore function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateSemaphore.html
func CreateSemaphore(device Device, pCreateInfo *SemaphoreCreateInfo, pAllocator *AllocationCallbacks, pSemaphore *Semaphore) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateSemaphore]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pSemaphore)))))
}

// DestroySemaphore function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroySemaphore.html
func DestroySemaphore(device Device, semaphore Semaphore, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroySemaphore)
	dynlib.Call3(fn, uintptr(device), uintptr(semaphore), uintptr(unsafe.Pointer(pAllocator)))
}

// CreateEvent function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateEvent.html
func CreateEvent(device Device, pCreateInfo *EventCreateInfo, pAllocator *AllocationCallbacks, pEvent *Event) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateEvent]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pEvent)))))
}

// DestroyEvent function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyEvent.html
func DestroyEvent(device Device, event Event, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyEvent)
	dynlib.Call3(fn, uintptr(device), uintptr(event), uintptr(unsafe.Pointer(pAllocator)))
}

// GetEventStatus function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetEventStatus.html
func GetEventStatus(device Device, event Event) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkGetEventStatus]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call2(fn, uintptr(device), uintptr(event))))
}

// SetEvent function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkSetEvent.html
func SetEvent(device Device, event Event) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkSetEvent]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call2(fn, uintptr(device), uintptr(event))))
}

// ResetEvent function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkResetEvent.html
func ResetEvent(device Device, event Event) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkResetEvent]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call2(fn, uintptr(device), uintptr(event))))
}

// CreateQueryPool function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateQueryPool.html
func CreateQueryPool(device Device, pCreateInfo *QueryPoolCreateInfo, pAllocator *AllocationCallbacks, pQueryPool *QueryPool) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateQueryPool]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pQueryPool)))))
}

// DestroyQueryPool function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyQueryPool.html
func DestroyQueryPool(device Device, queryPool QueryPool, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyQueryPool)
	dynlib.Call3(fn, uintptr(device), uintptr(queryPool), uintptr(unsafe.Pointer(pAllocator)))
}

// GetQueryPoolResults function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetQueryPoolResults.html
func GetQueryPoolResults(device Device, queryPool QueryPool, firstQuery uint32, queryCount uint32, dataSize uint, pData unsafe.Pointer, stride DeviceSize, flags QueryResultFlags) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkGetQueryPoolResults]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call8(fn, uintptr(device), uintptr(queryPool), dynlib.Uint32(firstQuery), dynlib.Uint32(queryCount), uintptr(dataSize), uintptr(pData), uintptr(stride), dynlib.Uint32(flags))))
}

// CreateBuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateBuffer.html
func CreateBuffer(device Device, pCreateInfo *BufferCreateInfo, pAllocator *AllocationCallbacks, pBuffer *Buffer) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateBuffer]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pBuffer)))))
}

// DestroyBuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyBuffer.html
func DestroyBuffer(device Device, buffer Buffer, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyBuffer)
	dynlib.Call3(fn, uintptr(device), uintptr(buffer), uintptr(unsafe.Pointer(pAllocator)))
}

// CreateBufferView function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateBufferView.html
func CreateBufferView(device Device, pCreateInfo *BufferViewCreateInfo, pAllocator *AllocationCallbacks, pView *BufferView) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateBufferView]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pView)))))
}

// DestroyBufferView function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyBufferView.html
func DestroyBufferView(device Device, bufferView BufferView, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyBufferView)
	dynlib.Call3(fn, uintptr(device), uintptr(bufferView), uintptr(unsafe.Pointer(pAllocator)))
}

// CreateImage function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateImage.html
func CreateImage(device Device, pCreateInfo *ImageCreateInfo, pAllocator *AllocationCallbacks, pImage *Image) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateImage]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pImage)))))
}

// DestroyImage function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyImage.html
func DestroyImage(device Device, image Image, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyImage)
	dynlib.Call3(fn, uintptr(device), uintptr(image), uintptr(unsafe.Pointer(pAllocator)))
}

// GetImageSubresourceLayout function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetImageSubresourceLayout.html
func GetImageSubresourceLayout(device Device, image Image, pSubresource *ImageSubresource, pLayout *SubresourceLayout) {
	fn := dispatchFor(device).required(vkGetImageSubresourceLayout)
	dynlib.Call4(fn, uintptr(device), uintptr(image), uintptr(unsafe.Pointer(pSubresource)), uintptr(unsafe.Pointer(pLayout)))
}

// CreateImageView function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateImageView.html
func CreateImageView(device Device, pCreateInfo *ImageViewCreateInfo, pAllocator *AllocationCallbacks, pView *ImageView) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateImageView]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pView)))))
}

// DestroyImageView function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyImageView.html
func DestroyImageView(device Device, imageView ImageView, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyImageView)
	dynlib.Call3(fn, uintptr(device), uintptr(imageView), uintptr(unsafe.Pointer(pAllocator)))
}

// CreateShaderModule function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateShaderModule.html
func CreateShaderModule(device Device, pCreateInfo *ShaderModuleCreateInfo, pAllocator *AllocationCallbacks, pShaderModule *ShaderModule) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateShaderModule]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pShaderModule)))))
}

// DestroyShaderModule function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyShaderModule.html
func DestroyShaderModule(device Device, shaderModule ShaderModule, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyShaderModule)
	dynlib.Call3(fn, uintptr(device), uintptr(shaderModule), uintptr(unsafe.Pointer(pAllocator)))
}

// CreatePipelineCache function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreatePipelineCache.html
func CreatePipelineCache(device Device, pCreateInfo *PipelineCacheCreateInfo, pAllocator *AllocationCallbacks, pPipelineCache *PipelineCache) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreatePipelineCache]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pPipelineCache)))))
}

// DestroyPipelineCache function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyPipelineCache.html
func DestroyPipelineCache(device Device, pipelineCache PipelineCache, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyPipelineCache)
	dynlib.Call3(fn, uintptr(device), uintptr(pipelineCache), uintptr(unsafe.Pointer(pAllocator)))
}

// GetPipelineCacheData function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetPipelineCacheData.html
func GetPipelineCacheData(device Device, pipelineCache PipelineCache, pDataSize *uint, pData unsafe.Pointer) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkGetPipelineCacheData]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(pipelineCache), uintptr(unsafe.Pointer(pDataSize)), uintptr(pData))))
}

// MergePipelineCaches function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkMergePipelineCaches.html
func MergePipelineCaches(device Device, dstCache PipelineCache, srcCacheCount uint32, pSrcCaches *PipelineCache) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkMergePipelineCaches]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(dstCache), dynlib.Uint32(srcCacheCount), uintptr(unsafe.Pointer(pSrcCaches)))))
}

// CreateGraphicsPipelines function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateGraphicsPipelines.html
func CreateGraphicsPipelines(device Device, pipelineCache PipelineCache, createInfoCount uint32, pCreateInfos *GraphicsPipelineCreateInfo, pAllocator *AllocationCallbacks, pPipelines *Pipeline) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateGraphicsPipelines]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call6(fn, uintptr(device), uintptr(pipelineCache), dynlib.Uint32(createInfoCount), uintptr(unsafe.Pointer(pCreateInfos)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pPipelines)))))
}

// CreateComputePipelines function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateComputePipelines.html
func CreateComputePipelines(device Device, pipelineCache PipelineCache, createInfoCount uint32, pCreateInfos *ComputePipelineCreateInfo, pAllocator *AllocationCallbacks, pPipelines *Pipeline) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateComputePipelines]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call6(fn, uintptr(device), uintptr(pipelineCache), dynlib.Uint32(createInfoCount), uintptr(unsafe.Pointer(pCreateInfos)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pPipelines)))))
}

// DestroyPipeline function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyPipeline.html
func DestroyPipeline(device Device, pipeline Pipeline, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyPipeline)
	dynlib.Call3(fn, uintptr(device), uintptr(pipeline), uintptr(unsafe.Pointer(pAllocator)))
}

// CreatePipelineLayout function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreatePipelineLayout.html
func CreatePipelineLayout(device Device, pCreateInfo *PipelineLayoutCreateInfo, pAllocator *AllocationCallbacks, pPipelineLayout *PipelineLayout) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreatePipelineLayout]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pPipelineLayout)))))
}

// DestroyPipelineLayout function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyPipelineLayout.html
func DestroyPipelineLayout(device Device, pipelineLayout PipelineLayout, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyPipelineLayout)
	dynlib.Call3(fn, uintptr(device), uintptr(pipelineLayout), uintptr(unsafe.Pointer(pAllocator)))
}

// CreateSampler function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateSampler.html
func CreateSampler(device Device, pCreateInfo *SamplerCreateInfo, pAllocator *AllocationCallbacks, pSampler *Sampler) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateSampler]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pSampler)))))
}

// DestroySampler function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroySampler.html
func DestroySampler(device Device, sampler Sampler, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroySampler)
	dynlib.Call3(fn, uintptr(device), uintptr(sampler), uintptr(unsafe.Pointer(pAllocator)))
}

// CreateDescriptorSetLayout function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateDescriptorSetLayout.html
func CreateDescriptorSetLayout(device Device, pCreateInfo *DescriptorSetLayoutCreateInfo, pAllocator *AllocationCallbacks, pSetLayout *DescriptorSetLayout) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateDescriptorSetLayout]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pSetLayout)))))
}

// DestroyDescriptorSetLayout function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyDescriptorSetLayout.html
func DestroyDescriptorSetLayout(device Device, descriptorSetLayout DescriptorSetLayout, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyDescriptorSetLayout)
	dynlib.Call3(fn, uintptr(device), uintptr(descriptorSetLayout), uintptr(unsafe.Pointer(pAllocator)))
}

// CreateDescriptorPool function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateDescriptorPool.html
func CreateDescriptorPool(device Device, pCreateInfo *DescriptorPoolCreateInfo, pAllocator *AllocationCallbacks, pDescriptorPool *DescriptorPool) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateDescriptorPool]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pDescriptorPool)))))
}

// DestroyDescriptorPool function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyDescriptorPool.html
func DestroyDescriptorPool(device Device, descriptorPool DescriptorPool, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyDescriptorPool)
	dynlib.Call3(fn, uintptr(device), uintptr(descriptorPool), uintptr(unsafe.Pointer(pAllocator)))
}

// ResetDescriptorPool function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkResetDescriptorPool.html
func ResetDescriptorPool(device Device, descriptorPool DescriptorPool, flags DescriptorPoolResetFlags) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkResetDescriptorPool]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(device), uintptr(descriptorPool), dynlib.Uint32(flags))))
}

// AllocateDescriptorSets function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkAllocateDescriptorSets.html
func AllocateDescriptorSets(device Device, pAllocateInfo *DescriptorSetAllocateInfo, pDescriptorSets *DescriptorSet) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkAllocateDescriptorSets]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(device), uintptr(unsafe.Pointer(pAllocateInfo)), uintptr(unsafe.Pointer(pDescriptorSets)))))
}

// FreeDescriptorSets function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkFreeDescriptorSets.html
func FreeDescriptorSets(device Device, descriptorPool DescriptorPool, descriptorSetCount uint32, pDescriptorSets *DescriptorSet) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkFreeDescriptorSets]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(descriptorPool), dynlib.Uint32(descriptorSetCount), uintptr(unsafe.Pointer(pDescriptorSets)))))
}

// UpdateDescriptorSets function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkUpdateDescriptorSets.html
func UpdateDescriptorSets(device Device, descriptorWriteCount uint32, pDescriptorWrites *WriteDescriptorSet, descriptorCopyCount uint32, pDescriptorCopies *CopyDescriptorSet) {
	fn := dispatchFor(device).required(vkUpdateDescriptorSets)
	dynlib.Call5(fn, uintptr(device), dynlib.Uint32(descriptorWriteCount), uintptr(unsafe.Pointer(pDescriptorWrites)), dynlib.Uint32(descriptorCopyCount), uintptr(unsafe.Pointer(pDescriptorCopies)))
}

// CreateFramebuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateFramebuffer.html
func CreateFramebuffer(device Device, pCreateInfo *FramebufferCreateInfo, pAllocator *AllocationCallbacks, pFramebuffer *Framebuffer) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateFramebuffer]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pFramebuffer)))))
}

// DestroyFramebuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyFramebuffer.html
func DestroyFramebuffer(device Device, framebuffer Framebuffer, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyFramebuffer)
	dynlib.Call3(fn, uintptr(device), uintptr(framebuffer), uintptr(unsafe.Pointer(pAllocator)))
}

// CreateRenderPass function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateRenderPass.html
func CreateRenderPass(device Device, pCreateInfo *RenderPassCreateInfo, pAllocator *AllocationCallbacks, pRenderPass *RenderPass) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateRenderPass]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pRenderPass)))))
}

// DestroyRenderPass function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyRenderPass.html
func DestroyRenderPass(device Device, renderPass RenderPass, pAllocator *AllocationCallbacks) {
	fn := dispatchFor(device).required(vkDestroyRenderPass)
	dynlib.Call3(fn, uintptr(device), uintptr(renderPass), uintptr(unsafe.Pointer(pAllocator)))
}

// GetRenderAreaGranularity function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetRenderAreaGranularity.html
func GetRenderAreaGranularity(device Device, renderPass RenderPass, pGranularity *Extent2D) {
	fn := dispatchFor(device).required(vkGetRenderAreaGranularity)
	dynlib.Call3(fn, uintptr(device), uintptr(renderPass), uintptr(unsafe.Pointer(pGranularity)))
}

// CreateCommandPool function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateCommandPool.html
func CreateCommandPool(device Device, pCreateInfo *CommandPoolCreateInfo, pAllocator *AllocationCallbacks, pCommandPool *CommandPool) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateCommandPool]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pCommandPool)))))
}

// DestroyCommandPool function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyCommandPool.html
func DestroyCommandPool(device Device, commandPool CommandPool, pAllocator *AllocationCallbacks) {
	table := dispatchFor(device)
	fn := table.required(vkDestroyCommandPool)
	dynlib.Call3(fn, uintptr(device), uintptr(commandPool), uintptr(unsafe.Pointer(pAllocator)))
	if commandPool != NullCommandPool {
		release(table, device, commandPool)
	}
}

func DestroyCommandPools(device Device, commandPool *CommandPool, count int, pAllocator *AllocationCallbacks) {
	for _, pool := range unsafe.Slice(commandPool, count) {
		DestroyCommandPool(device, pool, pAllocator)
	}
}

// ResetCommandPool function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkResetCommandPool.html
func ResetCommandPool(device Device, commandPool CommandPool, flags CommandPoolResetFlags) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkResetCommandPool]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(device), uintptr(commandPool), dynlib.Uint32(flags))))
}

// AllocateCommandBuffers function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkAllocateCommandBuffers.html
func AllocateCommandBuffers(device Device, pAllocateInfo *CommandBufferAllocateInfo, pCommandBuffers *CommandBuffer) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkAllocateCommandBuffers]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	res := vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(device), uintptr(unsafe.Pointer(pAllocateInfo)), uintptr(unsafe.Pointer(pCommandBuffers)))))
	if res == vulkan_const.Success {
		for _, cb := range unsafe.Slice(pCommandBuffers, pAllocateInfo.CommandBufferCount) {
			bind(cb, table, device, pAllocateInfo.CommandPool)
		}
	}
	return res
}

// FreeCommandBuffers function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkFreeCommandBuffers.html
func FreeCommandBuffers(device Device, commandPool CommandPool, commandBufferCount uint32, pCommandBuffers *CommandBuffer) {
	table := dispatchFor(device)
	fn := table.required(vkFreeCommandBuffers)
	dynlib.Call4(fn, uintptr(device), uintptr(commandPool), dynlib.Uint32(commandBufferCount), uintptr(unsafe.Pointer(pCommandBuffers)))
	for _, cb := range unsafe.Slice(pCommandBuffers, commandBufferCount) {
		bindings.Delete(cb)
	}
}

// BeginCommandBuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkBeginCommandBuffer.html
func BeginCommandBuffer(commandBuffer CommandBuffer, pBeginInfo *CommandBufferBeginInfo) vulkan_const.Result {
	table := dispatchFor(commandBuffer)
	fn := table[vkBeginCommandBuffer]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call2(fn, uintptr(commandBuffer), uintptr(unsafe.Pointer(pBeginInfo)))))
}

// EndCommandBuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkEndCommandBuffer.html
func EndCommandBuffer(commandBuffer CommandBuffer) vulkan_const.Result {
	table := dispatchFor(commandBuffer)
	fn := table[vkEndCommandBuffer]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call1(fn, uintptr(commandBuffer))))
}

// ResetCommandBuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkResetCommandBuffer.html
func ResetCommandBuffer(commandBuffer CommandBuffer, flags CommandBufferResetFlags) vulkan_const.Result {
	table := dispatchFor(commandBuffer)
	fn := table[vkResetCommandBuffer]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call2(fn, uintptr(commandBuffer), dynlib.Uint32(flags))))
}

// CmdBindPipeline function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdBindPipeline.html
func CmdBindPipeline(commandBuffer CommandBuffer, pipelineBindPoint vulkan_const.PipelineBindPoint, pipeline Pipeline) {
	fn := dispatchFor(commandBuffer).required(vkCmdBindPipeline)
	dynlib.Call3(fn, uintptr(commandBuffer), uintptr(pipelineBindPoint), uintptr(pipeline))
}

// CmdSetViewport function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdSetViewport.html
func CmdSetViewport(commandBuffer CommandBuffer, firstViewport uint32, viewportCount uint32, pViewports *Viewport) {
	fn := dispatchFor(commandBuffer).required(vkCmdSetViewport)
	dynlib.Call4(fn, uintptr(commandBuffer), dynlib.Uint32(firstViewport), dynlib.Uint32(viewportCount), uintptr(unsafe.Pointer(pViewports)))
}

// CmdSetScissor function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdSetScissor.html
func CmdSetScissor(commandBuffer CommandBuffer, firstScissor uint32, scissorCount uint32, pScissors *Rect2D) {
	fn := dispatchFor(commandBuffer).required(vkCmdSetScissor)
	dynlib.Call4(fn, uintptr(commandBuffer), dynlib.Uint32(firstScissor), dynlib.Uint32(scissorCount), uintptr(unsafe.Pointer(pScissors)))
}

// CmdSetLineWidth function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdSetLineWidth.html
func CmdSetLineWidth(commandBuffer CommandBuffer, lineWidth float32) {
	fn := dispatchFor(commandBuffer).required(vkCmdSetLineWidth)
	dynlib.CallFloats(fn, uintptr(commandBuffer), uintptr(math.Float32bits(lineWidth)), 0, 0)
}

// CmdSetDepthBias function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdSetDepthBias.html
func CmdSetDepthBias(commandBuffer CommandBuffer, depthBiasConstantFactor float32, depthBiasClamp float32, depthBiasSlopeFactor float32) {
	fn := dispatchFor(commandBuffer).required(vkCmdSetDepthBias)
	dynlib.CallFloats(fn, uintptr(commandBuffer), uintptr(math.Float32bits(depthBiasConstantFactor)), uintptr(math.Float32bits(depthBiasClamp)), uintptr(math.Float32bits(depthBiasSlopeFactor)))
}

// CmdSetBlendConstants function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdSetBlendConstants.html
func CmdSetBlendConstants(commandBuffer CommandBuffer, blendConstants *[4]float32) {
	fn := dispatchFor(commandBuffer).required(vkCmdSetBlendConstants)
	dynlib.Call2(fn, uintptr(commandBuffer), uintptr(unsafe.Pointer(blendConstants)))
}

// CmdSetDepthBounds function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdSetDepthBounds.html
func CmdSetDepthBounds(commandBuffer CommandBuffer, minDepthBounds float32, maxDepthBounds float32) {
	fn := dispatchFor(commandBuffer).required(vkCmdSetDepthBounds)
	dynlib.CallFloats(fn, uintptr(commandBuffer), uintptr(math.Float32bits(minDepthBounds)), uintptr(math.Float32bits(maxDepthBounds)), 0)
}

// CmdSetStencilCompareMask function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdSetStencilCompareMask.html
func CmdSetStencilCompareMask(commandBuffer CommandBuffer, faceMask StencilFaceFlags, compareMask uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdSetStencilCompareMask)
	dynlib.Call3(fn, uintptr(commandBuffer), dynlib.Uint32(faceMask), dynlib.Uint32(compareMask))
}

// CmdSetStencilWriteMask function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdSetStencilWriteMask.html
func CmdSetStencilWriteMask(commandBuffer CommandBuffer, faceMask StencilFaceFlags, writeMask uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdSetStencilWriteMask)
	dynlib.Call3(fn, uintptr(commandBuffer), dynlib.Uint32(faceMask), dynlib.Uint32(writeMask))
}

// CmdSetStencilReference function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdSetStencilReference.html
func CmdSetStencilReference(commandBuffer CommandBuffer, faceMask StencilFaceFlags, reference uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdSetStencilReference)
	dynlib.Call3(fn, uintptr(commandBuffer), dynlib.Uint32(faceMask), dynlib.Uint32(reference))
}

// CmdBindDescriptorSets function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdBindDescriptorSets.html
func CmdBindDescriptorSets(commandBuffer CommandBuffer, pipelineBindPoint vulkan_const.PipelineBindPoint, layout PipelineLayout, firstSet uint32, descriptorSetCount uint32, pDescriptorSets *DescriptorSet, dynamicOffsetCount uint32, pDynamicOffsets *uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdBindDescriptorSets)
	dynlib.Call8(fn, uintptr(commandBuffer), uintptr(pipelineBindPoint), uintptr(layout), dynlib.Uint32(firstSet), dynlib.Uint32(descriptorSetCount), uintptr(unsafe.Pointer(pDescriptorSets)), dynlib.Uint32(dynamicOffsetCount), uintptr(unsafe.Pointer(pDynamicOffsets)))
}

// CmdBindIndexBuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdBindIndexBuffer.html
func CmdBindIndexBuffer(commandBuffer CommandBuffer, buffer Buffer, offset DeviceSize, indexType vulkan_const.IndexType) {
	fn := dispatchFor(commandBuffer).required(vkCmdBindIndexBuffer)
	dynlib.Call4(fn, uintptr(commandBuffer), uintptr(buffer), uintptr(offset), uintptr(indexType))
}

// CmdBindVertexBuffers function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdBindVertexBuffers.html
func CmdBindVertexBuffers(commandBuffer CommandBuffer, firstBinding uint32, bindingCount uint32, pBuffers *Buffer, pOffsets *DeviceSize) {
	fn := dispatchFor(commandBuffer).required(vkCmdBindVertexBuffers)
	dynlib.Call5(fn, uintptr(commandBuffer), dynlib.Uint32(firstBinding), dynlib.Uint32(bindingCount), uintptr(unsafe.Pointer(pBuffers)), uintptr(unsafe.Pointer(pOffsets)))
}

// CmdDraw function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdDraw.html
func CmdDraw(commandBuffer CommandBuffer, vertexCount uint32, instanceCount uint32, firstVertex uint32, firstInstance uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdDraw)
	dynlib.Call5(fn, uintptr(commandBuffer), dynlib.Uint32(vertexCount), dynlib.Uint32(instanceCount), dynlib.Uint32(firstVertex), dynlib.Uint32(firstInstance))
}

// CmdDrawIndexed function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdDrawIndexed.html
func CmdDrawIndexed(commandBuffer CommandBuffer, indexCount uint32, instanceCount uint32, firstIndex uint32, vertexOffset int32, firstInstance uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdDrawIndexed)
	dynlib.Call6(fn, uintptr(commandBuffer), dynlib.Uint32(indexCount), dynlib.Uint32(instanceCount), dynlib.Uint32(firstIndex), uintptr(vertexOffset), dynlib.Uint32(firstInstance))
}

// CmdDrawIndirect function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdDrawIndirect.html
func CmdDrawIndirect(commandBuffer CommandBuffer, buffer Buffer, offset DeviceSize, drawCount uint32, stride uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdDrawIndirect)
	dynlib.Call5(fn, uintptr(commandBuffer), uintptr(buffer), uintptr(offset), dynlib.Uint32(drawCount), dynlib.Uint32(stride))
}

// CmdDrawIndexedIndirect function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdDrawIndexedIndirect.html
func CmdDrawIndexedIndirect(commandBuffer CommandBuffer, buffer Buffer, offset DeviceSize, drawCount uint32, stride uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdDrawIndexedIndirect)
	dynlib.Call5(fn, uintptr(commandBuffer), uintptr(buffer), uintptr(offset), dynlib.Uint32(drawCount), dynlib.Uint32(stride))
}

// HasDrawIndexedIndirectCountKHR checks only the entry point. Device creation
// must also check and enable VK_KHR_draw_indirect_count for this physical device.
func HasDrawIndexedIndirectCountKHR(physicalDevice PhysicalDevice) bool {
	return dispatchFor(physicalDevice)[vkCmdDrawIndexedIndirectCountKHR] != 0
}

func CmdDrawIndexedIndirectCountKHR(commandBuffer CommandBuffer, buffer Buffer, offset DeviceSize, countBuffer Buffer, countOffset DeviceSize, maxDrawCount, stride uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdDrawIndexedIndirectCountKHR)
	dynlib.Call7(fn, uintptr(commandBuffer), uintptr(buffer), uintptr(offset), uintptr(countBuffer), uintptr(countOffset), dynlib.Uint32(maxDrawCount), dynlib.Uint32(stride))
}

// CmdDispatch function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdDispatch.html
func CmdDispatch(commandBuffer CommandBuffer, x uint32, y uint32, z uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdDispatch)
	dynlib.Call4(fn, uintptr(commandBuffer), dynlib.Uint32(x), dynlib.Uint32(y), dynlib.Uint32(z))
}

// CmdDispatchIndirect function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdDispatchIndirect.html
func CmdDispatchIndirect(commandBuffer CommandBuffer, buffer Buffer, offset DeviceSize) {
	fn := dispatchFor(commandBuffer).required(vkCmdDispatchIndirect)
	dynlib.Call3(fn, uintptr(commandBuffer), uintptr(buffer), uintptr(offset))
}

// CmdCopyBuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdCopyBuffer.html
func CmdCopyBuffer(commandBuffer CommandBuffer, srcBuffer Buffer, dstBuffer Buffer, regionCount uint32, pRegions *BufferCopy) {
	fn := dispatchFor(commandBuffer).required(vkCmdCopyBuffer)
	dynlib.Call5(fn, uintptr(commandBuffer), uintptr(srcBuffer), uintptr(dstBuffer), dynlib.Uint32(regionCount), uintptr(unsafe.Pointer(pRegions)))
}

// CmdCopyImage function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdCopyImage.html
func CmdCopyImage(commandBuffer CommandBuffer, srcImage Image, srcImageLayout vulkan_const.ImageLayout, dstImage Image, dstImageLayout vulkan_const.ImageLayout, regionCount uint32, pRegions *ImageCopy) {
	fn := dispatchFor(commandBuffer).required(vkCmdCopyImage)
	dynlib.Call7(fn, uintptr(commandBuffer), uintptr(srcImage), uintptr(srcImageLayout), uintptr(dstImage), uintptr(dstImageLayout), dynlib.Uint32(regionCount), uintptr(unsafe.Pointer(pRegions)))
}

// CmdBlitImage function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdBlitImage.html
func CmdBlitImage(commandBuffer CommandBuffer, srcImage Image, srcImageLayout vulkan_const.ImageLayout, dstImage Image, dstImageLayout vulkan_const.ImageLayout, regionCount uint32, pRegions *ImageBlit, filter vulkan_const.Filter) {
	fn := dispatchFor(commandBuffer).required(vkCmdBlitImage)
	dynlib.Call8(fn, uintptr(commandBuffer), uintptr(srcImage), uintptr(srcImageLayout), uintptr(dstImage), uintptr(dstImageLayout), dynlib.Uint32(regionCount), uintptr(unsafe.Pointer(pRegions)), uintptr(filter))
}

// CmdCopyBufferToImage function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdCopyBufferToImage.html
func CmdCopyBufferToImage(commandBuffer CommandBuffer, srcBuffer Buffer, dstImage Image, dstImageLayout vulkan_const.ImageLayout, regionCount uint32, pRegions *BufferImageCopy) {
	fn := dispatchFor(commandBuffer).required(vkCmdCopyBufferToImage)
	dynlib.Call6(fn, uintptr(commandBuffer), uintptr(srcBuffer), uintptr(dstImage), uintptr(dstImageLayout), dynlib.Uint32(regionCount), uintptr(unsafe.Pointer(pRegions)))
}

// CmdCopyImageToBuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdCopyImageToBuffer.html
func CmdCopyImageToBuffer(commandBuffer CommandBuffer, srcImage Image, srcImageLayout vulkan_const.ImageLayout, dstBuffer Buffer, regionCount uint32, pRegions *BufferImageCopy) {
	fn := dispatchFor(commandBuffer).required(vkCmdCopyImageToBuffer)
	dynlib.Call6(fn, uintptr(commandBuffer), uintptr(srcImage), uintptr(srcImageLayout), uintptr(dstBuffer), dynlib.Uint32(regionCount), uintptr(unsafe.Pointer(pRegions)))
}

// CmdUpdateBuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdUpdateBuffer.html
func CmdUpdateBuffer(commandBuffer CommandBuffer, dstBuffer Buffer, dstOffset DeviceSize, dataSize DeviceSize, pData *uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdUpdateBuffer)
	dynlib.Call5(fn, uintptr(commandBuffer), uintptr(dstBuffer), uintptr(dstOffset), uintptr(dataSize), uintptr(unsafe.Pointer(pData)))
}

// CmdFillBuffer function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdFillBuffer.html
func CmdFillBuffer(commandBuffer CommandBuffer, dstBuffer Buffer, dstOffset DeviceSize, size DeviceSize, data uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdFillBuffer)
	dynlib.Call5(fn, uintptr(commandBuffer), uintptr(dstBuffer), uintptr(dstOffset), uintptr(size), dynlib.Uint32(data))
}

// CmdClearColorImage function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdClearColorImage.html
func CmdClearColorImage(commandBuffer CommandBuffer, image Image, imageLayout vulkan_const.ImageLayout, pColor *ClearColorValue, rangeCount uint32, pRanges *ImageSubresourceRange) {
	fn := dispatchFor(commandBuffer).required(vkCmdClearColorImage)
	dynlib.Call6(fn, uintptr(commandBuffer), uintptr(image), uintptr(imageLayout), uintptr(unsafe.Pointer(pColor)), dynlib.Uint32(rangeCount), uintptr(unsafe.Pointer(pRanges)))
}

// CmdClearDepthStencilImage function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdClearDepthStencilImage.html
func CmdClearDepthStencilImage(commandBuffer CommandBuffer, image Image, imageLayout vulkan_const.ImageLayout, pDepthStencil *ClearDepthStencilValue, rangeCount uint32, pRanges *ImageSubresourceRange) {
	fn := dispatchFor(commandBuffer).required(vkCmdClearDepthStencilImage)
	dynlib.Call6(fn, uintptr(commandBuffer), uintptr(image), uintptr(imageLayout), uintptr(unsafe.Pointer(pDepthStencil)), dynlib.Uint32(rangeCount), uintptr(unsafe.Pointer(pRanges)))
}

// CmdClearAttachments function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdClearAttachments.html
func CmdClearAttachments(commandBuffer CommandBuffer, attachmentCount uint32, pAttachments *ClearAttachment, rectCount uint32, pRects *ClearRect) {
	fn := dispatchFor(commandBuffer).required(vkCmdClearAttachments)
	dynlib.Call5(fn, uintptr(commandBuffer), dynlib.Uint32(attachmentCount), uintptr(unsafe.Pointer(pAttachments)), dynlib.Uint32(rectCount), uintptr(unsafe.Pointer(pRects)))
}

// CmdResolveImage function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdResolveImage.html
func CmdResolveImage(commandBuffer CommandBuffer, srcImage Image, srcImageLayout vulkan_const.ImageLayout, dstImage Image, dstImageLayout vulkan_const.ImageLayout, regionCount uint32, pRegions *ImageResolve) {
	fn := dispatchFor(commandBuffer).required(vkCmdResolveImage)
	dynlib.Call7(fn, uintptr(commandBuffer), uintptr(srcImage), uintptr(srcImageLayout), uintptr(dstImage), uintptr(dstImageLayout), dynlib.Uint32(regionCount), uintptr(unsafe.Pointer(pRegions)))
}

// CmdSetEvent function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdSetEvent.html
func CmdSetEvent(commandBuffer CommandBuffer, event Event, stageMask PipelineStageFlags) {
	fn := dispatchFor(commandBuffer).required(vkCmdSetEvent)
	dynlib.Call3(fn, uintptr(commandBuffer), uintptr(event), dynlib.Uint32(stageMask))
}

// CmdResetEvent function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdResetEvent.html
func CmdResetEvent(commandBuffer CommandBuffer, event Event, stageMask PipelineStageFlags) {
	fn := dispatchFor(commandBuffer).required(vkCmdResetEvent)
	dynlib.Call3(fn, uintptr(commandBuffer), uintptr(event), dynlib.Uint32(stageMask))
}

// CmdWaitEvents function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdWaitEvents.html
func CmdWaitEvents(commandBuffer CommandBuffer, eventCount uint32, pEvents *Event, srcStageMask PipelineStageFlags, dstStageMask PipelineStageFlags, memoryBarrierCount uint32, pMemoryBarriers *MemoryBarrier, bufferMemoryBarrierCount uint32, pBufferMemoryBarriers *BufferMemoryBarrier, imageMemoryBarrierCount uint32, pImageMemoryBarriers *ImageMemoryBarrier) {
	fn := dispatchFor(commandBuffer).required(vkCmdWaitEvents)
	dynlib.Call11(fn, uintptr(commandBuffer), dynlib.Uint32(eventCount), uintptr(unsafe.Pointer(pEvents)), dynlib.Uint32(srcStageMask), dynlib.Uint32(dstStageMask), dynlib.Uint32(memoryBarrierCount), uintptr(unsafe.Pointer(pMemoryBarriers)), dynlib.Uint32(bufferMemoryBarrierCount), uintptr(unsafe.Pointer(pBufferMemoryBarriers)), dynlib.Uint32(imageMemoryBarrierCount), uintptr(unsafe.Pointer(pImageMemoryBarriers)))
}

// CmdPipelineBarrier function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdPipelineBarrier.html
func CmdPipelineBarrier(commandBuffer CommandBuffer, srcStageMask PipelineStageFlags, dstStageMask PipelineStageFlags, dependencyFlags DependencyFlags, memoryBarrierCount uint32, pMemoryBarriers *MemoryBarrier, bufferMemoryBarrierCount uint32, pBufferMemoryBarriers *BufferMemoryBarrier, imageMemoryBarrierCount uint32, pImageMemoryBarriers *ImageMemoryBarrier) {
	fn := dispatchFor(commandBuffer).required(vkCmdPipelineBarrier)
	dynlib.Call10(fn, uintptr(commandBuffer), dynlib.Uint32(srcStageMask), dynlib.Uint32(dstStageMask), dynlib.Uint32(dependencyFlags), dynlib.Uint32(memoryBarrierCount), uintptr(unsafe.Pointer(pMemoryBarriers)), dynlib.Uint32(bufferMemoryBarrierCount), uintptr(unsafe.Pointer(pBufferMemoryBarriers)), dynlib.Uint32(imageMemoryBarrierCount), uintptr(unsafe.Pointer(pImageMemoryBarriers)))
}

// CmdBeginQuery function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdBeginQuery.html
func CmdBeginQuery(commandBuffer CommandBuffer, queryPool QueryPool, query uint32, flags QueryControlFlags) {
	fn := dispatchFor(commandBuffer).required(vkCmdBeginQuery)
	dynlib.Call4(fn, uintptr(commandBuffer), uintptr(queryPool), dynlib.Uint32(query), dynlib.Uint32(flags))
}

// CmdEndQuery function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdEndQuery.html
func CmdEndQuery(commandBuffer CommandBuffer, queryPool QueryPool, query uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdEndQuery)
	dynlib.Call3(fn, uintptr(commandBuffer), uintptr(queryPool), dynlib.Uint32(query))
}

// CmdResetQueryPool function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdResetQueryPool.html
func CmdResetQueryPool(commandBuffer CommandBuffer, queryPool QueryPool, firstQuery uint32, queryCount uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdResetQueryPool)
	dynlib.Call4(fn, uintptr(commandBuffer), uintptr(queryPool), dynlib.Uint32(firstQuery), dynlib.Uint32(queryCount))
}

// CmdWriteTimestamp function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdWriteTimestamp.html
func CmdWriteTimestamp(commandBuffer CommandBuffer, pipelineStage vulkan_const.PipelineStageFlagBits, queryPool QueryPool, query uint32) {
	fn := dispatchFor(commandBuffer).required(vkCmdWriteTimestamp)
	dynlib.Call4(fn, uintptr(commandBuffer), uintptr(pipelineStage), uintptr(queryPool), dynlib.Uint32(query))
}

// CmdCopyQueryPoolResults function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdCopyQueryPoolResults.html
func CmdCopyQueryPoolResults(commandBuffer CommandBuffer, queryPool QueryPool, firstQuery uint32, queryCount uint32, dstBuffer Buffer, dstOffset DeviceSize, stride DeviceSize, flags QueryResultFlags) {
	fn := dispatchFor(commandBuffer).required(vkCmdCopyQueryPoolResults)
	dynlib.Call8(fn, uintptr(commandBuffer), uintptr(queryPool), dynlib.Uint32(firstQuery), dynlib.Uint32(queryCount), uintptr(dstBuffer), uintptr(dstOffset), uintptr(stride), dynlib.Uint32(flags))
}

// CmdPushConstants function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdPushConstants.html
func CmdPushConstants(commandBuffer CommandBuffer, layout PipelineLayout, stageFlags ShaderStageFlags, offset uint32, size uint32, pValues unsafe.Pointer) {
	fn := dispatchFor(commandBuffer).required(vkCmdPushConstants)
	dynlib.Call6(fn, uintptr(commandBuffer), uintptr(layout), dynlib.Uint32(stageFlags), dynlib.Uint32(offset), dynlib.Uint32(size), uintptr(pValues))
}

// CmdBeginRenderPass function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdBeginRenderPass.html
func CmdBeginRenderPass(commandBuffer CommandBuffer, pRenderPassBegin *RenderPassBeginInfo, contents vulkan_const.SubpassContents) {
	fn := dispatchFor(commandBuffer).required(vkCmdBeginRenderPass)
	dynlib.Call3(fn, uintptr(commandBuffer), uintptr(unsafe.Pointer(pRenderPassBegin)), uintptr(contents))
}

// CmdNextSubpass function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdNextSubpass.html
func CmdNextSubpass(commandBuffer CommandBuffer, contents vulkan_const.SubpassContents) {
	fn := dispatchFor(commandBuffer).required(vkCmdNextSubpass)
	dynlib.Call2(fn, uintptr(commandBuffer), uintptr(contents))
}

// CmdEndRenderPass function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdEndRenderPass.html
func CmdEndRenderPass(commandBuffer CommandBuffer) {
	fn := dispatchFor(commandBuffer).required(vkCmdEndRenderPass)
	dynlib.Call1(fn, uintptr(commandBuffer))
}

// CmdExecuteCommands function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCmdExecuteCommands.html
func CmdExecuteCommands(commandBuffer CommandBuffer, commandBufferCount uint32, pCommandBuffers *CommandBuffer) {
	fn := dispatchFor(commandBuffer).required(vkCmdExecuteCommands)
	dynlib.Call3(fn, uintptr(commandBuffer), dynlib.Uint32(commandBufferCount), uintptr(unsafe.Pointer(pCommandBuffers)))
}

// DestroySurface function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkDestroySurfaceKHR
func DestroySurface(instance Instance, surface Surface, pAllocator *AllocationCallbacks) {
	table := dispatchFor(instance)
	fn := table[vkDestroySurfaceKHR]
	if fn == 0 {
		return
	}
	dynlib.Call3(fn, uintptr(instance), uintptr(surface), uintptr(unsafe.Pointer(pAllocator)))
}

// GetPhysicalDeviceSurfaceSupport function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkGetPhysicalDeviceSurfaceSupportKHR
func GetPhysicalDeviceSurfaceSupport(physicalDevice PhysicalDevice, queueFamilyIndex uint32, surface Surface, pSupported *Bool32) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkGetPhysicalDeviceSurfaceSupportKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(physicalDevice), dynlib.Uint32(queueFamilyIndex), uintptr(surface), uintptr(unsafe.Pointer(pSupported)))))
}

// GetPhysicalDeviceSurfaceCapabilities function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkGetPhysicalDeviceSurfaceCapabilitiesKHR
func GetPhysicalDeviceSurfaceCapabilities(physicalDevice PhysicalDevice, surface Surface, pSurfaceCapabilities *SurfaceCapabilities) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkGetPhysicalDeviceSurfaceCapabilitiesKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(physicalDevice), uintptr(surface), uintptr(unsafe.Pointer(pSurfaceCapabilities)))))
}

// GetPhysicalDeviceSurfaceFormats function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkGetPhysicalDeviceSurfaceFormatsKHR
func GetPhysicalDeviceSurfaceFormats(physicalDevice PhysicalDevice, surface Surface, pSurfaceFormatCount *uint32, pSurfaceFormats *SurfaceFormat) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkGetPhysicalDeviceSurfaceFormatsKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(physicalDevice), uintptr(surface), uintptr(unsafe.Pointer(pSurfaceFormatCount)), uintptr(unsafe.Pointer(pSurfaceFormats)))))
}

// GetPhysicalDeviceSurfacePresentModes function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkGetPhysicalDeviceSurfacePresentModesKHR
func GetPhysicalDeviceSurfacePresentModes(physicalDevice PhysicalDevice, surface Surface, pPresentModeCount *uint32, pPresentModes *vulkan_const.PresentMode) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkGetPhysicalDeviceSurfacePresentModesKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(physicalDevice), uintptr(surface), uintptr(unsafe.Pointer(pPresentModeCount)), uintptr(unsafe.Pointer(pPresentModes)))))
}

// CreateSwapchain function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkCreateSwapchainKHR
func CreateSwapchain(device Device, pCreateInfo *SwapchainCreateInfo, pAllocator *AllocationCallbacks, pSwapchain *Swapchain) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateSwapchainKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pSwapchain)))))
}

// DestroySwapchain function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkDestroySwapchainKHR
func DestroySwapchain(device Device, swapchain Swapchain, pAllocator *AllocationCallbacks) {
	table := dispatchFor(device)
	fn := table[vkDestroySwapchainKHR]
	if fn == 0 {
		return
	}
	dynlib.Call3(fn, uintptr(device), uintptr(swapchain), uintptr(unsafe.Pointer(pAllocator)))
}

// GetSwapchainImages function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkGetSwapchainImagesKHR
func GetSwapchainImages(device Device, swapchain Swapchain, pSwapchainImageCount *uint32, pSwapchainImages *Image) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkGetSwapchainImagesKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(swapchain), uintptr(unsafe.Pointer(pSwapchainImageCount)), uintptr(unsafe.Pointer(pSwapchainImages)))))
}

// AcquireNextImage function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkAcquireNextImageKHR
func AcquireNextImage(device Device, swapchain Swapchain, timeout uint64, semaphore Semaphore, fence Fence, pImageIndex *uint32) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkAcquireNextImageKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call6(fn, uintptr(device), uintptr(swapchain), uintptr(timeout), uintptr(semaphore), uintptr(fence), uintptr(unsafe.Pointer(pImageIndex)))))
}

// QueuePresent function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkQueuePresentKHR
func QueuePresent(queue Queue, pPresentInfo *PresentInfo) vulkan_const.Result {
	table := dispatchFor(queue)
	fn := table[vkQueuePresentKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call2(fn, uintptr(queue), uintptr(unsafe.Pointer(pPresentInfo)))))
}

// GetPhysicalDeviceDisplayProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkGetPhysicalDeviceDisplayPropertiesKHR
func GetPhysicalDeviceDisplayProperties(physicalDevice PhysicalDevice, pPropertyCount *uint32, pProperties *DisplayProperties) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkGetPhysicalDeviceDisplayPropertiesKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(physicalDevice), uintptr(unsafe.Pointer(pPropertyCount)), uintptr(unsafe.Pointer(pProperties)))))
}

// GetPhysicalDeviceDisplayPlaneProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkGetPhysicalDeviceDisplayPlanePropertiesKHR
func GetPhysicalDeviceDisplayPlaneProperties(physicalDevice PhysicalDevice, pPropertyCount *uint32, pProperties *DisplayPlaneProperties) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkGetPhysicalDeviceDisplayPlanePropertiesKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(physicalDevice), uintptr(unsafe.Pointer(pPropertyCount)), uintptr(unsafe.Pointer(pProperties)))))
}

// GetDisplayPlaneSupportedDisplays function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkGetDisplayPlaneSupportedDisplaysKHR
func GetDisplayPlaneSupportedDisplays(physicalDevice PhysicalDevice, planeIndex uint32, pDisplayCount *uint32, pDisplays *Display) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkGetDisplayPlaneSupportedDisplaysKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(physicalDevice), dynlib.Uint32(planeIndex), uintptr(unsafe.Pointer(pDisplayCount)), uintptr(unsafe.Pointer(pDisplays)))))
}

// GetDisplayModeProperties function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkGetDisplayModePropertiesKHR
func GetDisplayModeProperties(physicalDevice PhysicalDevice, display Display, pPropertyCount *uint32, pProperties *DisplayModeProperties) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkGetDisplayModePropertiesKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(physicalDevice), uintptr(display), uintptr(unsafe.Pointer(pPropertyCount)), uintptr(unsafe.Pointer(pProperties)))))
}

// CreateDisplayMode function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkCreateDisplayModeKHR
func CreateDisplayMode(physicalDevice PhysicalDevice, display Display, pCreateInfo *DisplayModeCreateInfo, pAllocator *AllocationCallbacks, pMode *DisplayMode) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkCreateDisplayModeKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call5(fn, uintptr(physicalDevice), uintptr(display), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pMode)))))
}

// GetDisplayPlaneCapabilities function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkGetDisplayPlaneCapabilitiesKHR
func GetDisplayPlaneCapabilities(physicalDevice PhysicalDevice, mode DisplayMode, planeIndex uint32, pCapabilities *DisplayPlaneCapabilities) vulkan_const.Result {
	table := dispatchFor(physicalDevice)
	fn := table[vkGetDisplayPlaneCapabilitiesKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(physicalDevice), uintptr(mode), dynlib.Uint32(planeIndex), uintptr(unsafe.Pointer(pCapabilities)))))
}

// CreateDisplayPlaneSurface function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkCreateDisplayPlaneSurfaceKHR
func CreateDisplayPlaneSurface(instance Instance, pCreateInfo *DisplaySurfaceCreateInfo, pAllocator *AllocationCallbacks, pSurface *Surface) vulkan_const.Result {
	table := dispatchFor(instance)
	fn := table[vkCreateDisplayPlaneSurfaceKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(instance), uintptr(unsafe.Pointer(pCreateInfo)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pSurface)))))
}

// CreateSharedSwapchains function as declared in https://www.khronos.org/registry/vulkan/specs/1.0-wsi_extensions/xhtml/vkspec.html#VkCreateSharedSwapchainsKHR
func CreateSharedSwapchains(device Device, swapchainCount uint32, pCreateInfos *SwapchainCreateInfo, pAllocator *AllocationCallbacks, pSwapchains *Swapchain) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkCreateSharedSwapchainsKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call5(fn, uintptr(device), dynlib.Uint32(swapchainCount), uintptr(unsafe.Pointer(pCreateInfos)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pSwapchains)))))
}

// CreateDebugReportCallback function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkCreateDebugReportCallbackEXT.html
func CreateDebugReportCallback(instance Instance, pCreateInfo *DebugReportCallbackCreateInfo, pAllocator *AllocationCallbacks, pCallback *DebugReportCallback) vulkan_const.Result {
	table := dispatchFor(instance)
	fn := table[vkCreateDebugReportCallbackEXT]
	if fn == 0 {
		return vulkan_const.NotReady
	}
	native, token, ok := prepareDebug(pCreateInfo)
	if !ok {
		return vulkan_const.ErrorFeatureNotPresent
	}
	res := vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(instance), uintptr(unsafe.Pointer(native)), uintptr(unsafe.Pointer(pAllocator)), uintptr(unsafe.Pointer(pCallback)))))
	finishDebug(token, res, pCallback)
	return res
}

// DestroyDebugReportCallback function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDestroyDebugReportCallbackEXT.html
func DestroyDebugReportCallback(instance Instance, callback DebugReportCallback, pAllocator *AllocationCallbacks) {
	table := dispatchFor(instance)
	fn := table[vkDestroyDebugReportCallbackEXT]
	if fn == 0 {
		return
	}
	dynlib.Call3(fn, uintptr(instance), uintptr(callback), uintptr(unsafe.Pointer(pAllocator)))
	forgetDebug(callback)
}

// DebugReportMessage function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkDebugReportMessageEXT.html
func DebugReportMessage(instance Instance, flags DebugReportFlags, objectType vulkan_const.DebugReportObjectType, object uint64, location uint, messageCode int32, pLayerPrefix *string, pMessage *string) {
	table := dispatchFor(instance)
	fn := table[vkDebugReportMessageEXT]
	if fn == 0 {
		return
	}
	dynlib.Call8(fn, uintptr(instance), dynlib.Uint32(flags), uintptr(objectType), uintptr(object), uintptr(location), uintptr(messageCode), uintptr(unsafe.Pointer(stringPtr(pLayerPrefix))), uintptr(unsafe.Pointer(stringPtr(pMessage))))
}

// GetRefreshCycleDurationGOOGLE function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetRefreshCycleDurationGOOGLE.html
func GetRefreshCycleDurationGOOGLE(device Device, swapchain Swapchain, pDisplayTimingProperties *RefreshCycleDurationGOOGLE) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkGetRefreshCycleDurationGOOGLE]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call3(fn, uintptr(device), uintptr(swapchain), uintptr(unsafe.Pointer(pDisplayTimingProperties)))))
}

// GetPastPresentationTimingGOOGLE function as declared in https://www.khronos.org/registry/vulkan/specs/1.0/man/html/vkGetPastPresentationTimingGOOGLE.html
func GetPastPresentationTimingGOOGLE(device Device, swapchain Swapchain, pPresentationTimingCount *uint32, pPresentationTimings *PastPresentationTimingGOOGLE) vulkan_const.Result {
	table := dispatchFor(device)
	fn := table[vkGetPastPresentationTimingGOOGLE]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call4(fn, uintptr(device), uintptr(swapchain), uintptr(unsafe.Pointer(pPresentationTimingCount)), uintptr(unsafe.Pointer(pPresentationTimings)))))
}
