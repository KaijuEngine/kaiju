/******************************************************************************/
/* gpu_physical_device_vulkan.go                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"unsafe"

	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func (g *GPUPhysicalDevice) formatPropertiesImpl(format gpu_types.Format) gpu_types.FormatProperties {
	defer tracing.NewRegion("GPUPhysicalDevice.formatPropertiesImpl").End()
	var formatProps vk.FormatProperties
	vk.GetPhysicalDeviceFormatProperties(vk.PhysicalDevice(g.handle),
		gpu_types.FormatToVulkan[format], &formatProps)
	props := gpu_types.FormatProperties{}
	props.LinearTilingFeatures.FromVulkan(formatProps.LinearTilingFeatures)
	props.OptimalTilingFeatures.FromVulkan(formatProps.OptimalTilingFeatures)
	props.BufferFeatures.FromVulkan(formatProps.BufferFeatures)
	return props
}

func (g *GPUPhysicalDevice) findMemoryTypeImpl(typeFilter uint32, properties gpu_types.MemoryPropertyFlags) int {
	defer tracing.NewRegion("GPUPhysicalDevice.findMemoryTypeImpl").End()
	var memProperties vk.PhysicalDeviceMemoryProperties
	vk.GetPhysicalDeviceMemoryProperties(vk.PhysicalDevice(g.handle), &memProperties)
	found := -1
	vkProperties := properties.ToVulkan()
	for i := uint32(0); i < memProperties.MemoryTypeCount && found < 0; i++ {
		memType := memProperties.MemoryTypes[i]
		propMatch := (memType.PropertyFlags & vkProperties) == vkProperties
		if (typeFilter&(1<<i)) != 0 && propMatch {
			found = int(i)
		}
	}
	return found
}

func (g *GPUPhysicalDevice) refreshSurfaceCapabilitiesImpl(surface uint64) error {
	defer tracing.NewRegion("GPUPhysicalDevice.refreshSurfaceCapabilitiesImpl").End()
	var capabilities vk.SurfaceCapabilities
	if res := vk.GetPhysicalDeviceSurfaceCapabilities(vk.PhysicalDevice(g.handle), vk.Surface(surface), &capabilities); res != vulkan_const.Success {
		return fmt.Errorf("query Vulkan surface capabilities: %v", res)
	}
	g.SurfaceCapabilities.FromVulkan(capabilities)
	return nil
}

// A driver can enumerate extended color spaces even if the instance did not
// enable VK_EXT_swapchain_colorspace. Keep only pairs we can request unchanged.
func (g *GPUInstance) surfaceFormats(formats []vk.SurfaceFormat) []gpu_types.SurfaceFormat {
	supported := make([]gpu_types.SurfaceFormat, 0, len(formats))
	for _, f := range formats {
		if !g.extendedColorSpace && f.ColorSpace != vulkan_const.ColorSpaceSrgbNonlinear {
			continue
		}
		space, ok := gpu_types.ColorSpaceFromVulkan[f.ColorSpace]
		if !ok {
			continue
		}
		sf := gpu_types.SurfaceFormat{ColorSpace: space}
		sf.Format.FromVulkan(f.Format)
		if sf.Format != gpu_types.FormatUndefined && vkColorSpace(sf) == f.ColorSpace {
			supported = append(supported, sf)
		}
	}
	return supported
}

// Surface formats and present modes can change between queries. On
// VK_INCOMPLETE the count is the number written, so query the size again.
func querySurfaceList[T any](device vk.PhysicalDevice, surface vk.Surface, name string,
	query func(vk.PhysicalDevice, vk.Surface, *uint32, *T) vulkan_const.Result) ([]T, error) {
	for range 3 {
		var count uint32
		if res := query(device, surface, &count, nil); res != vulkan_const.Success {
			return nil, fmt.Errorf("query Vulkan %s count: %v", name, res)
		}
		if count == 0 {
			return nil, fmt.Errorf("empty Vulkan %s list", name)
		}
		items := make([]T, count)
		res := query(device, surface, &count, &items[0])
		if res == vulkan_const.Incomplete {
			continue
		}
		if res != vulkan_const.Success {
			return nil, fmt.Errorf("query Vulkan %s list: %v", name, res)
		}
		return items[:count], nil
	}
	return nil, fmt.Errorf("incomplete Vulkan %s list", name)
}

func (g *GPUPhysicalDevice) refreshPresentModes(surface vk.Surface) error {
	modes, err := querySurfaceList(vk.PhysicalDevice(g.handle), surface, "presentation mode", vk.GetPhysicalDeviceSurfacePresentModes)
	if err != nil {
		return err
	}
	supported := make([]gpu_types.PresentMode, 0, len(modes))
	for _, mode := range modes {
		if m, ok := gpu_types.PresentModeFromVulkan[mode]; ok {
			supported = append(supported, m)
		}
	}
	if len(supported) == 0 {
		return errors.New("surface has no recognized Vulkan presentation modes")
	}
	g.PresentModes = supported
	return nil
}

func listPhysicalGpuDevicesImpl(inst *GPUApplicationInstance) ([]GPUPhysicalDevice, error) {
	vkInstance := vk.Instance(inst.handle)
	vkSurface := vk.Surface(inst.Surface.handle)
	var deviceCount uint32
	vk.EnumeratePhysicalDevices(vkInstance, &deviceCount, nil)
	if deviceCount == 0 {
		return []GPUPhysicalDevice{}, errors.New("failed to find GPUs with Vulkan support")
	}
	devices := make([]GPUPhysicalDevice, deviceCount)
	vkDevices := make([]vk.PhysicalDevice, deviceCount)
	vk.EnumeratePhysicalDevices(vkInstance, &deviceCount, &vkDevices[0])
	for i := range deviceCount {
		// Features
		var supportedFeatures vk.PhysicalDeviceFeatures
		vk.GetPhysicalDeviceFeatures(vkDevices[i], &supportedFeatures)
		devices[i].handle = unsafe.Pointer(vkDevices[i])
		devices[i].Features = mapPhysicalDeviceFeatures(supportedFeatures)
		// Queue families
		qfCount := uint32(0)
		vk.GetPhysicalDeviceQueueFamilyProperties(vkDevices[i], &qfCount, nil)
		devices[i].QueueFamilies = make([]GPUQueueFamily, qfCount)
		queueFamilies := make([]vk.QueueFamilyProperties, qfCount)
		vk.GetPhysicalDeviceQueueFamilyProperties(vkDevices[i], &qfCount, &queueFamilies[0])
		for j := range queueFamilies {
			devices[i].QueueFamilies[j] = mapQueueFamily(queueFamilies[j], j)
			presentSupport := vk.Bool32(0)
			vk.GetPhysicalDeviceSurfaceSupport(vkDevices[i], uint32(j), vkSurface, &presentSupport)
			devices[i].QueueFamilies[j].HasPresentSupport = presentSupport != 0
		}
		// Properties
		properties := vk.PhysicalDeviceProperties{}
		vk.GetPhysicalDeviceProperties(vkDevices[i], &properties)
		devices[i].Properties = mapPhysicalDeviceProperties(properties)
		// Extensions
		var extensionCount uint32
		vk.EnumerateDeviceExtensionProperties(vkDevices[i], nil, &extensionCount, nil)
		devices[i].Extensions = make([]GPUPhysicalDeviceExtension, extensionCount)
		availableExtensions := make([]vk.ExtensionProperties, extensionCount)
		vk.EnumerateDeviceExtensionProperties(vkDevices[i], nil, &extensionCount, &availableExtensions[0])
		for j := range availableExtensions {
			nameBytes := availableExtensions[j].ExtensionName[:]
			if idx := bytes.IndexByte(nameBytes, 0); idx >= 0 {
				nameBytes = nameBytes[:idx]
			}
			devices[i].Extensions[j] = GPUPhysicalDeviceExtension{
				Name:    string(nameBytes),
				Version: availableExtensions[j].SpecVersion,
			}
		}
		if devices[i].Properties.ApiVersion >= vulkan_const.ApiVersion12 ||
			devices[i].IsExtensionSupported(vulkan_const.ExtDescriptorIndexingExtensionName) {
			indexing := vk.PhysicalDeviceDescriptorIndexingProperties{
				SType: vulkan_const.StructureTypePhysicalDeviceDescriptorIndexingProperties,
			}
			props2 := vk.PhysicalDeviceProperties2{
				SType: vulkan_const.StructureTypePhysicalDeviceProperties2,
				PNext: unsafe.Pointer(&indexing),
			}
			if vk.GetPhysicalDeviceProperties2(vkDevices[i], &props2) {
				devices[i].Properties.Limits.MaxPerStageDescriptorUpdateAfterBindSamplers = indexing.MaxPerStageDescriptorUpdateAfterBindSamplers
				devices[i].Properties.Limits.MaxPerStageDescriptorUpdateAfterBindSampledImages = indexing.MaxPerStageDescriptorUpdateAfterBindSampledImages
				devices[i].Properties.Limits.MaxDescriptorSetUpdateAfterBindSamplers = indexing.MaxDescriptorSetUpdateAfterBindSamplers
				devices[i].Properties.Limits.MaxDescriptorSetUpdateAfterBindSampledImages = indexing.MaxDescriptorSetUpdateAfterBindSampledImages
			}
		}
		// Surface capabilities
		if err := devices[i].refreshSurfaceCapabilitiesImpl(inst.Surface.handle); err != nil {
			slog.Warn("GPU cannot query this surface", "device", i, "error", err)
			continue
		}
		// Surface formats
		formats, err := querySurfaceList(vkDevices[i], vkSurface, "surface format", vk.GetPhysicalDeviceSurfaceFormats)
		if err != nil {
			slog.Warn("GPU cannot query surface formats", "device", i, "error", err)
			continue
		}
		devices[i].SurfaceFormats = inst.surfaceFormats(formats)
		if err := devices[i].refreshPresentModes(vkSurface); err != nil {
			slog.Warn("GPU cannot present to this surface", "device", i, "error", err)
		}
	}
	return devices, nil
}

func mapPhysicalDeviceFeatures(from vk.PhysicalDeviceFeatures) GPUPhysicalDeviceFeatures {
	return GPUPhysicalDeviceFeatures{
		RobustBufferAccess:                      from.RobustBufferAccess == 1,
		FullDrawIndexUint32:                     from.FullDrawIndexUint32 == 1,
		ImageCubeArray:                          from.ImageCubeArray == 1,
		IndependentBlend:                        from.IndependentBlend == 1,
		GeometryShader:                          from.GeometryShader == 1,
		TessellationShader:                      from.TessellationShader == 1,
		SampleRateShading:                       from.SampleRateShading == 1,
		DualSrcBlend:                            from.DualSrcBlend == 1,
		LogicOp:                                 from.LogicOp == 1,
		MultiDrawIndirect:                       from.MultiDrawIndirect == 1,
		DrawIndirectFirstInstance:               from.DrawIndirectFirstInstance == 1,
		DepthClamp:                              from.DepthClamp == 1,
		DepthBiasClamp:                          from.DepthBiasClamp == 1,
		FillModeNonSolid:                        from.FillModeNonSolid == 1,
		DepthBounds:                             from.DepthBounds == 1,
		WideLines:                               from.WideLines == 1,
		LargePoints:                             from.LargePoints == 1,
		AlphaToOne:                              from.AlphaToOne == 1,
		MultiViewport:                           from.MultiViewport == 1,
		SamplerAnisotropy:                       from.SamplerAnisotropy == 1,
		TextureCompressionETC2:                  from.TextureCompressionETC2 == 1,
		TextureCompressionASTC_LDR:              from.TextureCompressionASTC_LDR == 1,
		TextureCompressionBC:                    from.TextureCompressionBC == 1,
		OcclusionQueryPrecise:                   from.OcclusionQueryPrecise == 1,
		PipelineStatisticsQuery:                 from.PipelineStatisticsQuery == 1,
		VertexPipelineStoresAndAtomics:          from.VertexPipelineStoresAndAtomics == 1,
		FragmentStoresAndAtomics:                from.FragmentStoresAndAtomics == 1,
		ShaderTessellationAndGeometryPointSize:  from.ShaderTessellationAndGeometryPointSize == 1,
		ShaderImageGatherExtended:               from.ShaderImageGatherExtended == 1,
		ShaderStorageImageExtendedFormats:       from.ShaderStorageImageExtendedFormats == 1,
		ShaderStorageImageMultisample:           from.ShaderStorageImageMultisample == 1,
		ShaderStorageImageReadWithoutFormat:     from.ShaderStorageImageReadWithoutFormat == 1,
		ShaderStorageImageWriteWithoutFormat:    from.ShaderStorageImageWriteWithoutFormat == 1,
		ShaderUniformBufferArrayDynamicIndexing: from.ShaderUniformBufferArrayDynamicIndexing == 1,
		ShaderSampledImageArrayDynamicIndexing:  from.ShaderSampledImageArrayDynamicIndexing == 1,
		ShaderStorageBufferArrayDynamicIndexing: from.ShaderStorageBufferArrayDynamicIndexing == 1,
		ShaderStorageImageArrayDynamicIndexing:  from.ShaderStorageImageArrayDynamicIndexing == 1,
		ShaderClipDistance:                      from.ShaderClipDistance == 1,
		ShaderCullDistance:                      from.ShaderCullDistance == 1,
		ShaderFloat64:                           from.ShaderFloat64 == 1,
		ShaderInt64:                             from.ShaderInt64 == 1,
		ShaderInt16:                             from.ShaderInt16 == 1,
		ShaderResourceResidency:                 from.ShaderResourceResidency == 1,
		ShaderResourceMinLod:                    from.ShaderResourceMinLod == 1,
		SparseBinding:                           from.SparseBinding == 1,
		SparseResidencyBuffer:                   from.SparseResidencyBuffer == 1,
		SparseResidencyImage2D:                  from.SparseResidencyImage2D == 1,
		SparseResidencyImage3D:                  from.SparseResidencyImage3D == 1,
		SparseResidency2Samples:                 from.SparseResidency2Samples == 1,
		SparseResidency4Samples:                 from.SparseResidency4Samples == 1,
		SparseResidency8Samples:                 from.SparseResidency8Samples == 1,
		SparseResidency16Samples:                from.SparseResidency16Samples == 1,
		SparseResidencyAliased:                  from.SparseResidencyAliased == 1,
		VariableMultisampleRate:                 from.VariableMultisampleRate == 1,
		InheritedQueries:                        from.InheritedQueries == 1,
	}
}

func mapPhysicalDeviceProperties(prop vk.PhysicalDeviceProperties) GPUPhysicalDeviceProperties {
	// Convert C-style null-terminated byte arrays to Go strings.
	// DeviceName is a fixed-size array; truncate at the first NUL byte.
	nameBytes := prop.DeviceName[:]
	if idx := bytes.IndexByte(nameBytes, 0); idx >= 0 {
		nameBytes = nameBytes[:idx]
	}
	// PipelineCacheUUID is also a fixed-size byte array; treat similarly.
	uuidBytes := prop.PipelineCacheUUID[:]
	if idx := bytes.IndexByte(uuidBytes, 0); idx >= 0 {
		uuidBytes = uuidBytes[:idx]
	}
	return GPUPhysicalDeviceProperties{
		ApiVersion:        prop.ApiVersion,
		DriverVersion:     prop.DriverVersion,
		VendorID:          prop.VendorID,
		DeviceID:          prop.DeviceID,
		DeviceType:        mapPhysicalDeviceType(prop.DeviceType),
		DeviceName:        string(nameBytes), // extracted up to NUL
		PipelineCacheUUID: string(uuidBytes), // extracted up to NUL
		Limits:            mapPhysicalDeviceLimits(prop.Limits),
		SparseProperties:  mapPhysicalDeviceSparseProperties(prop.SparseProperties),
	}
}

func mapPhysicalDeviceType(typ vulkan_const.PhysicalDeviceType) gpu_types.PhysicalDeviceType {
	switch typ {
	case vulkan_const.PhysicalDeviceTypeOther:
		return gpu_types.PhysicalDeviceTypeOther
	case vulkan_const.PhysicalDeviceTypeIntegratedGpu:
		return gpu_types.PhysicalDeviceTypeIntegratedGpu
	case vulkan_const.PhysicalDeviceTypeDiscreteGpu:
		return gpu_types.PhysicalDeviceTypeDiscreteGpu
	case vulkan_const.PhysicalDeviceTypeVirtualGpu:
		return gpu_types.PhysicalDeviceTypeVirtualGpu
	case vulkan_const.PhysicalDeviceTypeCpu:
		return gpu_types.PhysicalDeviceTypeCpu
	}
	slog.Error("invalid physical device mapping from vulkan to kaiju", "type", typ)
	return 0
}

func mapPhysicalDeviceLimits(limits vk.PhysicalDeviceLimits) GPUPhysicalDeviceLimits {
	return GPUPhysicalDeviceLimits{
		MaxImageDimension1D:                             limits.MaxImageDimension1D,
		MaxImageDimension2D:                             limits.MaxImageDimension2D,
		MaxImageDimension3D:                             limits.MaxImageDimension3D,
		MaxImageDimensionCube:                           limits.MaxImageDimensionCube,
		MaxImageArrayLayers:                             limits.MaxImageArrayLayers,
		MaxTexelBufferElements:                          limits.MaxTexelBufferElements,
		MaxUniformBufferRange:                           limits.MaxUniformBufferRange,
		MaxStorageBufferRange:                           limits.MaxStorageBufferRange,
		MaxPushConstantsSize:                            limits.MaxPushConstantsSize,
		MaxMemoryAllocationCount:                        limits.MaxMemoryAllocationCount,
		MaxSamplerAllocationCount:                       limits.MaxSamplerAllocationCount,
		BufferImageGranularity:                          uintptr(limits.BufferImageGranularity),
		SparseAddressSpaceSize:                          uintptr(limits.SparseAddressSpaceSize),
		MaxBoundDescriptorSets:                          limits.MaxBoundDescriptorSets,
		MaxPerStageDescriptorSamplers:                   limits.MaxPerStageDescriptorSamplers,
		MaxPerStageDescriptorUniformBuffers:             limits.MaxPerStageDescriptorUniformBuffers,
		MaxPerStageDescriptorStorageBuffers:             limits.MaxPerStageDescriptorStorageBuffers,
		MaxPerStageDescriptorSampledImages:              limits.MaxPerStageDescriptorSampledImages,
		MaxPerStageDescriptorStorageImages:              limits.MaxPerStageDescriptorStorageImages,
		MaxPerStageDescriptorInputAttachments:           limits.MaxPerStageDescriptorInputAttachments,
		MaxPerStageResources:                            limits.MaxPerStageResources,
		MaxDescriptorSetSamplers:                        limits.MaxDescriptorSetSamplers,
		MaxDescriptorSetUniformBuffers:                  limits.MaxDescriptorSetUniformBuffers,
		MaxDescriptorSetUniformBuffersDynamic:           limits.MaxDescriptorSetUniformBuffersDynamic,
		MaxDescriptorSetStorageBuffers:                  limits.MaxDescriptorSetStorageBuffers,
		MaxDescriptorSetStorageBuffersDynamic:           limits.MaxDescriptorSetStorageBuffersDynamic,
		MaxDescriptorSetSampledImages:                   limits.MaxDescriptorSetSampledImages,
		MaxDescriptorSetStorageImages:                   limits.MaxDescriptorSetStorageImages,
		MaxDescriptorSetInputAttachments:                limits.MaxDescriptorSetInputAttachments,
		MaxVertexInputAttributes:                        limits.MaxVertexInputAttributes,
		MaxVertexInputBindings:                          limits.MaxVertexInputBindings,
		MaxVertexInputAttributeOffset:                   limits.MaxVertexInputAttributeOffset,
		MaxVertexInputBindingStride:                     limits.MaxVertexInputBindingStride,
		MaxVertexOutputComponents:                       limits.MaxVertexOutputComponents,
		MaxTessellationGenerationLevel:                  limits.MaxTessellationGenerationLevel,
		MaxTessellationPatchSize:                        limits.MaxTessellationPatchSize,
		MaxTessellationControlPerVertexInputComponents:  limits.MaxTessellationControlPerVertexInputComponents,
		MaxTessellationControlPerVertexOutputComponents: limits.MaxTessellationControlPerVertexOutputComponents,
		MaxTessellationControlPerPatchOutputComponents:  limits.MaxTessellationControlPerPatchOutputComponents,
		MaxTessellationControlTotalOutputComponents:     limits.MaxTessellationControlTotalOutputComponents,
		MaxTessellationEvaluationInputComponents:        limits.MaxTessellationEvaluationInputComponents,
		MaxTessellationEvaluationOutputComponents:       limits.MaxTessellationEvaluationOutputComponents,
		MaxGeometryShaderInvocations:                    limits.MaxGeometryShaderInvocations,
		MaxGeometryInputComponents:                      limits.MaxGeometryInputComponents,
		MaxGeometryOutputComponents:                     limits.MaxGeometryOutputComponents,
		MaxGeometryOutputVertices:                       limits.MaxGeometryOutputVertices,
		MaxGeometryTotalOutputComponents:                limits.MaxGeometryTotalOutputComponents,
		MaxFragmentInputComponents:                      limits.MaxFragmentInputComponents,
		MaxFragmentOutputAttachments:                    limits.MaxFragmentOutputAttachments,
		MaxFragmentDualSrcAttachments:                   limits.MaxFragmentDualSrcAttachments,
		MaxFragmentCombinedOutputResources:              limits.MaxFragmentCombinedOutputResources,
		MaxComputeSharedMemorySize:                      limits.MaxComputeSharedMemorySize,
		MaxComputeWorkGroupCount:                        limits.MaxComputeWorkGroupCount,
		MaxComputeWorkGroupInvocations:                  limits.MaxComputeWorkGroupInvocations,
		MaxComputeWorkGroupSize:                         limits.MaxComputeWorkGroupSize,
		SubPixelPrecisionBits:                           limits.SubPixelPrecisionBits,
		SubTexelPrecisionBits:                           limits.SubTexelPrecisionBits,
		MipmapPrecisionBits:                             limits.MipmapPrecisionBits,
		MaxDrawIndexedIndexValue:                        limits.MaxDrawIndexedIndexValue,
		MaxDrawIndirectCount:                            limits.MaxDrawIndirectCount,
		MaxSamplerLodBias:                               limits.MaxSamplerLodBias,
		MaxSamplerAnisotropy:                            limits.MaxSamplerAnisotropy,
		MaxViewports:                                    limits.MaxViewports,
		MaxViewportDimensions:                           limits.MaxViewportDimensions,
		ViewportBoundsRange:                             limits.ViewportBoundsRange,
		ViewportSubPixelBits:                            limits.ViewportSubPixelBits,
		MinMemoryMapAlignment:                           limits.MinMemoryMapAlignment,
		MinTexelBufferOffsetAlignment:                   uintptr(limits.MinTexelBufferOffsetAlignment),
		MinUniformBufferOffsetAlignment:                 uintptr(limits.MinUniformBufferOffsetAlignment),
		MinStorageBufferOffsetAlignment:                 uintptr(limits.MinStorageBufferOffsetAlignment),
		MinTexelOffset:                                  limits.MinTexelOffset,
		MaxTexelOffset:                                  limits.MaxTexelOffset,
		MinTexelGatherOffset:                            limits.MinTexelGatherOffset,
		MaxTexelGatherOffset:                            limits.MaxTexelGatherOffset,
		MinInterpolationOffset:                          limits.MinInterpolationOffset,
		MaxInterpolationOffset:                          limits.MaxInterpolationOffset,
		SubPixelInterpolationOffsetBits:                 limits.SubPixelInterpolationOffsetBits,
		MaxFramebufferWidth:                             limits.MaxFramebufferWidth,
		MaxFramebufferHeight:                            limits.MaxFramebufferHeight,
		MaxFramebufferLayers:                            limits.MaxFramebufferLayers,
		FramebufferColorSampleCounts:                    mapSampleCountFlags(limits.FramebufferColorSampleCounts),
		FramebufferDepthSampleCounts:                    mapSampleCountFlags(limits.FramebufferDepthSampleCounts),
		FramebufferStencilSampleCounts:                  mapSampleCountFlags(limits.FramebufferStencilSampleCounts),
		FramebufferNoAttachmentsSampleCounts:            mapSampleCountFlags(limits.FramebufferNoAttachmentsSampleCounts),
		MaxColorAttachments:                             limits.MaxColorAttachments,
		SampledImageColorSampleCounts:                   mapSampleCountFlags(limits.SampledImageColorSampleCounts),
		SampledImageIntegerSampleCounts:                 mapSampleCountFlags(limits.SampledImageIntegerSampleCounts),
		SampledImageDepthSampleCounts:                   mapSampleCountFlags(limits.SampledImageDepthSampleCounts),
		SampledImageStencilSampleCounts:                 mapSampleCountFlags(limits.SampledImageStencilSampleCounts),
		StorageImageSampleCounts:                        mapSampleCountFlags(limits.StorageImageSampleCounts),
		MaxSampleMaskWords:                              limits.MaxSampleMaskWords,
		TimestampComputeAndGraphics:                     limits.TimestampComputeAndGraphics != 0,
		TimestampPeriod:                                 limits.TimestampPeriod,
		MaxClipDistances:                                limits.MaxClipDistances,
		MaxCullDistances:                                limits.MaxCullDistances,
		MaxCombinedClipAndCullDistances:                 limits.MaxCombinedClipAndCullDistances,
		DiscreteQueuePriorities:                         limits.DiscreteQueuePriorities,
		PointSizeRange:                                  limits.PointSizeRange,
		LineWidthRange:                                  limits.LineWidthRange,
		PointSizeGranularity:                            limits.PointSizeGranularity,
		LineWidthGranularity:                            limits.LineWidthGranularity,
		StrictLines:                                     limits.StrictLines != 0,
		StandardSampleLocations:                         limits.StandardSampleLocations != 0,
		OptimalBufferCopyOffsetAlignment:                uintptr(limits.OptimalBufferCopyOffsetAlignment),
		OptimalBufferCopyRowPitchAlignment:              uintptr(limits.OptimalBufferCopyRowPitchAlignment),
		NonCoherentAtomSize:                             uintptr(limits.NonCoherentAtomSize),
	}
}

func mapPhysicalDeviceSparseProperties(sparse vk.PhysicalDeviceSparseProperties) GPUPhysicalDeviceSparseProperties {
	return GPUPhysicalDeviceSparseProperties{
		ResidencyStandard2DBlockShape:            sparse.ResidencyStandard2DBlockShape != 0,
		ResidencyStandard2DMultisampleBlockShape: sparse.ResidencyStandard2DMultisampleBlockShape != 0,
		ResidencyStandard3DBlockShape:            sparse.ResidencyStandard3DBlockShape != 0,
		ResidencyAlignedMipSize:                  sparse.ResidencyAlignedMipSize != 0,
		ResidencyNonResidentStrict:               sparse.ResidencyNonResidentStrict != 0,
	}
}

func mapSampleCountFlags(bits vk.SampleCountFlags) gpu_types.SampleCountFlags {
	// Directly cast Vulkan sample count flag bits to the internal GPUSampleCountFlags type.
	// The underlying values match (1, 2, 4, 8, 16, 32, 64), so a simple conversion is sufficient.
	return gpu_types.SampleCountFlags(bits)
}

func (g *GPUPhysicalDevice) maxUsableSampleCount() gpu_types.SampleCountFlags {
	defer tracing.NewRegion("GPUPhysicalDevice.maxUsableSampleCount").End()
	counts := vk.SampleCountFlags(g.Properties.Limits.FramebufferColorSampleCounts & g.Properties.Limits.FramebufferDepthSampleCounts)
	if (counts & vk.SampleCountFlags(vulkan_const.SampleCount64Bit)) != 0 {
		return gpu_types.SampleCount64Bit
	}
	if (counts & vk.SampleCountFlags(vulkan_const.SampleCount32Bit)) != 0 {
		return gpu_types.SampleCount32Bit
	}
	if (counts & vk.SampleCountFlags(vulkan_const.SampleCount16Bit)) != 0 {
		return gpu_types.SampleCount16Bit
	}
	if (counts & vk.SampleCountFlags(vulkan_const.SampleCount8Bit)) != 0 {
		return gpu_types.SampleCount8Bit
	}
	if (counts & vk.SampleCountFlags(vulkan_const.SampleCount4Bit)) != 0 {
		return gpu_types.SampleCount4Bit
	}
	if (counts & vk.SampleCountFlags(vulkan_const.SampleCount2Bit)) != 0 {
		return gpu_types.SampleCount2Bit
	}
	return gpu_types.SampleCount1Bit
}
