package vulkan

import (
	"reflect"
	"testing"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan_const"
)

// Sizes, alignments and field offsets measured by Adventure's C layout
// probes on Windows and Linux amd64 against the same Vulkan 1.1.88 headers.
// Keep the measurements here so the test requires no SDK or C compiler.
func checkLayout[T any](t *testing.T, size, align uintptr, offsets ...uintptr) {
	t.Helper()
	typ := reflect.TypeFor[T]()
	if typ.Size() != size || typ.Align() != int(align) || typ.NumField() != len(offsets) {
		t.Errorf("%v: got size/align/fields %d/%d/%d, want %d/%d/%d", typ, typ.Size(), typ.Align(), typ.NumField(), size, align, len(offsets))
		return
	}
	for i, want := range offsets {
		if f := typ.Field(i); f.Offset != want {
			t.Errorf("%v.%s offset %d, want %d", typ, f.Name, f.Offset, want)
		}
	}
}

func TestVulkanLayouts(t *testing.T) {
	checkLayout[AccelerationStructureCreateInfoNVX](t, 48, 8, 0, 8, 16, 20, 24, 32, 36, 40)
	checkLayout[AccelerationStructureMemoryRequirementsInfoNVX](t, 24, 8, 0, 8, 16)
	checkLayout[AcquireNextImageInfo](t, 56, 8, 0, 8, 16, 24, 32, 40, 48)
	checkLayout[ApplicationInfo](t, 48, 8, 0, 8, 16, 24, 32, 40, 44)
	checkLayout[AttachmentDescription](t, 36, 4, 0, 4, 8, 12, 16, 20, 24, 28, 32)
	checkLayout[AttachmentDescription2](t, 56, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 44, 48)
	checkLayout[AttachmentReference](t, 8, 4, 0, 4)
	checkLayout[AttachmentReference2](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[AttachmentSampleLocations](t, 48, 8, 0, 8)
	checkLayout[BaseInStructure](t, 16, 8, 0, 8)
	checkLayout[BaseOutStructure](t, 16, 8, 0, 8)
	checkLayout[BindAccelerationStructureMemoryInfoNVX](t, 56, 8, 0, 8, 16, 24, 32, 40, 48)
	checkLayout[BindBufferMemoryDeviceGroupInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[BindBufferMemoryInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[BindImageMemoryDeviceGroupInfo](t, 48, 8, 0, 8, 16, 24, 32, 40)
	checkLayout[BindImageMemoryInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[BindImageMemorySwapchainInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[BindImagePlaneMemoryInfo](t, 24, 8, 0, 8, 16)
	checkLayout[BindSparseInfo](t, 96, 8, 0, 8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88)
	checkLayout[BufferCopy](t, 24, 8, 0, 8, 16)
	checkLayout[BufferCreateInfo](t, 56, 8, 0, 8, 16, 24, 32, 36, 40, 48)
	checkLayout[BufferImageCopy](t, 56, 8, 0, 8, 12, 16, 32, 44)
	checkLayout[BufferMemoryBarrier](t, 56, 8, 0, 8, 16, 20, 24, 28, 32, 40, 48)
	checkLayout[BufferMemoryRequirementsInfo2](t, 24, 8, 0, 8, 16)
	checkLayout[BufferViewCreateInfo](t, 56, 8, 0, 8, 16, 24, 32, 40, 48)
	checkLayout[CalibratedTimestampInfo](t, 24, 8, 0, 8, 16)
	checkLayout[CheckpointDataNV](t, 32, 8, 0, 8, 16, 24)
	checkLayout[ClearAttachment](t, 24, 4, 0, 4, 8)
	checkLayout[ClearDepthStencilValue](t, 8, 4, 0, 4)
	checkLayout[ClearRect](t, 24, 4, 0, 16, 20)
	checkLayout[CoarseSampleLocationNV](t, 12, 4, 0, 4, 8)
	checkLayout[CoarseSampleOrderCustomNV](t, 24, 8, 0, 4, 8, 16)
	checkLayout[CommandBufferAllocateInfo](t, 32, 8, 0, 8, 16, 24, 28)
	checkLayout[CommandBufferBeginInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[CommandBufferInheritanceConditionalRenderingInfo](t, 24, 8, 0, 8, 16)
	checkLayout[CommandBufferInheritanceInfo](t, 56, 8, 0, 8, 16, 24, 32, 40, 44, 48)
	checkLayout[CommandPoolCreateInfo](t, 24, 8, 0, 8, 16, 20)
	checkLayout[ComponentMapping](t, 16, 4, 0, 4, 8, 12)
	checkLayout[ComputePipelineCreateInfo](t, 96, 8, 0, 8, 16, 24, 72, 80, 88)
	checkLayout[ConditionalRenderingBeginInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[ConformanceVersion](t, 4, 1, 0, 1, 2, 3)
	checkLayout[CopyDescriptorSet](t, 56, 8, 0, 8, 16, 24, 28, 32, 40, 44, 48)
	checkLayout[DebugMarkerMarkerInfo](t, 40, 8, 0, 8, 16, 24)
	checkLayout[DebugMarkerObjectNameInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[DebugMarkerObjectTagInfo](t, 56, 8, 0, 8, 16, 24, 32, 40, 48)
	checkLayout[DebugReportCallbackCreateInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[DebugUtilsLabel](t, 40, 8, 0, 8, 16, 24)
	checkLayout[DebugUtilsObjectNameInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[DebugUtilsObjectTagInfo](t, 56, 8, 0, 8, 16, 24, 32, 40, 48)
	checkLayout[DedicatedAllocationBufferCreateInfoNV](t, 24, 8, 0, 8, 16)
	checkLayout[DedicatedAllocationImageCreateInfoNV](t, 24, 8, 0, 8, 16)
	checkLayout[DedicatedAllocationMemoryAllocateInfoNV](t, 32, 8, 0, 8, 16, 24)
	checkLayout[DescriptorAccelerationStructureInfoNVX](t, 32, 8, 0, 8, 16, 24)
	checkLayout[DescriptorBufferInfo](t, 24, 8, 0, 8, 16)
	checkLayout[DescriptorImageInfo](t, 24, 8, 0, 8, 16)
	checkLayout[DescriptorPoolCreateInfo](t, 40, 8, 0, 8, 16, 20, 24, 32)
	checkLayout[DescriptorPoolInlineUniformBlockCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[DescriptorPoolSize](t, 8, 4, 0, 4)
	checkLayout[DescriptorSetAllocateInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[DescriptorSetLayoutBinding](t, 24, 8, 0, 4, 8, 12, 16)
	checkLayout[DescriptorSetLayoutBindingFlagsCreateInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[DescriptorSetLayoutCreateInfo](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[DescriptorSetLayoutSupport](t, 24, 8, 0, 8, 16)
	checkLayout[DescriptorSetVariableDescriptorCountAllocateInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[DescriptorSetVariableDescriptorCountLayoutSupport](t, 24, 8, 0, 8, 16)
	checkLayout[DescriptorUpdateTemplateCreateInfo](t, 72, 8, 0, 8, 16, 20, 24, 32, 40, 48, 56, 64)
	checkLayout[DescriptorUpdateTemplateEntry](t, 32, 8, 0, 4, 8, 12, 16, 24)
	checkLayout[DeviceCreateInfo](t, 72, 8, 0, 8, 16, 20, 24, 32, 40, 48, 56, 64)
	checkLayout[DeviceEventInfo](t, 24, 8, 0, 8, 16)
	checkLayout[DeviceGeneratedCommandsFeaturesNVX](t, 24, 8, 0, 8, 16)
	checkLayout[DeviceGeneratedCommandsLimitsNVX](t, 40, 8, 0, 8, 16, 20, 24, 28, 32)
	checkLayout[DeviceGroupBindSparseInfo](t, 24, 8, 0, 8, 16, 20)
	checkLayout[DeviceGroupCommandBufferBeginInfo](t, 24, 8, 0, 8, 16)
	checkLayout[DeviceGroupDeviceCreateInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[DeviceGroupPresentCapabilities](t, 152, 8, 0, 8, 16, 144)
	checkLayout[DeviceGroupPresentInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[DeviceGroupRenderPassBeginInfo](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[DeviceGroupSubmitInfo](t, 64, 8, 0, 8, 16, 24, 32, 40, 48, 56)
	checkLayout[DeviceGroupSwapchainCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[DeviceQueueCreateInfo](t, 40, 8, 0, 8, 16, 20, 24, 32)
	checkLayout[DeviceQueueGlobalPriorityCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[DeviceQueueInfo2](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[DispatchIndirectCommand](t, 12, 4, 0, 4, 8)
	checkLayout[DisplayEventInfo](t, 24, 8, 0, 8, 16)
	checkLayout[DisplayModeCreateInfo](t, 32, 8, 0, 8, 16, 20)
	checkLayout[DisplayModeParameters](t, 12, 4, 0, 8)
	checkLayout[DisplayModeProperties](t, 24, 8, 0, 8)
	checkLayout[DisplayModeProperties2](t, 40, 8, 0, 8, 16)
	checkLayout[DisplayPlaneCapabilities](t, 68, 4, 0, 4, 12, 20, 28, 36, 44, 52, 60)
	checkLayout[DisplayPlaneCapabilities2](t, 88, 8, 0, 8, 16)
	checkLayout[DisplayPlaneInfo2](t, 32, 8, 0, 8, 16, 24)
	checkLayout[DisplayPlaneProperties](t, 16, 8, 0, 8)
	checkLayout[DisplayPlaneProperties2](t, 32, 8, 0, 8, 16)
	checkLayout[DisplayPowerInfo](t, 24, 8, 0, 8, 16)
	checkLayout[DisplayPresentInfo](t, 56, 8, 0, 8, 16, 32, 48)
	checkLayout[DisplayProperties](t, 48, 8, 0, 8, 16, 24, 32, 36, 40)
	checkLayout[DisplayProperties2](t, 64, 8, 0, 8, 16)
	checkLayout[DisplaySurfaceCreateInfo](t, 64, 8, 0, 8, 16, 24, 32, 36, 40, 44, 48, 52)
	checkLayout[DrawIndexedIndirectCommand](t, 20, 4, 0, 4, 8, 12, 16)
	checkLayout[DrawIndirectCommand](t, 16, 4, 0, 4, 8, 12)
	checkLayout[DrawMeshTasksIndirectCommandNV](t, 8, 4, 0, 4)
	checkLayout[DrmFormatModifierProperties](t, 16, 8, 0, 8, 12)
	checkLayout[DrmFormatModifierPropertiesList](t, 32, 8, 0, 8, 16, 24)
	checkLayout[EventCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[ExportFenceCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[ExportMemoryAllocateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[ExportMemoryAllocateInfoNV](t, 24, 8, 0, 8, 16)
	checkLayout[ExportSemaphoreCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[ExtensionProperties](t, 260, 4, 0, 256)
	checkLayout[Extent2D](t, 8, 4, 0, 4)
	checkLayout[Extent3D](t, 12, 4, 0, 4, 8)
	checkLayout[ExternalBufferProperties](t, 32, 8, 0, 8, 16)
	checkLayout[ExternalFenceProperties](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[ExternalImageFormatProperties](t, 32, 8, 0, 8, 16)
	checkLayout[ExternalImageFormatPropertiesNV](t, 48, 8, 0, 32, 36, 40)
	checkLayout[ExternalMemoryBufferCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[ExternalMemoryImageCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[ExternalMemoryImageCreateInfoNV](t, 24, 8, 0, 8, 16)
	checkLayout[ExternalMemoryProperties](t, 12, 4, 0, 4, 8)
	checkLayout[ExternalSemaphoreProperties](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[FenceCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[FenceGetFdInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[FormatProperties](t, 12, 4, 0, 4, 8)
	checkLayout[FormatProperties2](t, 32, 8, 0, 8, 16)
	checkLayout[FramebufferCreateInfo](t, 64, 8, 0, 8, 16, 24, 32, 40, 48, 52, 56)
	checkLayout[GeometryAABBNVX](t, 40, 8, 0, 8, 16, 24, 28, 32)
	checkLayout[GeometryDataNVX](t, 136, 8, 0, 96)
	checkLayout[GeometryNVX](t, 168, 8, 0, 8, 16, 24, 160)
	checkLayout[GeometryTrianglesNVX](t, 96, 8, 0, 8, 16, 24, 32, 40, 48, 56, 64, 72, 76, 80, 88)
	checkLayout[GraphicsPipelineCreateInfo](t, 144, 8, 0, 8, 16, 20, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96, 104, 112, 120, 128, 136)
	checkLayout[HdrMetadata](t, 64, 8, 0, 8, 16, 24, 32, 40, 48, 52, 56, 60)
	checkLayout[ImageBlit](t, 80, 4, 0, 16, 40, 56)
	checkLayout[ImageCopy](t, 68, 4, 0, 16, 28, 44, 56)
	checkLayout[ImageCreateInfo](t, 88, 8, 0, 8, 16, 20, 24, 28, 40, 44, 48, 52, 56, 60, 64, 72, 80)
	checkLayout[ImageDrmFormatModifierExplicitCreateInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[ImageDrmFormatModifierListCreateInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[ImageDrmFormatModifierProperties](t, 24, 8, 0, 8, 16)
	checkLayout[ImageFormatListCreateInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[ImageFormatProperties](t, 32, 8, 0, 12, 16, 20, 24)
	checkLayout[ImageFormatProperties2](t, 48, 8, 0, 8, 16)
	checkLayout[ImageMemoryBarrier](t, 72, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 48)
	checkLayout[ImageMemoryRequirementsInfo2](t, 24, 8, 0, 8, 16)
	checkLayout[ImagePlaneMemoryRequirementsInfo](t, 24, 8, 0, 8, 16)
	checkLayout[ImageResolve](t, 68, 4, 0, 16, 28, 44, 56)
	checkLayout[ImageSparseMemoryRequirementsInfo2](t, 24, 8, 0, 8, 16)
	checkLayout[ImageSubresource](t, 12, 4, 0, 4, 8)
	checkLayout[ImageSubresourceLayers](t, 16, 4, 0, 4, 8, 12)
	checkLayout[ImageSubresourceRange](t, 20, 4, 0, 4, 8, 12, 16)
	checkLayout[ImageSwapchainCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[ImageViewASTCDecodeMode](t, 24, 8, 0, 8, 16)
	checkLayout[ImageViewCreateInfo](t, 80, 8, 0, 8, 16, 24, 32, 36, 40, 56)
	checkLayout[ImageViewUsageCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[ImportFenceFdInfo](t, 40, 8, 0, 8, 16, 24, 28, 32)
	checkLayout[ImportMemoryFdInfo](t, 24, 8, 0, 8, 16, 20)
	checkLayout[ImportMemoryHostPointerInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[ImportSemaphoreFdInfo](t, 40, 8, 0, 8, 16, 24, 28, 32)
	checkLayout[IndirectCommandsLayoutCreateInfoNVX](t, 40, 8, 0, 8, 16, 20, 24, 32)
	checkLayout[IndirectCommandsLayoutTokenNVX](t, 16, 4, 0, 4, 8, 12)
	checkLayout[IndirectCommandsTokenNVX](t, 24, 8, 0, 8, 16)
	checkLayout[InputAttachmentAspectReference](t, 12, 4, 0, 4, 8)
	checkLayout[InstanceCreateInfo](t, 64, 8, 0, 8, 16, 24, 32, 40, 48, 56)
	checkLayout[LayerProperties](t, 520, 4, 0, 256, 260, 264)
	checkLayout[MappedMemoryRange](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[MemoryAllocateFlagsInfo](t, 24, 8, 0, 8, 16, 20)
	checkLayout[MemoryAllocateInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[MemoryBarrier](t, 24, 8, 0, 8, 16, 20)
	checkLayout[MemoryDedicatedAllocateInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[MemoryDedicatedRequirements](t, 24, 8, 0, 8, 16, 20)
	checkLayout[MemoryFdProperties](t, 24, 8, 0, 8, 16)
	checkLayout[MemoryGetFdInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[MemoryHeap](t, 16, 8, 0, 8)
	checkLayout[MemoryHostPointerProperties](t, 24, 8, 0, 8, 16)
	checkLayout[MemoryRequirements](t, 24, 8, 0, 8, 16)
	checkLayout[MemoryRequirements2](t, 40, 8, 0, 8, 16)
	checkLayout[MemoryType](t, 8, 4, 0, 4)
	checkLayout[MultisampleProperties](t, 24, 8, 0, 8, 16)
	checkLayout[ObjectTableCreateInfoNVX](t, 72, 8, 0, 8, 16, 24, 32, 40, 48, 52, 56, 60, 64)
	checkLayout[ObjectTableDescriptorSetEntryNVX](t, 24, 8, 0, 4, 8, 16)
	checkLayout[ObjectTableEntryNVX](t, 8, 4, 0, 4)
	checkLayout[ObjectTableIndexBufferEntryNVX](t, 24, 8, 0, 4, 8, 16)
	checkLayout[ObjectTablePipelineEntryNVX](t, 16, 8, 0, 4, 8)
	checkLayout[ObjectTablePushConstantEntryNVX](t, 24, 8, 0, 4, 8, 16)
	checkLayout[ObjectTableVertexBufferEntryNVX](t, 16, 8, 0, 4, 8)
	checkLayout[Offset2D](t, 8, 4, 0, 4)
	checkLayout[Offset3D](t, 12, 4, 0, 4, 8)
	checkLayout[PastPresentationTimingGOOGLE](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[PhysicalDevice16BitStorageFeatures](t, 32, 8, 0, 8, 16, 20, 24, 28)
	checkLayout[PhysicalDevice8BitStorageFeatures](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PhysicalDeviceASTCDecodeFeatures](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceBlendOperationAdvancedFeatures](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceBlendOperationAdvancedProperties](t, 40, 8, 0, 8, 16, 20, 24, 28, 32, 36)
	checkLayout[PhysicalDeviceComputeShaderDerivativesFeaturesNV](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDeviceConditionalRenderingFeatures](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDeviceConservativeRasterizationProperties](t, 56, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 44, 48)
	checkLayout[PhysicalDeviceCornerSampledImageFeaturesNV](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceDescriptorIndexingFeatures](t, 96, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 60, 64, 68, 72, 76, 80, 84, 88, 92)
	checkLayout[PhysicalDeviceDescriptorIndexingProperties](t, 112, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 60, 64, 68, 72, 76, 80, 84, 88, 92, 96, 100, 104)
	checkLayout[PhysicalDeviceDiscardRectangleProperties](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceDriverProperties](t, 536, 8, 0, 8, 16, 20, 276, 532)
	checkLayout[PhysicalDeviceExclusiveScissorFeaturesNV](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceExternalBufferInfo](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PhysicalDeviceExternalFenceInfo](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceExternalImageFormatInfo](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceExternalMemoryHostProperties](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceExternalSemaphoreInfo](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceFeatures](t, 220, 4, 0, 4, 8, 12, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 60, 64, 68, 72, 76, 80, 84, 88, 92, 96, 100, 104, 108, 112, 116, 120, 124, 128, 132, 136, 140, 144, 148, 152, 156, 160, 164, 168, 172, 176, 180, 184, 188, 192, 196, 200, 204, 208, 212, 216)
	checkLayout[PhysicalDeviceFeatures2](t, 240, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceFragmentShaderBarycentricFeaturesNV](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceGroupProperties](t, 288, 8, 0, 8, 16, 24, 280)
	checkLayout[PhysicalDeviceIDProperties](t, 64, 8, 0, 8, 16, 32, 48, 56, 60)
	checkLayout[PhysicalDeviceImageDrmFormatModifierInfo](t, 40, 8, 0, 8, 16, 24, 28, 32)
	checkLayout[PhysicalDeviceImageFormatInfo2](t, 40, 8, 0, 8, 16, 20, 24, 28, 32)
	checkLayout[PhysicalDeviceInlineUniformBlockFeatures](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDeviceInlineUniformBlockProperties](t, 40, 8, 0, 8, 16, 20, 24, 28, 32)
	checkLayout[PhysicalDeviceLimits](t, 504, 8, 0, 4, 8, 12, 16, 20, 24, 28, 32, 36, 40, 48, 56, 64, 68, 72, 76, 80, 84, 88, 92, 96, 100, 104, 108, 112, 116, 120, 124, 128, 132, 136, 140, 144, 148, 152, 156, 160, 164, 168, 172, 176, 180, 184, 188, 192, 196, 200, 204, 208, 212, 216, 220, 232, 236, 248, 252, 256, 260, 264, 268, 272, 276, 280, 288, 296, 304, 312, 320, 328, 336, 340, 344, 348, 352, 356, 360, 364, 368, 372, 376, 380, 384, 388, 392, 396, 400, 404, 408, 412, 416, 420, 424, 428, 432, 436, 440, 444, 452, 460, 464, 468, 472, 480, 488, 496)
	checkLayout[PhysicalDeviceMaintenance3Properties](t, 32, 8, 0, 8, 16, 24)
	checkLayout[PhysicalDeviceMemoryProperties](t, 520, 8, 0, 4, 260, 264)
	checkLayout[PhysicalDeviceMemoryProperties2](t, 536, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceMeshShaderFeaturesNV](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDeviceMeshShaderPropertiesNV](t, 88, 8, 0, 8, 16, 20, 24, 36, 40, 44, 48, 60, 64, 68, 72, 76, 80)
	checkLayout[PhysicalDeviceMultiviewFeatures](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PhysicalDeviceMultiviewPerViewAttributesPropertiesNVX](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceMultiviewProperties](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDevicePCIBusInfoProperties](t, 24, 8, 0, 8, 16, 18, 19, 20)
	checkLayout[PhysicalDevicePointClippingProperties](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceProperties](t, 824, 8, 0, 4, 8, 12, 16, 20, 276, 296, 800)
	checkLayout[PhysicalDeviceProperties2](t, 840, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceProtectedMemoryFeatures](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceProtectedMemoryProperties](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDevicePushDescriptorProperties](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceRaytracingPropertiesNVX](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PhysicalDeviceRepresentativeFragmentTestFeaturesNV](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceSampleLocationsProperties](t, 48, 8, 0, 8, 16, 20, 28, 36, 40)
	checkLayout[PhysicalDeviceSamplerFilterMinmaxProperties](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDeviceSamplerYcbcrConversionFeatures](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceShaderAtomicInt64Features](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDeviceShaderCorePropertiesAMD](t, 72, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 60, 64, 68)
	checkLayout[PhysicalDeviceShaderDrawParameterFeatures](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceShaderImageFootprintFeaturesNV](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceShadingRateImageFeaturesNV](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDeviceShadingRateImagePropertiesNV](t, 32, 8, 0, 8, 16, 24, 28)
	checkLayout[PhysicalDeviceSparseImageFormatInfo2](t, 40, 8, 0, 8, 16, 20, 24, 28, 32)
	checkLayout[PhysicalDeviceSparseProperties](t, 20, 4, 0, 4, 8, 12, 16)
	checkLayout[PhysicalDeviceSubgroupProperties](t, 32, 8, 0, 8, 16, 20, 24, 28)
	checkLayout[PhysicalDeviceSurfaceInfo2](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceTransformFeedbackFeatures](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDeviceTransformFeedbackProperties](t, 64, 8, 0, 8, 16, 20, 24, 32, 36, 40, 44, 48, 52, 56)
	checkLayout[PhysicalDeviceVariablePointerFeatures](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDeviceVertexAttributeDivisorFeatures](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PhysicalDeviceVertexAttributeDivisorProperties](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceVulkanMemoryModelFeatures](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PipelineCacheCreateInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[PipelineColorBlendAdvancedStateCreateInfo](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PipelineColorBlendAttachmentState](t, 32, 4, 0, 4, 8, 12, 16, 20, 24, 28)
	checkLayout[PipelineColorBlendStateCreateInfo](t, 56, 8, 0, 8, 16, 20, 24, 28, 32, 40)
	checkLayout[PipelineCoverageModulationStateCreateInfoNV](t, 40, 8, 0, 8, 16, 20, 24, 28, 32)
	checkLayout[PipelineCoverageToColorStateCreateInfoNV](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PipelineDepthStencilStateCreateInfo](t, 104, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 68, 96, 100)
	checkLayout[PipelineDiscardRectangleStateCreateInfo](t, 40, 8, 0, 8, 16, 20, 24, 32)
	checkLayout[PipelineDynamicStateCreateInfo](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PipelineInputAssemblyStateCreateInfo](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PipelineLayoutCreateInfo](t, 48, 8, 0, 8, 16, 20, 24, 32, 40)
	checkLayout[PipelineMultisampleStateCreateInfo](t, 48, 8, 0, 8, 16, 20, 24, 28, 32, 40, 44)
	checkLayout[PipelineRasterizationConservativeStateCreateInfo](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PipelineRasterizationStateCreateInfo](t, 64, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56)
	checkLayout[PipelineRasterizationStateRasterizationOrderAMD](t, 24, 8, 0, 8, 16)
	checkLayout[PipelineRasterizationStateStreamCreateInfo](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PipelineRepresentativeFragmentTestStateCreateInfoNV](t, 24, 8, 0, 8, 16)
	checkLayout[PipelineSampleLocationsStateCreateInfo](t, 64, 8, 0, 8, 16, 24)
	checkLayout[PipelineShaderStageCreateInfo](t, 48, 8, 0, 8, 16, 20, 24, 32, 40)
	checkLayout[PipelineTessellationDomainOriginStateCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[PipelineTessellationStateCreateInfo](t, 24, 8, 0, 8, 16, 20)
	checkLayout[PipelineVertexInputDivisorStateCreateInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[PipelineVertexInputStateCreateInfo](t, 48, 8, 0, 8, 16, 20, 24, 32, 40)
	checkLayout[PipelineViewportCoarseSampleOrderStateCreateInfoNV](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PipelineViewportExclusiveScissorStateCreateInfoNV](t, 32, 8, 0, 8, 16, 24)
	checkLayout[PipelineViewportShadingRateImageStateCreateInfoNV](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PipelineViewportStateCreateInfo](t, 48, 8, 0, 8, 16, 20, 24, 32, 40)
	checkLayout[PipelineViewportSwizzleStateCreateInfoNV](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PipelineViewportWScalingStateCreateInfoNV](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PresentInfo](t, 64, 8, 0, 8, 16, 24, 32, 40, 48, 56)
	checkLayout[PresentRegion](t, 16, 8, 0, 8)
	checkLayout[PresentRegions](t, 32, 8, 0, 8, 16, 24)
	checkLayout[PresentTimeGOOGLE](t, 16, 8, 0, 8)
	checkLayout[PresentTimesInfoGOOGLE](t, 32, 8, 0, 8, 16, 24)
	checkLayout[ProtectedSubmitInfo](t, 24, 8, 0, 8, 16)
	checkLayout[PushConstantRange](t, 12, 4, 0, 4, 8)
	checkLayout[QueryPoolCreateInfo](t, 32, 8, 0, 8, 16, 20, 24, 28)
	checkLayout[QueueFamilyCheckpointPropertiesNV](t, 24, 8, 0, 8, 16)
	checkLayout[QueueFamilyProperties](t, 24, 4, 0, 4, 8, 12)
	checkLayout[QueueFamilyProperties2](t, 40, 8, 0, 8, 16)
	checkLayout[RaytracingPipelineCreateInfoNVX](t, 72, 8, 0, 8, 16, 20, 24, 32, 40, 48, 56, 64)
	checkLayout[Rect2D](t, 16, 4, 0, 8)
	checkLayout[RectLayer](t, 20, 4, 0, 8, 16)
	checkLayout[RefreshCycleDurationGOOGLE](t, 8, 8, 0)
	checkLayout[RenderPassBeginInfo](t, 64, 8, 0, 8, 16, 24, 32, 48, 56)
	checkLayout[RenderPassCreateInfo](t, 64, 8, 0, 8, 16, 20, 24, 32, 40, 48, 56)
	checkLayout[RenderPassCreateInfo2](t, 80, 8, 0, 8, 16, 20, 24, 32, 40, 48, 56, 64, 72)
	checkLayout[RenderPassInputAttachmentAspectCreateInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[RenderPassMultiviewCreateInfo](t, 64, 8, 0, 8, 16, 24, 32, 40, 48, 56)
	checkLayout[RenderPassSampleLocationsBeginInfo](t, 48, 8, 0, 8, 16, 24, 32, 40)
	checkLayout[SampleLocation](t, 8, 4, 0, 4)
	checkLayout[SampleLocationsInfo](t, 40, 8, 0, 8, 16, 20, 28, 32)
	checkLayout[SamplerCreateInfo](t, 80, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 60, 64, 68, 72, 76)
	checkLayout[SamplerReductionModeCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[SamplerYcbcrConversionCreateInfo](t, 64, 8, 0, 8, 16, 20, 24, 28, 44, 48, 52, 56)
	checkLayout[SamplerYcbcrConversionImageFormatProperties](t, 24, 8, 0, 8, 16)
	checkLayout[SamplerYcbcrConversionInfo](t, 24, 8, 0, 8, 16)
	checkLayout[SemaphoreCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[SemaphoreGetFdInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[ShaderModuleCreateInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[ShaderModuleValidationCacheCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[ShaderResourceUsageAMD](t, 32, 8, 0, 4, 8, 16, 24)
	checkLayout[ShaderStatisticsInfoAMD](t, 72, 8, 0, 8, 40, 44, 48, 52, 56)
	checkLayout[ShadingRatePaletteNV](t, 16, 8, 0, 8)
	checkLayout[SharedPresentSurfaceCapabilities](t, 24, 8, 0, 8, 16)
	checkLayout[SparseBufferMemoryBindInfo](t, 24, 8, 0, 8, 16)
	checkLayout[SparseImageFormatProperties](t, 20, 4, 0, 4, 16)
	checkLayout[SparseImageFormatProperties2](t, 40, 8, 0, 8, 16)
	checkLayout[SparseImageMemoryBind](t, 64, 8, 0, 12, 24, 40, 48, 56)
	checkLayout[SparseImageMemoryBindInfo](t, 24, 8, 0, 8, 16)
	checkLayout[SparseImageMemoryRequirements](t, 48, 8, 0, 20, 24, 32, 40)
	checkLayout[SparseImageMemoryRequirements2](t, 64, 8, 0, 8, 16)
	checkLayout[SparseImageOpaqueMemoryBindInfo](t, 24, 8, 0, 8, 16)
	checkLayout[SparseMemoryBind](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[SpecializationInfo](t, 32, 8, 0, 8, 16, 24)
	checkLayout[SpecializationMapEntry](t, 16, 8, 0, 4, 8)
	checkLayout[StencilOpState](t, 28, 4, 0, 4, 8, 12, 16, 20, 24)
	checkLayout[SubmitInfo](t, 72, 8, 0, 8, 16, 24, 32, 40, 48, 56, 64)
	checkLayout[SubpassBeginInfo](t, 24, 8, 0, 8, 16)
	checkLayout[SubpassDependency](t, 28, 4, 0, 4, 8, 12, 16, 20, 24)
	checkLayout[SubpassDependency2](t, 48, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 44)
	checkLayout[SubpassDescription](t, 72, 8, 0, 4, 8, 16, 24, 32, 40, 48, 56, 64)
	checkLayout[SubpassDescription2](t, 88, 8, 0, 8, 16, 20, 24, 28, 32, 40, 48, 56, 64, 72, 80)
	checkLayout[SubpassEndInfo](t, 16, 8, 0, 8)
	checkLayout[SubpassSampleLocations](t, 48, 8, 0, 8)
	checkLayout[SubresourceLayout](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[SurfaceCapabilities](t, 52, 4, 0, 4, 8, 16, 24, 32, 36, 40, 44, 48)
	checkLayout[SurfaceCapabilities2](t, 72, 8, 0, 8, 16)
	checkLayout[SurfaceFormat](t, 8, 4, 0, 4)
	checkLayout[SurfaceFormat2](t, 24, 8, 0, 8, 16)
	checkLayout[SwapchainCounterCreateInfo](t, 24, 8, 0, 8, 16)
	checkLayout[SwapchainCreateInfo](t, 104, 8, 0, 8, 16, 24, 32, 36, 40, 44, 52, 56, 60, 64, 72, 80, 84, 88, 92, 96)
	checkLayout[TextureLODGatherFormatPropertiesAMD](t, 24, 8, 0, 8, 16)
	checkLayout[ValidationCacheCreateInfo](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[ValidationFlags](t, 32, 8, 0, 8, 16, 24)
	checkLayout[VertexInputAttributeDescription](t, 16, 4, 0, 4, 8, 12)
	checkLayout[VertexInputBindingDescription](t, 12, 4, 0, 4, 8)
	checkLayout[VertexInputBindingDivisorDescription](t, 8, 4, 0, 4)
	checkLayout[Viewport](t, 24, 4, 0, 4, 8, 12, 16, 20)
	checkLayout[ViewportSwizzleNV](t, 16, 4, 0, 4, 8, 12)
	checkLayout[ViewportWScalingNV](t, 8, 4, 0, 4)
	checkLayout[WriteDescriptorSet](t, 64, 8, 0, 8, 16, 24, 28, 32, 36, 40, 48, 56)
	checkLayout[WriteDescriptorSetInlineUniformBlock](t, 32, 8, 0, 8, 16, 24)
	checkLayout[XYColor](t, 8, 4, 0, 4)
	checkLayout[AllocationCallbacks](t, 48, 8, 0, 8, 16, 24, 32, 40)
	checkLayout[nativeDebugInfo](t, 40, 8, 0, 8, 16, 24, 32)
	if unsafe.Sizeof(AccelerationStructureNVX(nil)) != 8 {
		t.Error("AccelerationStructureNVX handle width")
	}
	if unsafe.Sizeof(Buffer(nil)) != 8 {
		t.Error("Buffer handle width")
	}
	if unsafe.Sizeof(BufferView(nil)) != 8 {
		t.Error("BufferView handle width")
	}
	if unsafe.Sizeof(CommandBuffer(nil)) != 8 {
		t.Error("CommandBuffer handle width")
	}
	if unsafe.Sizeof(CommandPool(nil)) != 8 {
		t.Error("CommandPool handle width")
	}
	if unsafe.Sizeof(DebugReportCallback(nil)) != 8 {
		t.Error("DebugReportCallback handle width")
	}
	if unsafe.Sizeof(DescriptorPool(nil)) != 8 {
		t.Error("DescriptorPool handle width")
	}
	if unsafe.Sizeof(DescriptorSet(nil)) != 8 {
		t.Error("DescriptorSet handle width")
	}
	if unsafe.Sizeof(DescriptorSetLayout(nil)) != 8 {
		t.Error("DescriptorSetLayout handle width")
	}
	if unsafe.Sizeof(DescriptorUpdateTemplate(nil)) != 8 {
		t.Error("DescriptorUpdateTemplate handle width")
	}
	if unsafe.Sizeof(Device(nil)) != 8 {
		t.Error("Device handle width")
	}
	if unsafe.Sizeof(DeviceMemory(nil)) != 8 {
		t.Error("DeviceMemory handle width")
	}
	if unsafe.Sizeof(Display(nil)) != 8 {
		t.Error("Display handle width")
	}
	if unsafe.Sizeof(DisplayMode(nil)) != 8 {
		t.Error("DisplayMode handle width")
	}
	if unsafe.Sizeof(Event(nil)) != 8 {
		t.Error("Event handle width")
	}
	if unsafe.Sizeof(Fence(nil)) != 8 {
		t.Error("Fence handle width")
	}
	if unsafe.Sizeof(Framebuffer(nil)) != 8 {
		t.Error("Framebuffer handle width")
	}
	if unsafe.Sizeof(Image(nil)) != 8 {
		t.Error("Image handle width")
	}
	if unsafe.Sizeof(ImageView(nil)) != 8 {
		t.Error("ImageView handle width")
	}
	if unsafe.Sizeof(Instance(nil)) != 8 {
		t.Error("Instance handle width")
	}
	if unsafe.Sizeof(PhysicalDevice(nil)) != 8 {
		t.Error("PhysicalDevice handle width")
	}
	if unsafe.Sizeof(Pipeline(nil)) != 8 {
		t.Error("Pipeline handle width")
	}
	if unsafe.Sizeof(PipelineCache(nil)) != 8 {
		t.Error("PipelineCache handle width")
	}
	if unsafe.Sizeof(PipelineLayout(nil)) != 8 {
		t.Error("PipelineLayout handle width")
	}
	if unsafe.Sizeof(QueryPool(nil)) != 8 {
		t.Error("QueryPool handle width")
	}
	if unsafe.Sizeof(Queue(nil)) != 8 {
		t.Error("Queue handle width")
	}
	if unsafe.Sizeof(RenderPass(nil)) != 8 {
		t.Error("RenderPass handle width")
	}
	if unsafe.Sizeof(Sampler(nil)) != 8 {
		t.Error("Sampler handle width")
	}
	if unsafe.Sizeof(SamplerYcbcrConversion(nil)) != 8 {
		t.Error("SamplerYcbcrConversion handle width")
	}
	if unsafe.Sizeof(Semaphore(nil)) != 8 {
		t.Error("Semaphore handle width")
	}
	if unsafe.Sizeof(ShaderModule(nil)) != 8 {
		t.Error("ShaderModule handle width")
	}
	if unsafe.Sizeof(Surface(nil)) != 8 {
		t.Error("Surface handle width")
	}
	if unsafe.Sizeof(Swapchain(nil)) != 8 {
		t.Error("Swapchain handle width")
	}
	if unsafe.Sizeof(ValidationCache(nil)) != 8 {
		t.Error("ValidationCache handle width")
	}
	if vk.Success != 0 {
		t.Error("Success value")
	}
	if vk.StructureTypeApplicationInfo != 0 {
		t.Error("StructureTypeApplicationInfo value")
	}
	if vk.StructureTypeInstanceCreateInfo != 1 {
		t.Error("StructureTypeInstanceCreateInfo value")
	}
	if vk.FormatR8g8b8a8Unorm != 37 {
		t.Error("FormatR8g8b8a8Unorm value")
	}
	if vk.FormatB8g8r8a8Srgb != 50 {
		t.Error("FormatB8g8r8a8Srgb value")
	}
	if vk.ImageUsageColorAttachmentBit != 16 {
		t.Error("ImageUsageColorAttachmentBit value")
	}
	if vk.ImageUsageTransferDstBit != 2 {
		t.Error("ImageUsageTransferDstBit value")
	}
	if vk.MemoryPropertyDeviceLocalBit != 1 {
		t.Error("MemoryPropertyDeviceLocalBit value")
	}
	if vk.MemoryPropertyHostVisibleBit != 2 {
		t.Error("MemoryPropertyHostVisibleBit value")
	}
	if vk.QueueGraphicsBit != 1 {
		t.Error("QueueGraphicsBit value")
	}
	if vk.QueueComputeBit != 2 {
		t.Error("QueueComputeBit value")
	}
	if vk.True != 1 {
		t.Error("True value")
	}
	if vk.False != 0 {
		t.Error("False value")
	}
	if vk.ShaderStageVertexBit != 1 {
		t.Error("ShaderStageVertexBit value")
	}
	if vk.ShaderStageFragmentBit != 16 {
		t.Error("ShaderStageFragmentBit value")
	}
	if vk.ShaderStageComputeBit != 32 {
		t.Error("ShaderStageComputeBit value")
	}
	if vk.MaxPhysicalDeviceNameSize != 256 {
		t.Error("MaxPhysicalDeviceNameSize value")
	}
	if vk.MaxExtensionNameSize != 256 {
		t.Error("MaxExtensionNameSize value")
	}
	if vk.MaxMemoryHeaps != 16 {
		t.Error("MaxMemoryHeaps value")
	}
	if vk.MaxMemoryTypes != 32 {
		t.Error("MaxMemoryTypes value")
	}
	if vk.QueueFamilyIgnored != 4294967295 {
		t.Error("QueueFamilyIgnored value")
	}
	if vk.PipelineStageTopOfPipeBit != 1 {
		t.Error("PipelineStageTopOfPipeBit value")
	}
	if vk.PipelineStageBottomOfPipeBit != 8192 {
		t.Error("PipelineStageBottomOfPipeBit value")
	}
	if vk.DescriptorTypeUniformBuffer != 6 {
		t.Error("DescriptorTypeUniformBuffer value")
	}
	if vk.IndexTypeUint16 != 0 {
		t.Error("IndexTypeUint16 value")
	}
	if vk.IndexTypeUint32 != 1 {
		t.Error("IndexTypeUint32 value")
	}
	if vk.PresentModeFifo != 2 {
		t.Error("PresentModeFifo value")
	}
	if vk.ColorSpaceSrgbNonlinear != 0 {
		t.Error("ColorSpaceSrgbNonlinear value")
	}
	if vk.CompositeAlphaOpaqueBit != 1 {
		t.Error("CompositeAlphaOpaqueBit value")
	}
	if vk.SurfaceTransformIdentityBit != 1 {
		t.Error("SurfaceTransformIdentityBit value")
	}
	if vk.ImageLayoutGeneral != 1 {
		t.Error("ImageLayoutGeneral value")
	}
	if vk.ImageLayoutPresentSrc != 1000001002 {
		t.Error("ImageLayoutPresentSrc value")
	}
	if vk.SharingModeExclusive != 0 {
		t.Error("SharingModeExclusive value")
	}
	if vk.AttachmentLoadOpClear != 1 {
		t.Error("AttachmentLoadOpClear value")
	}
	if vk.BlendOpAdd != 0 {
		t.Error("BlendOpAdd value")
	}
	if vk.CompareOpNever != 0 {
		t.Error("CompareOpNever value")
	}
	if vk.ImageAspectColorBit != 1 {
		t.Error("ImageAspectColorBit value")
	}
	if vk.BufferUsageVertexBufferBit != 128 {
		t.Error("BufferUsageVertexBufferBit value")
	}
	if vk.BufferUsageIndexBufferBit != 64 {
		t.Error("BufferUsageIndexBufferBit value")
	}
	if vk.AccessShaderReadBit != 32 {
		t.Error("AccessShaderReadBit value")
	}
	if vk.AccessColorAttachmentWriteBit != 256 {
		t.Error("AccessColorAttachmentWriteBit value")
	}
}
