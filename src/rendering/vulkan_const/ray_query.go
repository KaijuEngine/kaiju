package vulkan_const

// Vulkan 1.2 core, VK_KHR_acceleration_structure and VK_KHR_ray_query.
const (
	ApiVersion12                           = 1<<22 | 2<<12
	KhrRayQueryExtensionName               = "VK_KHR_ray_query"
	KhrAccelerationStructureExtensionName  = "VK_KHR_acceleration_structure"
	KhrDeferredHostOperationsExtensionName = "VK_KHR_deferred_host_operations"

	StructureTypePhysicalDeviceBufferDeviceAddressFeatures        StructureType  = 1000257000
	StructureTypeBufferDeviceAddressInfo                          StructureType  = 1000244001
	StructureTypeWriteDescriptorSetAccelerationStructureKHR       StructureType  = 1000150007
	StructureTypeAccelerationStructureBuildGeometryInfoKHR        StructureType  = 1000150000
	StructureTypeAccelerationStructureDeviceAddressInfoKHR        StructureType  = 1000150002
	StructureTypeAccelerationStructureGeometryInstancesDataKHR    StructureType  = 1000150004
	StructureTypeAccelerationStructureGeometryTrianglesDataKHR    StructureType  = 1000150005
	StructureTypeAccelerationStructureGeometryKHR                 StructureType  = 1000150006
	StructureTypeCopyAccelerationStructureInfoKHR                 StructureType  = 1000150010
	StructureTypePhysicalDeviceAccelerationStructureFeaturesKHR   StructureType  = 1000150013
	StructureTypePhysicalDeviceAccelerationStructurePropertiesKHR StructureType  = 1000150014
	StructureTypeAccelerationStructureCreateInfoKHR               StructureType  = 1000150017
	StructureTypeAccelerationStructureBuildSizesInfoKHR           StructureType  = 1000150020
	StructureTypePhysicalDeviceRayQueryFeaturesKHR                StructureType  = 1000348013
	DescriptorTypeAccelerationStructureKHR                        DescriptorType = 1000150000
	QueryTypeAccelerationStructureCompactedSizeKHR                QueryType      = 1000150000

	AccessAccelerationStructureReadBitKHR                    = 0x00200000
	AccessAccelerationStructureWriteBitKHR                   = 0x00400000
	PipelineStageAccelerationStructureBuildBitKHR            = 0x02000000
	BufferUsageShaderDeviceAddressBit                        = 0x00020000
	BufferUsageAccelerationStructureBuildInputReadOnlyBitKHR = 0x00080000
	BufferUsageAccelerationStructureStorageBitKHR            = 0x00100000
	MemoryAllocateDeviceAddressBit                           = 0x00000002
	FormatFeatureAccelerationStructureVertexBufferBitKHR     = 0x20000000

	BuildAccelerationStructureAllowUpdateBitKHR     = 1
	BuildAccelerationStructureAllowCompactionBitKHR = 2
	CopyAccelerationStructureModeCompactKHR         = 1
	BuildAccelerationStructurePreferFastTraceBitKHR = 4
	BuildAccelerationStructurePreferFastBuildBitKHR = 8
	GeometryInstanceTriangleFacingCullDisableBitKHR = 1
	GeometryInstanceForceOpaqueBitKHR               = 4
	GeometryOpaqueBitKHR                            = 1
	GeometryTypeTrianglesKHR                        = 0
	GeometryTypeInstancesKHR                        = 2
	AccelerationStructureTypeTopLevelKHR            = 0
	AccelerationStructureTypeBottomLevelKHR         = 1
	AccelerationStructureBuildTypeDeviceKHR         = 1
	BuildAccelerationStructureModeBuildKHR          = 0
	BuildAccelerationStructureModeUpdateKHR         = 1
)
