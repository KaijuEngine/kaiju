package vulkan

import (
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/rendering/vulkan_const"
)

type PhysicalDeviceRayTracingPipelineFeaturesKHR struct {
	SType                                                 vulkan_const.StructureType
	PNext                                                 unsafe.Pointer
	RayTracingPipeline                                    Bool32
	RayTracingPipelineShaderGroupHandleCaptureReplay      Bool32
	RayTracingPipelineShaderGroupHandleCaptureReplayMixed Bool32
	RayTracingPipelineTraceRaysIndirect                   Bool32
	RayTraversalPrimitiveCulling                          Bool32
}

type PhysicalDeviceRayTracingPipelinePropertiesKHR struct {
	SType                              vulkan_const.StructureType
	PNext                              unsafe.Pointer
	ShaderGroupHandleSize              uint32
	MaxRayRecursionDepth               uint32
	MaxShaderGroupStride               uint32
	ShaderGroupBaseAlignment           uint32
	ShaderGroupHandleCaptureReplaySize uint32
	MaxRayDispatchInvocationCount      uint32
	ShaderGroupHandleAlignment         uint32
	MaxRayHitAttributeSize             uint32
}

type RayTracingShaderGroupCreateInfoKHR struct {
	SType                           vulkan_const.StructureType
	PNext                           unsafe.Pointer
	Type                            int32
	GeneralShader                   uint32
	ClosestHitShader                uint32
	AnyHitShader                    uint32
	IntersectionShader              uint32
	PShaderGroupCaptureReplayHandle unsafe.Pointer
}

type RayTracingPipelineCreateInfoKHR struct {
	SType                        vulkan_const.StructureType
	PNext                        unsafe.Pointer
	Flags                        PipelineCreateFlags
	StageCount                   uint32
	PStages                      *PipelineShaderStageCreateInfo
	GroupCount                   uint32
	PGroups                      *RayTracingShaderGroupCreateInfoKHR
	MaxPipelineRayRecursionDepth uint32
	PLibraryInfo                 unsafe.Pointer
	PLibraryInterface            unsafe.Pointer
	PDynamicState                *PipelineDynamicStateCreateInfo
	Layout                       PipelineLayout
	BasePipelineHandle           Pipeline
	BasePipelineIndex            int32
}

type StridedDeviceAddressRegionKHR struct {
	DeviceAddress DeviceAddress
	Stride        DeviceSize
	Size          DeviceSize
}

func HasRayPipelineCommands(pd PhysicalDevice) bool {
	table := dispatchFor(pd)
	return table[vkCreateRayTracingPipelinesKHR] != 0 && table[vkGetRayTracingShaderGroupHandlesKHR] != 0 && table[vkCmdTraceRaysKHR] != 0
}

// CreateRayTracingPipelinesKHR always requests synchronous creation. No
// module, stage or other Go storage needs to survive the call.
func CreateRayTracingPipelinesKHR(device Device, cache PipelineCache, count uint32, infos *RayTracingPipelineCreateInfoKHR, allocator *AllocationCallbacks, pipelines *Pipeline) vulkan_const.Result {
	fn := dispatchFor(device)[vkCreateRayTracingPipelinesKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call7(fn, uintptr(device), 0, uintptr(cache), dynlib.Uint32(count), uintptr(unsafe.Pointer(infos)), uintptr(unsafe.Pointer(allocator)), uintptr(unsafe.Pointer(pipelines)))))
}

func GetRayTracingShaderGroupHandlesKHR(device Device, pipeline Pipeline, first, count uint32, size uintptr, data unsafe.Pointer) vulkan_const.Result {
	fn := dispatchFor(device)[vkGetRayTracingShaderGroupHandlesKHR]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call6(fn, uintptr(device), uintptr(pipeline), dynlib.Uint32(first), dynlib.Uint32(count), size, uintptr(data))))
}

func CmdTraceRaysKHR(cmd CommandBuffer, gen, miss, hit, callable *StridedDeviceAddressRegionKHR, w, h, d uint32) {
	fn := dispatchFor(cmd).required(vkCmdTraceRaysKHR)
	dynlib.Call8(fn, uintptr(cmd), uintptr(unsafe.Pointer(gen)), uintptr(unsafe.Pointer(miss)), uintptr(unsafe.Pointer(hit)), uintptr(unsafe.Pointer(callable)), dynlib.Uint32(w), dynlib.Uint32(h), dynlib.Uint32(d))
}
