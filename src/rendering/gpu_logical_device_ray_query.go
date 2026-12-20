package rendering

import (
	"log/slog"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

type rayQueryLimits = vk.PhysicalDeviceAccelerationStructurePropertiesKHR
type rayPipelineLimits = vk.PhysicalDeviceRayTracingPipelinePropertiesKHR

// RayPipelineEnabled indicates whether dedicated ray tracing commands are
// available. An individual pass may still fall back to compute ray queries.
func (g *GPULogicalDevice) RayPipelineEnabled() bool { return g.rayPipelineLimits != nil }

// RayQueriesEnabled reports successful negotiation for this device. It is
// false when the application did not opt in, even on capable hardware.
func (g *GPULogicalDevice) RayQueriesEnabled() bool { return g.rayLimits != nil }

// RayTracingLimits returns the enabled device's acceleration structure limits
// and zeroes when ray queries are unavailable.
func (g *GPULogicalDevice) RayTracingLimits() vk.PhysicalDeviceAccelerationStructurePropertiesKHR {
	if g.rayLimits == nil {
		return rayQueryLimits{}
	}
	return *g.rayLimits
}

var rayQueryExtensions = [...]string{
	vulkan_const.KhrDeferredHostOperationsExtensionName,
	vulkan_const.KhrAccelerationStructureExtensionName,
	vulkan_const.KhrRayQueryExtensionName,
}

func (g *GPUPhysicalDevice) supportsRayQueryExtensions() bool {
	// Acceleration structures are built on the graphics queue. On 32-bit
	// hosts dynlib's uintptr return value cannot carry device addresses.
	// Geometry builds read an R32G32B32 position at the start of each vertex.
	if unsafe.Sizeof(uintptr(0)) != 8 || unsafe.Sizeof(gpuVertex{}.Position) != 12 ||
		unsafe.Offsetof(gpuVertex{}.Position) != 0 || g.Properties.ApiVersion < vulkan_const.ApiVersion12 ||
		!g.FindGraphicsFamiliy().IsCompute {
		return false
	}
	for _, name := range rayQueryExtensions {
		if !g.IsExtensionSupported(name) {
			return false
		}
	}
	return true
}

type rayQueryFeatures struct {
	address      vk.PhysicalDeviceBufferDeviceAddressFeatures
	acceleration vk.PhysicalDeviceAccelerationStructureFeaturesKHR
	query        vk.PhysicalDeviceRayQueryFeaturesKHR
}

func (f *rayQueryFeatures) chain(next unsafe.Pointer) unsafe.Pointer {
	f.address.SType = vulkan_const.StructureTypePhysicalDeviceBufferDeviceAddressFeatures
	f.address.PNext = unsafe.Pointer(&f.acceleration)
	f.acceleration.SType = vulkan_const.StructureTypePhysicalDeviceAccelerationStructureFeaturesKHR
	f.acceleration.PNext = unsafe.Pointer(&f.query)
	f.query.SType = vulkan_const.StructureTypePhysicalDeviceRayQueryFeaturesKHR
	f.query.PNext = next
	return unsafe.Pointer(&f.address)
}

func (f *rayQueryFeatures) supported() bool {
	return f.address.BufferDeviceAddress != 0 && f.acceleration.AccelerationStructure != 0 && f.query.RayQuery != 0
}

func (g *GPUPhysicalDevice) queryRayTracingLimits() *rayQueryLimits {
	pd := vk.PhysicalDevice(g.handle)
	if !g.supportsRayQueryExtensions() || !vk.HasRayQueryCommands(pd) {
		return nil
	}
	var features rayQueryFeatures
	query := vk.PhysicalDeviceFeatures2{
		SType: vulkan_const.StructureTypePhysicalDeviceFeatures2,
		PNext: features.chain(nil),
	}
	if !vk.GetPhysicalDeviceFeatures2(pd, &query) || !features.supported() {
		return nil
	}
	var format vk.FormatProperties
	vk.GetPhysicalDeviceFormatProperties(pd, vulkan_const.FormatR32g32b32Sfloat, &format)
	if format.BufferFeatures&vulkan_const.FormatFeatureAccelerationStructureVertexBufferBitKHR == 0 {
		return nil
	}
	limits := &rayQueryLimits{SType: vulkan_const.StructureTypePhysicalDeviceAccelerationStructurePropertiesKHR}
	props := vk.PhysicalDeviceProperties2{
		SType: vulkan_const.StructureTypePhysicalDeviceProperties2,
		PNext: unsafe.Pointer(limits),
	}
	if !vk.GetPhysicalDeviceProperties2(pd, &props) || limits.MinAccelerationStructureScratchOffsetAlignment == 0 ||
		limits.MaxGeometryCount == 0 || limits.MaxPrimitiveCount == 0 || limits.MaxInstanceCount == 0 ||
		limits.MaxPerStageDescriptorAccelerationStructures == 0 || limits.MaxDescriptorSetAccelerationStructures == 0 {
		return nil
	}
	return limits
}

// Called only after verifying all query prerequisites. The optional pipeline
// also needs ray queries for its secondary visibility checks.
func (g *GPUPhysicalDevice) queryRayPipelineLimits() *rayPipelineLimits {
	pd := vk.PhysicalDevice(g.handle)
	if !g.IsExtensionSupported(vulkan_const.KhrRayTracingPipelineExtensionName) || !vk.HasRayPipelineCommands(pd) {
		return nil
	}
	f := vk.PhysicalDeviceRayTracingPipelineFeaturesKHR{SType: vulkan_const.StructureTypePhysicalDeviceRayTracingPipelineFeaturesKHR}
	query := vk.PhysicalDeviceFeatures2{SType: vulkan_const.StructureTypePhysicalDeviceFeatures2, PNext: unsafe.Pointer(&f)}
	if !vk.GetPhysicalDeviceFeatures2(pd, &query) || f.RayTracingPipeline == 0 {
		return nil
	}
	limits := &rayPipelineLimits{SType: vulkan_const.StructureTypePhysicalDeviceRayTracingPipelinePropertiesKHR}
	props := vk.PhysicalDeviceProperties2{SType: vulkan_const.StructureTypePhysicalDeviceProperties2, PNext: unsafe.Pointer(limits)}
	if !vk.GetPhysicalDeviceProperties2(pd, &props) || limits.MaxRayRecursionDepth < 1 || limits.MaxRayHitAttributeSize < 8 || limits.MaxRayDispatchInvocationCount == 0 {
		return nil
	}
	if _, ok := rayBindingLayoutFor(limits); !ok {
		return nil
	}
	return limits
}

type deviceCreator func(vk.PhysicalDevice, *vk.DeviceCreateInfo, *vk.AllocationCallbacks, *vk.Device) vulkan_const.Result

func (g *GPULogicalDevice) createDevice(pd vk.PhysicalDevice, base *vk.DeviceCreateInfo, extensions []string, limits *rayQueryLimits, pipeline *rayPipelineLimits, create deviceCreator) (vk.Device, vulkan_const.Result) {
	var device vk.Device
	g.rayLimits = nil
	g.rayPipelineLimits = nil
	for limits != nil {
		// Use a fresh chain: querying reports every supported feature, but
		// only enable what the selected backend actually needs.
		var features rayQueryFeatures
		features.address.BufferDeviceAddress = vulkan_const.True
		features.acceleration.AccelerationStructure = vulkan_const.True
		features.query.RayQuery = vulkan_const.True
		info := *base
		names := append(extensions[:len(extensions):len(extensions)], rayQueryExtensions[:]...)
		if pipeline != nil {
			info.PNext = unsafe.Pointer(&vk.PhysicalDeviceRayTracingPipelineFeaturesKHR{
				SType: vulkan_const.StructureTypePhysicalDeviceRayTracingPipelineFeaturesKHR,
				PNext: base.PNext, RayTracingPipeline: vulkan_const.True,
			})
			names = append(names, vulkan_const.KhrRayTracingPipelineExtensionName)
		}
		info.PNext = features.chain(info.PNext)
		info.SetEnabledExtensionNames(names)
		code := create(pd, &info, nil, &device)
		if code == vulkan_const.Success {
			g.rayLimits = limits
			g.rayPipelineLimits = pipeline
			slog.Info("Vulkan ray queries enabled", "pipeline", pipeline != nil)
			return device, code
		}
		if pipeline != nil {
			slog.Warn("Vulkan ray tracing pipeline device creation failed, retrying with ray queries", "code", code)
			pipeline = nil
			continue
		}
		slog.Warn("Vulkan ray query device creation failed, retrying with raster lighting", "code", code)
		break
	}
	base.SetEnabledExtensionNames(extensions)
	code := create(pd, base, nil, &device)
	return device, code
}
