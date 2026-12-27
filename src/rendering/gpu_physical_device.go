/******************************************************************************/
/* gpu_physical_device.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"log/slog"
	"strings"
	"unsafe"

	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/internal/gpuid"
)

type GPUPhysicalDevice struct {
	handle              unsafe.Pointer
	Features            GPUPhysicalDeviceFeatures
	Properties          GPUPhysicalDeviceProperties
	QueueFamilies       []GPUQueueFamily
	Extensions          []GPUPhysicalDeviceExtension
	SurfaceFormats      []gpu_types.SurfaceFormat
	PresentModes        []gpu_types.PresentMode
	SurfaceCapabilities gpu_types.SurfaceCapabilities
}

type GPUPhysicalDeviceMemoryProperties struct {
	MemoryTypes []gpu_types.MemoryType
	MemoryHeaps []gpu_types.MemoryHeap
}

type GPUPhysicalDeviceExtension struct {
	Name    string
	Version uint32
}

type GPUPhysicalDeviceFeatures struct {
	RobustBufferAccess                      bool
	FullDrawIndexUint32                     bool
	ImageCubeArray                          bool
	IndependentBlend                        bool
	GeometryShader                          bool
	TessellationShader                      bool
	SampleRateShading                       bool
	DualSrcBlend                            bool
	LogicOp                                 bool
	MultiDrawIndirect                       bool
	DrawIndirectFirstInstance               bool
	DepthClamp                              bool
	DepthBiasClamp                          bool
	FillModeNonSolid                        bool
	DepthBounds                             bool
	WideLines                               bool
	LargePoints                             bool
	AlphaToOne                              bool
	MultiViewport                           bool
	SamplerAnisotropy                       bool
	TextureCompressionETC2                  bool
	TextureCompressionASTC_LDR              bool
	TextureCompressionBC                    bool
	OcclusionQueryPrecise                   bool
	PipelineStatisticsQuery                 bool
	VertexPipelineStoresAndAtomics          bool
	FragmentStoresAndAtomics                bool
	ShaderTessellationAndGeometryPointSize  bool
	ShaderImageGatherExtended               bool
	ShaderStorageImageExtendedFormats       bool
	ShaderStorageImageMultisample           bool
	ShaderStorageImageReadWithoutFormat     bool
	ShaderStorageImageWriteWithoutFormat    bool
	ShaderUniformBufferArrayDynamicIndexing bool
	ShaderSampledImageArrayDynamicIndexing  bool
	ShaderStorageBufferArrayDynamicIndexing bool
	ShaderStorageImageArrayDynamicIndexing  bool
	ShaderClipDistance                      bool
	ShaderCullDistance                      bool
	ShaderFloat64                           bool
	ShaderInt64                             bool
	ShaderInt16                             bool
	ShaderResourceResidency                 bool
	ShaderResourceMinLod                    bool
	SparseBinding                           bool
	SparseResidencyBuffer                   bool
	SparseResidencyImage2D                  bool
	SparseResidencyImage3D                  bool
	SparseResidency2Samples                 bool
	SparseResidency4Samples                 bool
	SparseResidency8Samples                 bool
	SparseResidency16Samples                bool
	SparseResidencyAliased                  bool
	VariableMultisampleRate                 bool
	InheritedQueries                        bool
}

type GPUPhysicalDeviceProperties struct {
	ApiVersion        uint32
	DriverVersion     uint32
	VendorID          uint32
	DeviceID          uint32
	DeviceType        gpu_types.PhysicalDeviceType
	DeviceName        string
	PipelineCacheUUID string
	Limits            GPUPhysicalDeviceLimits
	SparseProperties  GPUPhysicalDeviceSparseProperties
}

type GPUPhysicalDeviceLimits struct {
	MaxImageDimension1D                               uint32
	MaxImageDimension2D                               uint32
	MaxImageDimension3D                               uint32
	MaxImageDimensionCube                             uint32
	MaxImageArrayLayers                               uint32
	MaxTexelBufferElements                            uint32
	MaxUniformBufferRange                             uint32
	MaxStorageBufferRange                             uint32
	MaxPushConstantsSize                              uint32
	MaxMemoryAllocationCount                          uint32
	MaxSamplerAllocationCount                         uint32
	BufferImageGranularity                            uintptr
	SparseAddressSpaceSize                            uintptr
	MaxBoundDescriptorSets                            uint32
	MaxPerStageDescriptorSamplers                     uint32
	MaxPerStageDescriptorUniformBuffers               uint32
	MaxPerStageDescriptorStorageBuffers               uint32
	MaxPerStageDescriptorSampledImages                uint32
	MaxPerStageDescriptorStorageImages                uint32
	MaxPerStageDescriptorInputAttachments             uint32
	MaxPerStageResources                              uint32
	MaxDescriptorSetSamplers                          uint32
	MaxDescriptorSetUniformBuffers                    uint32
	MaxDescriptorSetUniformBuffersDynamic             uint32
	MaxDescriptorSetStorageBuffers                    uint32
	MaxDescriptorSetStorageBuffersDynamic             uint32
	MaxDescriptorSetSampledImages                     uint32
	MaxDescriptorSetStorageImages                     uint32
	MaxDescriptorSetInputAttachments                  uint32
	MaxPerStageDescriptorUpdateAfterBindSamplers      uint32
	MaxPerStageDescriptorUpdateAfterBindSampledImages uint32
	MaxDescriptorSetUpdateAfterBindSamplers           uint32
	MaxDescriptorSetUpdateAfterBindSampledImages      uint32
	MaxVertexInputAttributes                          uint32
	MaxVertexInputBindings                            uint32
	MaxVertexInputAttributeOffset                     uint32
	MaxVertexInputBindingStride                       uint32
	MaxVertexOutputComponents                         uint32
	MaxTessellationGenerationLevel                    uint32
	MaxTessellationPatchSize                          uint32
	MaxTessellationControlPerVertexInputComponents    uint32
	MaxTessellationControlPerVertexOutputComponents   uint32
	MaxTessellationControlPerPatchOutputComponents    uint32
	MaxTessellationControlTotalOutputComponents       uint32
	MaxTessellationEvaluationInputComponents          uint32
	MaxTessellationEvaluationOutputComponents         uint32
	MaxGeometryShaderInvocations                      uint32
	MaxGeometryInputComponents                        uint32
	MaxGeometryOutputComponents                       uint32
	MaxGeometryOutputVertices                         uint32
	MaxGeometryTotalOutputComponents                  uint32
	MaxFragmentInputComponents                        uint32
	MaxFragmentOutputAttachments                      uint32
	MaxFragmentDualSrcAttachments                     uint32
	MaxFragmentCombinedOutputResources                uint32
	MaxComputeSharedMemorySize                        uint32
	MaxComputeWorkGroupCount                          [3]uint32
	MaxComputeWorkGroupInvocations                    uint32
	MaxComputeWorkGroupSize                           [3]uint32
	SubPixelPrecisionBits                             uint32
	SubTexelPrecisionBits                             uint32
	MipmapPrecisionBits                               uint32
	MaxDrawIndexedIndexValue                          uint32
	MaxDrawIndirectCount                              uint32
	MaxSamplerLodBias                                 float32
	MaxSamplerAnisotropy                              float32
	MaxViewports                                      uint32
	MaxViewportDimensions                             [2]uint32
	ViewportBoundsRange                               [2]float32
	ViewportSubPixelBits                              uint32
	MinMemoryMapAlignment                             uint
	MinTexelBufferOffsetAlignment                     uintptr
	MinUniformBufferOffsetAlignment                   uintptr
	MinStorageBufferOffsetAlignment                   uintptr
	MinTexelOffset                                    int32
	MaxTexelOffset                                    uint32
	MinTexelGatherOffset                              int32
	MaxTexelGatherOffset                              uint32
	MinInterpolationOffset                            float32
	MaxInterpolationOffset                            float32
	SubPixelInterpolationOffsetBits                   uint32
	MaxFramebufferWidth                               uint32
	MaxFramebufferHeight                              uint32
	MaxFramebufferLayers                              uint32
	FramebufferColorSampleCounts                      gpu_types.SampleCountFlags
	FramebufferDepthSampleCounts                      gpu_types.SampleCountFlags
	FramebufferStencilSampleCounts                    gpu_types.SampleCountFlags
	FramebufferNoAttachmentsSampleCounts              gpu_types.SampleCountFlags
	MaxColorAttachments                               uint32
	SampledImageColorSampleCounts                     gpu_types.SampleCountFlags
	SampledImageIntegerSampleCounts                   gpu_types.SampleCountFlags
	SampledImageDepthSampleCounts                     gpu_types.SampleCountFlags
	SampledImageStencilSampleCounts                   gpu_types.SampleCountFlags
	StorageImageSampleCounts                          gpu_types.SampleCountFlags
	MaxSampleMaskWords                                uint32
	TimestampComputeAndGraphics                       bool
	TimestampPeriod                                   float32
	MaxClipDistances                                  uint32
	MaxCullDistances                                  uint32
	MaxCombinedClipAndCullDistances                   uint32
	DiscreteQueuePriorities                           uint32
	PointSizeRange                                    [2]float32
	LineWidthRange                                    [2]float32
	PointSizeGranularity                              float32
	LineWidthGranularity                              float32
	StrictLines                                       bool
	StandardSampleLocations                           bool
	OptimalBufferCopyOffsetAlignment                  uintptr
	OptimalBufferCopyRowPitchAlignment                uintptr
	NonCoherentAtomSize                               uintptr
}

type GPUPhysicalDeviceSparseProperties struct {
	ResidencyStandard2DBlockShape            bool
	ResidencyStandard2DMultisampleBlockShape bool
	ResidencyStandard3DBlockShape            bool
	ResidencyAlignedMipSize                  bool
	ResidencyNonResidentStrict               bool
}

func ListPhysicalGpuDevices(inst *GPUApplicationInstance) ([]GPUPhysicalDevice, error) {
	defer tracing.NewRegion("rendering.ListPhysicalGpuDevices").End()
	return listPhysicalGpuDevicesImpl(inst)
}

func (g *GPUPhysicalDevice) IsValid() bool { return g.handle != nil }

func (g *GPUPhysicalDevice) FindGraphicsFamiliy() GPUQueueFamily {
	defer tracing.NewRegion("GPUPhysicalDevice.FindGraphicsFamiliy").End()
	for i := range g.QueueFamilies {
		if g.QueueFamilies[i].IsGraphics {
			return g.QueueFamilies[i]
		}
	}
	return InvalidGPUQueueFamily()
}

func (g *GPUPhysicalDevice) FindComputeFamiliy() GPUQueueFamily {
	defer tracing.NewRegion("GPUPhysicalDevice.FindComputeFamiliy").End()
	for i := range g.QueueFamilies {
		if g.QueueFamilies[i].IsCompute {
			return g.QueueFamilies[i]
		}
	}
	return InvalidGPUQueueFamily()
}

func (g *GPUPhysicalDevice) FindPresentFamily() GPUQueueFamily {
	defer tracing.NewRegion("GPUPhysicalDevice.FindPresentFamily").End()
	for i := range g.QueueFamilies {
		if g.QueueFamilies[i].HasPresentSupport {
			return g.QueueFamilies[i]
		}
	}
	return InvalidGPUQueueFamily()
}

func (g *GPUPhysicalDevice) IsExtensionSupported(extension string) bool {
	defer tracing.NewRegion("GPUPhysicalDevice.IsExtensionSupported").End()
	for i := range g.Extensions {
		if strings.EqualFold(g.Extensions[i].Name, extension) {
			return true
		}
	}
	return false
}

func (g *GPUPhysicalDevice) MaxUsableSampleCount() gpu_types.SampleCountFlags {
	defer tracing.NewRegion("GPUPhysicalDevice.MaxUsableSampleCount").End()
	return g.maxUsableSampleCount()
}

func (g *GPUPhysicalDevice) FormatProperties(format gpu_types.Format) gpu_types.FormatProperties {
	defer tracing.NewRegion("GPUPhysicalDevice.FormatProperties").End()
	return g.formatPropertiesImpl(format)
}

func (g *GPUPhysicalDevice) FindSupportedFormat(candidates []gpu_types.Format, tiling gpu_types.ImageTiling, features gpu_types.FormatFeatureFlags) gpu_types.Format {
	for i := 0; i < len(candidates); i++ {
		format := candidates[i]
		props := g.FormatProperties(format)
		if tiling == gpu_types.ImageTilingLinear && (props.LinearTilingFeatures&features) == features {
			return format
		} else if tiling == gpu_types.ImageTilingOptimal && (props.OptimalTilingFeatures&features) == features {
			return format
		}
	}
	slog.Error("Failed to find supported format")
	// TODO:  Return an error too
	return candidates[0]
}

func (g *GPUPhysicalDevice) FindMemoryType(typeFilter uint32, properties gpu_types.MemoryPropertyFlags) int {
	defer tracing.NewRegion("GPUPhysicalDevice.FindMemoryType").End()
	return g.findMemoryTypeImpl(typeFilter, properties)
}

func (g *GPUPhysicalDevice) PadBufferSize(size uintptr) uintptr {
	// Calculate required alignment based on minimum device offset alignment
	minUboAlignment := g.Properties.Limits.MinUniformBufferOffsetAlignment
	alignedSize := size
	if minUboAlignment > 0 {
		alignedSize = (alignedSize + minUboAlignment - 1) & ^(minUboAlignment - 1)
	}
	return alignedSize
}

func (g *GPUPhysicalDevice) RefreshSurfaceCapabilities(surface unsafe.Pointer) {
	defer tracing.NewRegion("GPUPhysicalDevice.RefreshSurfaceCapabilities").End()
	if err := g.refreshSurfaceCapabilitiesImpl(surface); err != nil {
		slog.Warn("failed to refresh surface capabilities", "error", err)
	}
}

func (g *GPUPhysicalDevice) isPhysicalDeviceSuitableForRendering() bool {
	defer tracing.NewRegion("GPUPhysicalDevice.isPhysicalDeviceSuitableForRendering").End()
	exts := requiredDeviceExtensions()
	hasExtensions := true
	for i := 0; i < len(exts) && hasExtensions; i++ {
		// TODO:  This is temp, the extensions are probably going to change
		// with the new GPU implementation
		exts[i] = strings.TrimRight(exts[i], "\x00")
		hasExtensions = g.IsExtensionSupported(exts[i])
	}
	swapChainAdequate := false
	if hasExtensions {
		swapChainAdequate = len(g.SurfaceFormats) > 0 && len(g.PresentModes) > 0
	}
	graphicsFam := g.FindGraphicsFamiliy()
	presentFam := g.FindPresentFamily()
	return graphicsFam.IsValid() && presentFam.IsValid() &&
		hasExtensions && swapChainAdequate &&
		g.Features.SamplerAnisotropy
}

func selectVulkanDevice(options []GPUPhysicalDevice) (int, error) {
	defer tracing.NewRegion("rendering.selectVulkanDevice").End()
	requested, err := gpuid.Requested()
	if err != nil {
		return -1, err
	}
	slog.Info("locating suitable physical graphics device")
	selectedIndex := -1
	for i := range options {
		g := &options[i]
		p := &g.Properties
		id := gpuid.ID{Vendor: p.VendorID, Device: p.DeviceID}
		if requested != nil && (id != *requested || p.DeviceType == gpu_types.PhysicalDeviceTypeCpu) {
			continue
		}
		if !g.IsValid() || !g.isPhysicalDeviceSuitableForRendering() {
			continue
		}
		if requested != nil {
			return i, nil
		}
		pick := selectedIndex < 0
		if !pick {
			best := &options[selectedIndex].Properties
			t, ct := best.DeviceType, p.DeviceType
			m, cm := best.Limits.MaxComputeSharedMemorySize, p.Limits.MaxComputeSharedMemorySize
			a, ca := best.ApiVersion, p.ApiVersion
			d, cd := best.DriverVersion, p.DriverVersion
			if isPhysicalDeviceBetterType(ct, t) {
				pick = true
			} else if t == ct {
				pick = m < cm
				pick = pick || (m == cm && a < ca)
				pick = pick || (m == cm && a == ca && d < cd)
			}
		}
		if pick {
			selectedIndex = i
		}
	}
	if requested != nil {
		return -1, fmt.Errorf("no suitable Vulkan graphics adapter for KAIJU_GPU_ID=%s", requested)
	}
	if selectedIndex < 0 {
		return -1, fmt.Errorf("failed to find a compatible physical device")
	}
	return selectedIndex, nil
}

func isPhysicalDeviceBetterType(a gpu_types.PhysicalDeviceType, b gpu_types.PhysicalDeviceType) bool {
	defer tracing.NewRegion("rendering.isPhysicalDeviceBetterType").End()
	type score struct {
		deviceType gpu_types.PhysicalDeviceType
		score      int
	}
	scores := []score{
		{gpu_types.PhysicalDeviceTypeCpu, 1},
		{gpu_types.PhysicalDeviceTypeOther, 1},
		{gpu_types.PhysicalDeviceTypeVirtualGpu, 1},
		{gpu_types.PhysicalDeviceTypeIntegratedGpu, 2},
		{gpu_types.PhysicalDeviceTypeDiscreteGpu, 3},
	}
	aScore, bScore := 0, 0
	for i := 0; i < len(scores); i++ {
		if scores[i].deviceType == a {
			aScore += scores[i].score
		}
		if scores[i].deviceType == b {
			bScore += scores[i].score
		}
	}
	return aScore > bScore
}

func (g *GPUPhysicalDevice) FormatIsTileable(format gpu_types.Format, tiling gpu_types.ImageTiling) bool {
	defer tracing.NewRegion("GPUPhysicalDevice.FormatIsTileable").End()
	props := g.FormatProperties(format)
	switch tiling {
	case gpu_types.ImageTilingOptimal:
		return (props.OptimalTilingFeatures & gpu_types.FormatFeatureSampledImageFilterLinearBit) != 0
	case gpu_types.ImageTilingLinear:
		return (props.LinearTilingFeatures & gpu_types.FormatFeatureSampledImageFilterLinearBit) != 0
	default:
		return false
	}
}
