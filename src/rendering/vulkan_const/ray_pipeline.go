package vulkan_const

// VK_KHR_ray_tracing_pipeline
const (
	KhrRayTracingPipelineExtensionName = "VK_KHR_ray_tracing_pipeline"

	StructureTypePhysicalDeviceRayTracingPipelineFeaturesKHR   StructureType     = 1000347000
	StructureTypePhysicalDeviceRayTracingPipelinePropertiesKHR StructureType     = 1000347001
	StructureTypeRayTracingPipelineCreateInfoKHR               StructureType     = 1000150015
	StructureTypeRayTracingShaderGroupCreateInfoKHR            StructureType     = 1000150016
	PipelineBindPointRayTracingKHR                             PipelineBindPoint = 1000165000
	PipelineStageRayTracingShaderBitKHR                                          = 0x00200000
	BufferUsageShaderBindingTableBitKHR                                          = 0x00000400
	ShaderStageRaygenBitKHR                                                      = 0x00000100
	ShaderStageAnyHitBitKHR                                                      = 0x00000200
	ShaderStageClosestHitBitKHR                                                  = 0x00000400
	ShaderStageMissBitKHR                                                        = 0x00000800
	RayTracingShaderGroupTypeGeneralKHR                                          = 0
	RayTracingShaderGroupTypeTrianglesHitGroupKHR                                = 1
	ShaderUnusedKHR                                                              = 0xffffffff
)
