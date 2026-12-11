package vulkan

import (
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/rendering/vulkan_const"
)

// MVKDeviceConfiguration as declared in moltenVK/vk_mvk_moltenvk.h:36
type MVKDeviceConfiguration struct {
	DebugMode                    Bool32
	ShaderConversionFlipVertexY  Bool32
	SupportLargeQueryPools       Bool32
	PerformanceTracking          Bool32
	PerformanceLoggingFrameCount uint32
}

// MVKPhysicalDeviceMetalFeatures as declared in moltenVK/vk_mvk_moltenvk.h:45
type MVKPhysicalDeviceMetalFeatures struct {
	MslVersion                float32
	IndirectDrawing           Bool32
	BaseVertexInstanceDrawing Bool32
	DynamicMTLBuffers         Bool32
	ShaderSpecialization      Bool32
	IOSurfaces                Bool32
	TexelBuffers              Bool32
	DepthClipMode             Bool32
	MaxPerStageBufferCount    uint32
	MaxPerStageTextureCount   uint32
	MaxPerStageSamplerCount   uint32
	MaxMTLBufferSize          DeviceSize
	MtlBufferAlignment        DeviceSize
	MaxQueryBufferSize        DeviceSize
	SupportedSampleCounts     SampleCountFlags
}

// MVKSwapchainPerformance as declared in moltenVK/vk_mvk_moltenvk.h:64
type MVKSwapchainPerformance struct {
	LastFrameInterval      float64
	AverageFrameInterval   float64
	AverageFramesPerSecond float64
}

// ActivateMoltenVKLicenseMVK function as declared in moltenVK/vk_mvk_moltenvk.h:145
func ActivateMoltenVKLicenseMVK(licenseID string, licenseKey string, acceptLicenseTermsAndConditions Bool32) vulkan_const.Result {
	fn := globalDispatch()[vkActivateMoltenVKLicenseMVK]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	licenseIDBuf := append([]byte(licenseID), 0)
	licenseKeyBuf := append([]byte(licenseKey), 0)
	r := dynlib.Call3(fn,
		uintptr(unsafe.Pointer(&licenseIDBuf[0])),
		uintptr(unsafe.Pointer(&licenseKeyBuf[0])),
		uintptr(acceptLicenseTermsAndConditions))

	return vulkan_const.Result(int32(r))
}

// ActivateMoltenVKLicensesMVK function as declared in moltenVK/vk_mvk_moltenvk.h:184
func ActivateMoltenVKLicensesMVK() vulkan_const.Result {
	fn := globalDispatch()[vkActivateMoltenVKLicensesMVK]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	return vulkan_const.Result(int32(dynlib.Call0(fn)))
}

// GetMoltenVKDeviceConfigurationMVK function as declared in moltenVK/vk_mvk_moltenvk.h
// (void in the header; the binding's vulkan_const.Result return reports feature
// availability, vulkan_const.Success after a resolved call).
func GetMoltenVKDeviceConfigurationMVK(device Device, pConfiguration *MVKDeviceConfiguration) vulkan_const.Result {
	fn := dispatchFor(device)[vkGetMoltenVKDeviceConfigurationMVK]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	dynlib.Call2(fn,
		uintptr(device), uintptr(unsafe.Pointer(pConfiguration)))

	return vulkan_const.Success
}

// SetMoltenVKDeviceConfigurationMVK function as declared in moltenVK/vk_mvk_moltenvk.h
func SetMoltenVKDeviceConfigurationMVK(device Device, pConfiguration *MVKDeviceConfiguration) vulkan_const.Result {
	fn := dispatchFor(device)[vkSetMoltenVKDeviceConfigurationMVK]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	r := dynlib.Call2(fn,
		uintptr(device), uintptr(unsafe.Pointer(pConfiguration)))

	return vulkan_const.Result(int32(r))
}

// GetPhysicalDeviceMetalFeaturesMVK function as declared in moltenVK/vk_mvk_moltenvk.h
// (void in the header; see GetMoltenVKDeviceConfigurationMVK).
func GetPhysicalDeviceMetalFeaturesMVK(physicalDevice PhysicalDevice, pMetalFeatures *MVKPhysicalDeviceMetalFeatures) vulkan_const.Result {
	fn := dispatchFor(physicalDevice)[vkGetPhysicalDeviceMetalFeaturesMVK]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	dynlib.Call2(fn,
		uintptr(physicalDevice), uintptr(unsafe.Pointer(pMetalFeatures)))

	return vulkan_const.Success
}

// GetSwapchainPerformanceMVK function as declared in moltenVK/vk_mvk_moltenvk.h
// (void in the header; see GetMoltenVKDeviceConfigurationMVK).
func GetSwapchainPerformanceMVK(device Device, swapchain Swapchain, pSwapchainPerf *MVKSwapchainPerformance) vulkan_const.Result {
	fn := dispatchFor(device)[vkGetSwapchainPerformanceMVK]
	if fn == 0 {
		return vulkan_const.ErrorFeatureNotPresent
	}
	dynlib.Call3(fn,
		uintptr(device), uintptr(swapchain), uintptr(unsafe.Pointer(pSwapchainPerf)))

	return vulkan_const.Success
}
