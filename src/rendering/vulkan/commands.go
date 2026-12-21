package vulkan

const (
	vkCreateInstance = iota
	vkDestroyInstance
	vkEnumeratePhysicalDevices
	vkGetPhysicalDeviceFeatures
	vkGetPhysicalDeviceFormatProperties
	vkGetPhysicalDeviceImageFormatProperties
	vkGetPhysicalDeviceProperties
	vkGetPhysicalDeviceProperties2
	vkGetPhysicalDeviceQueueFamilyProperties
	vkGetPhysicalDeviceMemoryProperties
	vkCreateDevice
	vkDestroyDevice
	vkEnumerateInstanceExtensionProperties
	vkEnumerateDeviceExtensionProperties
	vkEnumerateInstanceLayerProperties
	vkEnumerateDeviceLayerProperties
	vkGetDeviceQueue
	vkQueueSubmit
	vkQueueWaitIdle
	vkDeviceWaitIdle
	vkAllocateMemory
	vkFreeMemory
	vkMapMemory
	vkUnmapMemory
	vkFlushMappedMemoryRanges
	vkInvalidateMappedMemoryRanges
	vkGetDeviceMemoryCommitment
	vkBindBufferMemory
	vkBindImageMemory
	vkGetBufferMemoryRequirements
	vkGetImageMemoryRequirements
	vkGetImageSparseMemoryRequirements
	vkGetPhysicalDeviceSparseImageFormatProperties
	vkQueueBindSparse
	vkCreateFence
	vkDestroyFence
	vkResetFences
	vkGetFenceStatus
	vkWaitForFences
	vkCreateSemaphore
	vkDestroySemaphore
	vkCreateEvent
	vkDestroyEvent
	vkGetEventStatus
	vkSetEvent
	vkResetEvent
	vkCreateQueryPool
	vkDestroyQueryPool
	vkGetQueryPoolResults
	vkCreateBuffer
	vkDestroyBuffer
	vkCreateBufferView
	vkDestroyBufferView
	vkCreateImage
	vkDestroyImage
	vkGetImageSubresourceLayout
	vkCreateImageView
	vkDestroyImageView
	vkCreateShaderModule
	vkDestroyShaderModule
	vkCreatePipelineCache
	vkDestroyPipelineCache
	vkGetPipelineCacheData
	vkMergePipelineCaches
	vkCreateGraphicsPipelines
	vkCreateComputePipelines
	vkDestroyPipeline
	vkCreatePipelineLayout
	vkDestroyPipelineLayout
	vkCreateSampler
	vkDestroySampler
	vkCreateDescriptorSetLayout
	vkDestroyDescriptorSetLayout
	vkCreateDescriptorPool
	vkDestroyDescriptorPool
	vkResetDescriptorPool
	vkAllocateDescriptorSets
	vkFreeDescriptorSets
	vkUpdateDescriptorSets
	vkCreateFramebuffer
	vkDestroyFramebuffer
	vkCreateRenderPass
	vkDestroyRenderPass
	vkGetRenderAreaGranularity
	vkCreateCommandPool
	vkDestroyCommandPool
	vkResetCommandPool
	vkAllocateCommandBuffers
	vkFreeCommandBuffers
	vkBeginCommandBuffer
	vkEndCommandBuffer
	vkResetCommandBuffer
	vkCmdBindPipeline
	vkCmdSetViewport
	vkCmdSetScissor
	vkCmdSetLineWidth
	vkCmdSetDepthBias
	vkCmdSetBlendConstants
	vkCmdSetDepthBounds
	vkCmdSetStencilCompareMask
	vkCmdSetStencilWriteMask
	vkCmdSetStencilReference
	vkCmdBindDescriptorSets
	vkCmdBindIndexBuffer
	vkCmdBindVertexBuffers
	vkCmdDraw
	vkCmdDrawIndexed
	vkCmdDrawIndirect
	vkCmdDrawIndexedIndirect
	vkCmdDrawIndexedIndirectCountKHR
	vkCmdDispatch
	vkCmdDispatchIndirect
	vkCmdCopyBuffer
	vkCmdCopyImage
	vkCmdBlitImage
	vkCmdCopyBufferToImage
	vkCmdCopyImageToBuffer
	vkCmdUpdateBuffer
	vkCmdFillBuffer
	vkCmdClearColorImage
	vkCmdClearDepthStencilImage
	vkCmdClearAttachments
	vkCmdResolveImage
	vkCmdSetEvent
	vkCmdResetEvent
	vkCmdWaitEvents
	vkCmdPipelineBarrier
	vkCmdBeginQuery
	vkCmdEndQuery
	vkCmdResetQueryPool
	vkCmdWriteTimestamp
	vkCmdCopyQueryPoolResults
	vkCmdPushConstants
	vkCmdBeginRenderPass
	vkCmdNextSubpass
	vkCmdEndRenderPass
	vkCmdExecuteCommands
	vkDestroySurfaceKHR
	vkGetPhysicalDeviceSurfaceSupportKHR
	vkGetPhysicalDeviceSurfaceCapabilitiesKHR
	vkGetPhysicalDeviceSurfaceFormatsKHR
	vkGetPhysicalDeviceSurfacePresentModesKHR
	vkCreateSwapchainKHR
	vkDestroySwapchainKHR
	vkGetSwapchainImagesKHR
	vkAcquireNextImageKHR
	vkQueuePresentKHR
	vkGetPhysicalDeviceDisplayPropertiesKHR
	vkGetPhysicalDeviceDisplayPlanePropertiesKHR
	vkGetDisplayPlaneSupportedDisplaysKHR
	vkGetDisplayModePropertiesKHR
	vkCreateDisplayModeKHR
	vkGetDisplayPlaneCapabilitiesKHR
	vkCreateDisplayPlaneSurfaceKHR
	vkCreateSharedSwapchainsKHR
	vkCreateDebugReportCallbackEXT
	vkDestroyDebugReportCallbackEXT
	vkDebugReportMessageEXT
	vkGetRefreshCycleDurationGOOGLE
	vkGetPastPresentationTimingGOOGLE
	vkCreateWin32SurfaceKHR
	vkCreateXlibSurfaceKHR
	vkCreateWaylandSurfaceKHR
	vkGetPhysicalDeviceWaylandPresentationSupportKHR
	vkCreateAndroidSurfaceKHR
	vkCreateMacOSSurfaceMVK
	vkCreateIOSSurfaceMVK
	vkCreateMetalSurfaceEXT
	vkActivateMoltenVKLicenseMVK
	vkActivateMoltenVKLicensesMVK
	vkGetMoltenVKDeviceConfigurationMVK
	vkSetMoltenVKDeviceConfigurationMVK
	vkGetPhysicalDeviceMetalFeaturesMVK
	vkGetSwapchainPerformanceMVK
	vkGetPhysicalDeviceFeatures2
	vkGetBufferDeviceAddress
	vkCreateAccelerationStructureKHR
	vkDestroyAccelerationStructureKHR
	vkGetAccelerationStructureDeviceAddressKHR
	vkGetAccelerationStructureBuildSizesKHR
	vkCmdBuildAccelerationStructuresKHR
	vkCmdWriteAccelerationStructuresPropertiesKHR
	vkCmdCopyAccelerationStructureKHR
	vkCreateRayTracingPipelinesKHR
	vkGetRayTracingShaderGroupHandlesKHR
	vkCmdTraceRaysKHR
	commandCount
)

var commands = [commandCount]struct {
	name string
	kind commandKind
}{
	vkGetPhysicalDeviceFeatures2:                     {"vkGetPhysicalDeviceFeatures2", rayQuery},
	vkGetBufferDeviceAddress:                         {"vkGetBufferDeviceAddress", rayQuery},
	vkCreateAccelerationStructureKHR:                 {"vkCreateAccelerationStructureKHR", rayQuery},
	vkDestroyAccelerationStructureKHR:                {"vkDestroyAccelerationStructureKHR", rayQuery},
	vkGetAccelerationStructureDeviceAddressKHR:       {"vkGetAccelerationStructureDeviceAddressKHR", rayQuery},
	vkGetAccelerationStructureBuildSizesKHR:          {"vkGetAccelerationStructureBuildSizesKHR", rayQuery},
	vkCmdBuildAccelerationStructuresKHR:              {"vkCmdBuildAccelerationStructuresKHR", rayQuery},
	vkCmdWriteAccelerationStructuresPropertiesKHR:    {"vkCmdWriteAccelerationStructuresPropertiesKHR", rayCompaction},
	vkCmdCopyAccelerationStructureKHR:                {"vkCmdCopyAccelerationStructureKHR", rayCompaction},
	vkCreateRayTracingPipelinesKHR:                   {"vkCreateRayTracingPipelinesKHR", rayPipeline},
	vkGetRayTracingShaderGroupHandlesKHR:             {"vkGetRayTracingShaderGroupHandlesKHR", rayPipeline},
	vkCmdTraceRaysKHR:                                {"vkCmdTraceRaysKHR", rayPipeline},
	vkCreateInstance:                                 {"vkCreateInstance", global},
	vkDestroyInstance:                                {"vkDestroyInstance", core},
	vkEnumeratePhysicalDevices:                       {"vkEnumeratePhysicalDevices", core},
	vkGetPhysicalDeviceFeatures:                      {"vkGetPhysicalDeviceFeatures", core},
	vkGetPhysicalDeviceFormatProperties:              {"vkGetPhysicalDeviceFormatProperties", core},
	vkGetPhysicalDeviceImageFormatProperties:         {"vkGetPhysicalDeviceImageFormatProperties", core},
	vkGetPhysicalDeviceProperties:                    {"vkGetPhysicalDeviceProperties", core},
	vkGetPhysicalDeviceProperties2:                   {"vkGetPhysicalDeviceProperties2", optional},
	vkGetPhysicalDeviceQueueFamilyProperties:         {"vkGetPhysicalDeviceQueueFamilyProperties", core},
	vkGetPhysicalDeviceMemoryProperties:              {"vkGetPhysicalDeviceMemoryProperties", core},
	vkCreateDevice:                                   {"vkCreateDevice", core},
	vkDestroyDevice:                                  {"vkDestroyDevice", core},
	vkEnumerateInstanceExtensionProperties:           {"vkEnumerateInstanceExtensionProperties", global},
	vkEnumerateDeviceExtensionProperties:             {"vkEnumerateDeviceExtensionProperties", core},
	vkEnumerateInstanceLayerProperties:               {"vkEnumerateInstanceLayerProperties", global},
	vkEnumerateDeviceLayerProperties:                 {"vkEnumerateDeviceLayerProperties", core},
	vkGetDeviceQueue:                                 {"vkGetDeviceQueue", core},
	vkQueueSubmit:                                    {"vkQueueSubmit", core},
	vkQueueWaitIdle:                                  {"vkQueueWaitIdle", core},
	vkDeviceWaitIdle:                                 {"vkDeviceWaitIdle", core},
	vkAllocateMemory:                                 {"vkAllocateMemory", core},
	vkFreeMemory:                                     {"vkFreeMemory", core},
	vkMapMemory:                                      {"vkMapMemory", core},
	vkUnmapMemory:                                    {"vkUnmapMemory", core},
	vkFlushMappedMemoryRanges:                        {"vkFlushMappedMemoryRanges", core},
	vkInvalidateMappedMemoryRanges:                   {"vkInvalidateMappedMemoryRanges", core},
	vkGetDeviceMemoryCommitment:                      {"vkGetDeviceMemoryCommitment", core},
	vkBindBufferMemory:                               {"vkBindBufferMemory", core},
	vkBindImageMemory:                                {"vkBindImageMemory", core},
	vkGetBufferMemoryRequirements:                    {"vkGetBufferMemoryRequirements", core},
	vkGetImageMemoryRequirements:                     {"vkGetImageMemoryRequirements", core},
	vkGetImageSparseMemoryRequirements:               {"vkGetImageSparseMemoryRequirements", core},
	vkGetPhysicalDeviceSparseImageFormatProperties:   {"vkGetPhysicalDeviceSparseImageFormatProperties", core},
	vkQueueBindSparse:                                {"vkQueueBindSparse", core},
	vkCreateFence:                                    {"vkCreateFence", core},
	vkDestroyFence:                                   {"vkDestroyFence", core},
	vkResetFences:                                    {"vkResetFences", core},
	vkGetFenceStatus:                                 {"vkGetFenceStatus", core},
	vkWaitForFences:                                  {"vkWaitForFences", core},
	vkCreateSemaphore:                                {"vkCreateSemaphore", core},
	vkDestroySemaphore:                               {"vkDestroySemaphore", core},
	vkCreateEvent:                                    {"vkCreateEvent", core},
	vkDestroyEvent:                                   {"vkDestroyEvent", core},
	vkGetEventStatus:                                 {"vkGetEventStatus", core},
	vkSetEvent:                                       {"vkSetEvent", core},
	vkResetEvent:                                     {"vkResetEvent", core},
	vkCreateQueryPool:                                {"vkCreateQueryPool", core},
	vkDestroyQueryPool:                               {"vkDestroyQueryPool", core},
	vkGetQueryPoolResults:                            {"vkGetQueryPoolResults", core},
	vkCreateBuffer:                                   {"vkCreateBuffer", core},
	vkDestroyBuffer:                                  {"vkDestroyBuffer", core},
	vkCreateBufferView:                               {"vkCreateBufferView", core},
	vkDestroyBufferView:                              {"vkDestroyBufferView", core},
	vkCreateImage:                                    {"vkCreateImage", core},
	vkDestroyImage:                                   {"vkDestroyImage", core},
	vkGetImageSubresourceLayout:                      {"vkGetImageSubresourceLayout", core},
	vkCreateImageView:                                {"vkCreateImageView", core},
	vkDestroyImageView:                               {"vkDestroyImageView", core},
	vkCreateShaderModule:                             {"vkCreateShaderModule", core},
	vkDestroyShaderModule:                            {"vkDestroyShaderModule", core},
	vkCreatePipelineCache:                            {"vkCreatePipelineCache", core},
	vkDestroyPipelineCache:                           {"vkDestroyPipelineCache", core},
	vkGetPipelineCacheData:                           {"vkGetPipelineCacheData", core},
	vkMergePipelineCaches:                            {"vkMergePipelineCaches", core},
	vkCreateGraphicsPipelines:                        {"vkCreateGraphicsPipelines", core},
	vkCreateComputePipelines:                         {"vkCreateComputePipelines", core},
	vkDestroyPipeline:                                {"vkDestroyPipeline", core},
	vkCreatePipelineLayout:                           {"vkCreatePipelineLayout", core},
	vkDestroyPipelineLayout:                          {"vkDestroyPipelineLayout", core},
	vkCreateSampler:                                  {"vkCreateSampler", core},
	vkDestroySampler:                                 {"vkDestroySampler", core},
	vkCreateDescriptorSetLayout:                      {"vkCreateDescriptorSetLayout", core},
	vkDestroyDescriptorSetLayout:                     {"vkDestroyDescriptorSetLayout", core},
	vkCreateDescriptorPool:                           {"vkCreateDescriptorPool", core},
	vkDestroyDescriptorPool:                          {"vkDestroyDescriptorPool", core},
	vkResetDescriptorPool:                            {"vkResetDescriptorPool", core},
	vkAllocateDescriptorSets:                         {"vkAllocateDescriptorSets", core},
	vkFreeDescriptorSets:                             {"vkFreeDescriptorSets", core},
	vkUpdateDescriptorSets:                           {"vkUpdateDescriptorSets", core},
	vkCreateFramebuffer:                              {"vkCreateFramebuffer", core},
	vkDestroyFramebuffer:                             {"vkDestroyFramebuffer", core},
	vkCreateRenderPass:                               {"vkCreateRenderPass", core},
	vkDestroyRenderPass:                              {"vkDestroyRenderPass", core},
	vkGetRenderAreaGranularity:                       {"vkGetRenderAreaGranularity", core},
	vkCreateCommandPool:                              {"vkCreateCommandPool", core},
	vkDestroyCommandPool:                             {"vkDestroyCommandPool", core},
	vkResetCommandPool:                               {"vkResetCommandPool", core},
	vkAllocateCommandBuffers:                         {"vkAllocateCommandBuffers", core},
	vkFreeCommandBuffers:                             {"vkFreeCommandBuffers", core},
	vkBeginCommandBuffer:                             {"vkBeginCommandBuffer", core},
	vkEndCommandBuffer:                               {"vkEndCommandBuffer", core},
	vkResetCommandBuffer:                             {"vkResetCommandBuffer", core},
	vkCmdBindPipeline:                                {"vkCmdBindPipeline", core},
	vkCmdSetViewport:                                 {"vkCmdSetViewport", core},
	vkCmdSetScissor:                                  {"vkCmdSetScissor", core},
	vkCmdSetLineWidth:                                {"vkCmdSetLineWidth", core},
	vkCmdSetDepthBias:                                {"vkCmdSetDepthBias", core},
	vkCmdSetBlendConstants:                           {"vkCmdSetBlendConstants", core},
	vkCmdSetDepthBounds:                              {"vkCmdSetDepthBounds", core},
	vkCmdSetStencilCompareMask:                       {"vkCmdSetStencilCompareMask", core},
	vkCmdSetStencilWriteMask:                         {"vkCmdSetStencilWriteMask", core},
	vkCmdSetStencilReference:                         {"vkCmdSetStencilReference", core},
	vkCmdBindDescriptorSets:                          {"vkCmdBindDescriptorSets", core},
	vkCmdBindIndexBuffer:                             {"vkCmdBindIndexBuffer", core},
	vkCmdBindVertexBuffers:                           {"vkCmdBindVertexBuffers", core},
	vkCmdDraw:                                        {"vkCmdDraw", core},
	vkCmdDrawIndexed:                                 {"vkCmdDrawIndexed", core},
	vkCmdDrawIndirect:                                {"vkCmdDrawIndirect", core},
	vkCmdDrawIndexedIndirect:                         {"vkCmdDrawIndexedIndirect", core},
	vkCmdDrawIndexedIndirectCountKHR:                 {"vkCmdDrawIndexedIndirectCountKHR", optional},
	vkCmdDispatch:                                    {"vkCmdDispatch", core},
	vkCmdDispatchIndirect:                            {"vkCmdDispatchIndirect", core},
	vkCmdCopyBuffer:                                  {"vkCmdCopyBuffer", core},
	vkCmdCopyImage:                                   {"vkCmdCopyImage", core},
	vkCmdBlitImage:                                   {"vkCmdBlitImage", core},
	vkCmdCopyBufferToImage:                           {"vkCmdCopyBufferToImage", core},
	vkCmdCopyImageToBuffer:                           {"vkCmdCopyImageToBuffer", core},
	vkCmdUpdateBuffer:                                {"vkCmdUpdateBuffer", core},
	vkCmdFillBuffer:                                  {"vkCmdFillBuffer", core},
	vkCmdClearColorImage:                             {"vkCmdClearColorImage", core},
	vkCmdClearDepthStencilImage:                      {"vkCmdClearDepthStencilImage", core},
	vkCmdClearAttachments:                            {"vkCmdClearAttachments", core},
	vkCmdResolveImage:                                {"vkCmdResolveImage", core},
	vkCmdSetEvent:                                    {"vkCmdSetEvent", core},
	vkCmdResetEvent:                                  {"vkCmdResetEvent", core},
	vkCmdWaitEvents:                                  {"vkCmdWaitEvents", core},
	vkCmdPipelineBarrier:                             {"vkCmdPipelineBarrier", core},
	vkCmdBeginQuery:                                  {"vkCmdBeginQuery", core},
	vkCmdEndQuery:                                    {"vkCmdEndQuery", core},
	vkCmdResetQueryPool:                              {"vkCmdResetQueryPool", core},
	vkCmdWriteTimestamp:                              {"vkCmdWriteTimestamp", core},
	vkCmdCopyQueryPoolResults:                        {"vkCmdCopyQueryPoolResults", core},
	vkCmdPushConstants:                               {"vkCmdPushConstants", core},
	vkCmdBeginRenderPass:                             {"vkCmdBeginRenderPass", core},
	vkCmdNextSubpass:                                 {"vkCmdNextSubpass", core},
	vkCmdEndRenderPass:                               {"vkCmdEndRenderPass", core},
	vkCmdExecuteCommands:                             {"vkCmdExecuteCommands", core},
	vkDestroySurfaceKHR:                              {"vkDestroySurfaceKHR", optional},
	vkGetPhysicalDeviceSurfaceSupportKHR:             {"vkGetPhysicalDeviceSurfaceSupportKHR", optional},
	vkGetPhysicalDeviceSurfaceCapabilitiesKHR:        {"vkGetPhysicalDeviceSurfaceCapabilitiesKHR", optional},
	vkGetPhysicalDeviceSurfaceFormatsKHR:             {"vkGetPhysicalDeviceSurfaceFormatsKHR", optional},
	vkGetPhysicalDeviceSurfacePresentModesKHR:        {"vkGetPhysicalDeviceSurfacePresentModesKHR", optional},
	vkCreateSwapchainKHR:                             {"vkCreateSwapchainKHR", optional},
	vkDestroySwapchainKHR:                            {"vkDestroySwapchainKHR", optional},
	vkGetSwapchainImagesKHR:                          {"vkGetSwapchainImagesKHR", optional},
	vkAcquireNextImageKHR:                            {"vkAcquireNextImageKHR", optional},
	vkQueuePresentKHR:                                {"vkQueuePresentKHR", optional},
	vkGetPhysicalDeviceDisplayPropertiesKHR:          {"vkGetPhysicalDeviceDisplayPropertiesKHR", optional},
	vkGetPhysicalDeviceDisplayPlanePropertiesKHR:     {"vkGetPhysicalDeviceDisplayPlanePropertiesKHR", optional},
	vkGetDisplayPlaneSupportedDisplaysKHR:            {"vkGetDisplayPlaneSupportedDisplaysKHR", optional},
	vkGetDisplayModePropertiesKHR:                    {"vkGetDisplayModePropertiesKHR", optional},
	vkCreateDisplayModeKHR:                           {"vkCreateDisplayModeKHR", optional},
	vkGetDisplayPlaneCapabilitiesKHR:                 {"vkGetDisplayPlaneCapabilitiesKHR", optional},
	vkCreateDisplayPlaneSurfaceKHR:                   {"vkCreateDisplayPlaneSurfaceKHR", optional},
	vkCreateSharedSwapchainsKHR:                      {"vkCreateSharedSwapchainsKHR", optional},
	vkCreateDebugReportCallbackEXT:                   {"vkCreateDebugReportCallbackEXT", optional},
	vkDestroyDebugReportCallbackEXT:                  {"vkDestroyDebugReportCallbackEXT", optional},
	vkDebugReportMessageEXT:                          {"vkDebugReportMessageEXT", optional},
	vkGetRefreshCycleDurationGOOGLE:                  {"vkGetRefreshCycleDurationGOOGLE", optional},
	vkGetPastPresentationTimingGOOGLE:                {"vkGetPastPresentationTimingGOOGLE", optional},
	vkCreateWin32SurfaceKHR:                          {"vkCreateWin32SurfaceKHR", optional},
	vkCreateXlibSurfaceKHR:                           {"vkCreateXlibSurfaceKHR", optional},
	vkCreateWaylandSurfaceKHR:                        {"vkCreateWaylandSurfaceKHR", optional},
	vkGetPhysicalDeviceWaylandPresentationSupportKHR: {"vkGetPhysicalDeviceWaylandPresentationSupportKHR", optional},
	vkCreateAndroidSurfaceKHR:                        {"vkCreateAndroidSurfaceKHR", optional},
	vkCreateMacOSSurfaceMVK:                          {"vkCreateMacOSSurfaceMVK", optional},
	vkCreateIOSSurfaceMVK:                            {"vkCreateIOSSurfaceMVK", optional},
	vkCreateMetalSurfaceEXT:                          {"vkCreateMetalSurfaceEXT", optional},
	vkActivateMoltenVKLicenseMVK:                     {"vkActivateMoltenVKLicenseMVK", optional},
	vkActivateMoltenVKLicensesMVK:                    {"vkActivateMoltenVKLicensesMVK", optional},
	vkGetMoltenVKDeviceConfigurationMVK:              {"vkGetMoltenVKDeviceConfigurationMVK", optional},
	vkSetMoltenVKDeviceConfigurationMVK:              {"vkSetMoltenVKDeviceConfigurationMVK", optional},
	vkGetPhysicalDeviceMetalFeaturesMVK:              {"vkGetPhysicalDeviceMetalFeaturesMVK", optional},
	vkGetSwapchainPerformanceMVK:                     {"vkGetSwapchainPerformanceMVK", optional},
}
