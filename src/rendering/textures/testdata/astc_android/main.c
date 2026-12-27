//go:build ignore

// Offscreen Vulkan conformance fixture for an Android NDK shell executable.
// No Android permissions, window, filesystem access or application install.
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <vulkan/vulkan.h>

#include "fixture.h"

#define CHECK(call) do { VkResult status_ = (call); if (status_ != VK_SUCCESS) { \
    fprintf(stderr, "%s failed (%d) at line %d\n", #call, status_, __LINE__); exit(1); } } while (0)

typedef struct {
    VkBuffer handle;
    VkDeviceMemory memory;
    uint32_t *data;
    VkDeviceSize size;
} Buffer;

typedef struct {
    VkDescriptorSetLayout layout;
    VkDescriptorSet descriptors;
    VkPipelineLayout pipeline_layout;
    VkPipeline pipeline;
} Kernel;

static VkDevice device;
static VkPhysicalDeviceMemoryProperties properties;
static VkDescriptorPool pool;
static VkCommandBuffer commands;
static VkQueue queue;
static VkImage atlas;
static Buffer source, blocks, metadata, samples;
static Kernel encode, sample;

static VkDeviceMemory allocate(VkMemoryRequirements requirements, VkMemoryPropertyFlags wanted) {
    for (uint32_t i = 0; i < properties.memoryTypeCount; ++i) {
        if (!(requirements.memoryTypeBits & (1u << i)) ||
            (properties.memoryTypes[i].propertyFlags & wanted) != wanted) continue;
        VkMemoryAllocateInfo info = {
            .sType = VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO,
            .allocationSize = requirements.size, .memoryTypeIndex = i
        };
        VkDeviceMemory memory;
        CHECK(vkAllocateMemory(device, &info, NULL, &memory));
        return memory;
    }
    fprintf(stderr, "No compatible memory type\n");
    exit(1);
}

static Buffer buffer(VkDeviceSize size) {
    Buffer b = {.size = size};
    VkBufferCreateInfo info = {
        .sType = VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO, .size = size,
        .usage = VK_BUFFER_USAGE_STORAGE_BUFFER_BIT | VK_BUFFER_USAGE_TRANSFER_SRC_BIT
    };
    CHECK(vkCreateBuffer(device, &info, NULL, &b.handle));
    VkMemoryRequirements requirements;
    vkGetBufferMemoryRequirements(device, b.handle, &requirements);
    b.memory = allocate(requirements, VK_MEMORY_PROPERTY_HOST_VISIBLE_BIT | VK_MEMORY_PROPERTY_HOST_COHERENT_BIT);
    CHECK(vkBindBufferMemory(device, b.handle, b.memory, 0));
    CHECK(vkMapMemory(device, b.memory, 0, VK_WHOLE_SIZE, 0, (void **)&b.data));
    return b;
}

static void release_buffer(Buffer b) {
    vkUnmapMemory(device, b.memory);
    vkDestroyBuffer(device, b.handle, NULL);
    vkFreeMemory(device, b.memory, NULL);
}

static Kernel kernel(const uint32_t *code, size_t bytes, VkDescriptorImageInfo *image) {
    Kernel k = {0};
    VkDescriptorSetLayoutBinding bindings[3] = {0};
    uint32_t count = image ? 2 : 3;
    for (uint32_t i = 0; i < count; ++i) {
        bindings[i] = (VkDescriptorSetLayoutBinding) {
            .binding = i, .descriptorCount = 1, .stageFlags = VK_SHADER_STAGE_COMPUTE_BIT,
            .descriptorType = image && !i ? VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER : VK_DESCRIPTOR_TYPE_STORAGE_BUFFER
        };
    }
    VkDescriptorSetLayoutCreateInfo layout = {
        .sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO,
        .bindingCount = count, .pBindings = bindings
    };
    CHECK(vkCreateDescriptorSetLayout(device, &layout, NULL, &k.layout));
    VkDescriptorSetAllocateInfo set = {
        .sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO,
        .descriptorPool = pool, .descriptorSetCount = 1, .pSetLayouts = &k.layout
    };
    CHECK(vkAllocateDescriptorSets(device, &set, &k.descriptors));
    VkDescriptorBufferInfo bufs[] = {
        {source.handle, 0, source.size},
        {image ? samples.handle : blocks.handle, 0, image ? samples.size : blocks.size},
        {metadata.handle, 0, metadata.size}
    };
    VkWriteDescriptorSet writes[3] = {0};
    for (uint32_t i = 0; i < count; ++i) {
        writes[i] = (VkWriteDescriptorSet) {
            .sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET,
            .dstSet = k.descriptors, .dstBinding = i, .descriptorCount = 1,
            .descriptorType = bindings[i].descriptorType, .pBufferInfo = &bufs[i], .pImageInfo = image
        };
    }
    vkUpdateDescriptorSets(device, count, writes, 0, NULL);
    VkPipelineLayoutCreateInfo pipeline_layout = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO, .setLayoutCount = 1, .pSetLayouts = &k.layout
    };
    CHECK(vkCreatePipelineLayout(device, &pipeline_layout, NULL, &k.pipeline_layout));
    VkShaderModuleCreateInfo shader = {
        .sType = VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO, .codeSize = bytes, .pCode = code
    };
    VkShaderModule module;
    CHECK(vkCreateShaderModule(device, &shader, NULL, &module));
    VkComputePipelineCreateInfo pipeline = {
        .sType = VK_STRUCTURE_TYPE_COMPUTE_PIPELINE_CREATE_INFO,
        .stage = {.sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO,
                  .stage = VK_SHADER_STAGE_COMPUTE_BIT, .module = module, .pName = "main"},
        .layout = k.pipeline_layout
    };
    CHECK(vkCreateComputePipelines(device, VK_NULL_HANDLE, 1, &pipeline, NULL, &k.pipeline));
    vkDestroyShaderModule(device, module, NULL);
    return k;
}

static void release_kernel(Kernel k) {
    vkDestroyPipeline(device, k.pipeline, NULL);
    vkDestroyPipelineLayout(device, k.pipeline_layout, NULL);
    vkDestroyDescriptorSetLayout(device, k.layout, NULL);
}

static void dispatch(Kernel k, uint32_t groups) {
    vkCmdBindPipeline(commands, VK_PIPELINE_BIND_POINT_COMPUTE, k.pipeline);
    vkCmdBindDescriptorSets(commands, VK_PIPELINE_BIND_POINT_COMPUTE, k.pipeline_layout, 0, 1, &k.descriptors, 0, NULL);
    vkCmdDispatch(commands, groups, groups, 1);
}

static void run(int gpu, int partial, int first) {
    const uint32_t side = partial ? PAGE : SIDE;
    const uint32_t *expected = partial ? patch_astc : full_astc;
    if (gpu) {
        memcpy(source.data, partial ? patch_rgba : full_rgba, side * side * 4);
        memset(blocks.data, 0, blocks.size);
        metadata.data[0] = metadata.data[1] = 0;
        metadata.data[2] = side;
        metadata.data[3] = side | 0x80000000u;
    } else {
        memcpy(blocks.data, expected, side * side);
    }
    memset(samples.data, 0, samples.size);
    CHECK(vkResetCommandBuffer(commands, 0));
    VkCommandBufferBeginInfo begin = {.sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO};
    CHECK(vkBeginCommandBuffer(commands, &begin));
    if (gpu) {
        dispatch(encode, (side + 31) / 32);
        VkMemoryBarrier ready = {.sType = VK_STRUCTURE_TYPE_MEMORY_BARRIER,
                                 .srcAccessMask = VK_ACCESS_SHADER_WRITE_BIT,
                                 .dstAccessMask = VK_ACCESS_TRANSFER_READ_BIT};
        vkCmdPipelineBarrier(commands, VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT, VK_PIPELINE_STAGE_TRANSFER_BIT,
                             0, 1, &ready, 0, NULL, 0, NULL);
    }
    VkImageMemoryBarrier barrier = {
        .sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER,
        .srcAccessMask = first ? 0 : VK_ACCESS_SHADER_READ_BIT,
        .dstAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT,
        .oldLayout = first ? VK_IMAGE_LAYOUT_UNDEFINED : VK_IMAGE_LAYOUT_SHADER_READ_ONLY_OPTIMAL,
        .newLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL,
        .srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED, .dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED,
        .image = atlas, .subresourceRange = {VK_IMAGE_ASPECT_COLOR_BIT, 0, 1, 0, 1}
    };
    vkCmdPipelineBarrier(commands, first ? VK_PIPELINE_STAGE_TOP_OF_PIPE_BIT : VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT,
                         VK_PIPELINE_STAGE_TRANSFER_BIT, 0, 0, NULL, 0, NULL, 1, &barrier);
    VkBufferImageCopy copy = {
        .imageSubresource = {VK_IMAGE_ASPECT_COLOR_BIT, 0, 0, 1},
        .imageOffset = {partial ? PAGE : 0, partial ? PAGE : 0, 0},
        .imageExtent = {side, side, 1}
    };
    vkCmdCopyBufferToImage(commands, blocks.handle, atlas, VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL, 1, &copy);
    barrier.srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    barrier.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
    barrier.oldLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL;
    barrier.newLayout = VK_IMAGE_LAYOUT_SHADER_READ_ONLY_OPTIMAL;
    vkCmdPipelineBarrier(commands, VK_PIPELINE_STAGE_TRANSFER_BIT, VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT,
                         0, 0, NULL, 0, NULL, 1, &barrier);
    dispatch(sample, (SIDE + 7) / 8);
    VkMemoryBarrier host = {.sType = VK_STRUCTURE_TYPE_MEMORY_BARRIER,
                            .srcAccessMask = VK_ACCESS_SHADER_WRITE_BIT, .dstAccessMask = VK_ACCESS_HOST_READ_BIT};
    vkCmdPipelineBarrier(commands, VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT, VK_PIPELINE_STAGE_HOST_BIT,
                         0, 1, &host, 0, NULL, 0, NULL);
    CHECK(vkEndCommandBuffer(commands));
    VkSubmitInfo submit = {.sType = VK_STRUCTURE_TYPE_SUBMIT_INFO, .commandBufferCount = 1, .pCommandBuffers = &commands};
    CHECK(vkQueueSubmit(queue, 1, &submit, VK_NULL_HANDLE));
    CHECK(vkQueueWaitIdle(queue));

    int errors = 0, max_error[4] = {0}, mismatched_blocks = 0;
    for (uint32_t i = 0; i < side * side / 4; i += 4) {
        if (memcmp(blocks.data+i, expected+i, 16) != 0) ++mismatched_blocks;
    }
    for (int y = 0; y < SIDE; ++y) {
        for (int x = 0; x < SIDE; ++x) {
            int changed = partial && x >= PAGE && y >= PAGE;
            uint32_t ref = changed ? patch_rgba[(y-PAGE)*PAGE + x-PAGE] : full_rgba[y*SIDE+x];
            uint32_t got = samples.data[y*SIDE+x];
            for (int i = 0; i < 4; ++i) {
                int d = abs((int)(ref >> (8*i) & 255u) - (int)(got >> (8*i) & 255u));
                if (d > max_error[i]) max_error[i] = d;
                if (d > 2 && errors++ < 3)
                    fprintf(stderr, "(%d,%d) expected %08x got %08x\n", x,y,ref,got);
            }
        }
    }
    printf("%s %s %ux%u sampled %d pixels, max RGBA errors %d %d %d %d, mismatched blocks %d\n",
           gpu ? "compute" : "Go", partial ? "patch" : "initial", side, side, SIDE*SIDE,
           max_error[0],max_error[1],max_error[2],max_error[3],mismatched_blocks);
    if (errors || mismatched_blocks) exit(1);
}

int main(void) {
    VkInstance instance;
    VkInstanceCreateInfo instance_info = {.sType = VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO};
    CHECK(vkCreateInstance(&instance_info, NULL, &instance));
    VkPhysicalDevice physical;
    uint32_t n = 1;
    CHECK(vkEnumeratePhysicalDevices(instance, &n, &physical));
    if (!n) return 2;
    VkPhysicalDeviceProperties adapter;
    VkPhysicalDeviceFeatures features;
    VkFormatProperties format;
    vkGetPhysicalDeviceProperties(physical, &adapter);
    vkGetPhysicalDeviceFeatures(physical, &features);
    vkGetPhysicalDeviceMemoryProperties(physical, &properties);
    vkGetPhysicalDeviceFormatProperties(physical, VK_FORMAT_ASTC_4x4_UNORM_BLOCK, &format);
    printf("Vulkan %s, ASTC LDR %u, optimal features 0x%x\n",adapter.deviceName,
           features.textureCompressionASTC_LDR, format.optimalTilingFeatures);
    const VkFormatFeatureFlags needed = VK_FORMAT_FEATURE_SAMPLED_IMAGE_BIT |
        VK_FORMAT_FEATURE_SAMPLED_IMAGE_FILTER_LINEAR_BIT |
        VK_FORMAT_FEATURE_TRANSFER_DST_BIT | VK_FORMAT_FEATURE_TRANSFER_SRC_BIT;
    if (!features.textureCompressionASTC_LDR || (format.optimalTilingFeatures & needed) != needed) return 2;
    VkQueueFamilyProperties families[32];
    n = 32;
    vkGetPhysicalDeviceQueueFamilyProperties(physical, &n, families);
    uint32_t index = 0;
    while (index < n && !(families[index].queueFlags & VK_QUEUE_COMPUTE_BIT)) ++index;
    if (index == n) return 2;
    float priority = 1.0f;
    VkDeviceQueueCreateInfo q = {
        .sType = VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO, .queueFamilyIndex = index,
        .queueCount = 1, .pQueuePriorities = &priority
    };
    VkPhysicalDeviceFeatures enable = {.textureCompressionASTC_LDR = VK_TRUE};
    VkDeviceCreateInfo device_info = {
        .sType = VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO, .queueCreateInfoCount = 1,
        .pQueueCreateInfos = &q, .pEnabledFeatures = &enable
    };
    CHECK(vkCreateDevice(physical, &device_info, NULL, &device));
    vkGetDeviceQueue(device, index, 0, &queue);
    VkCommandPool command_pool;
    VkCommandPoolCreateInfo command_pool_info = {
        .sType = VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO,
        .flags = VK_COMMAND_POOL_CREATE_RESET_COMMAND_BUFFER_BIT, .queueFamilyIndex = index
    };
    CHECK(vkCreateCommandPool(device, &command_pool_info, NULL, &command_pool));
    VkCommandBufferAllocateInfo command_info = {
        .sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO,
        .commandPool = command_pool, .level = VK_COMMAND_BUFFER_LEVEL_PRIMARY, .commandBufferCount = 1
    };
    CHECK(vkAllocateCommandBuffers(device, &command_info, &commands));
    VkImageCreateInfo image_info = {
        .sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO,
        .imageType = VK_IMAGE_TYPE_2D, .format = VK_FORMAT_ASTC_4x4_UNORM_BLOCK,
        .extent = {SIDE,SIDE,1}, .mipLevels = 1, .arrayLayers = 1, .samples = VK_SAMPLE_COUNT_1_BIT,
        .tiling = VK_IMAGE_TILING_OPTIMAL, .usage = VK_IMAGE_USAGE_TRANSFER_DST_BIT |
            VK_IMAGE_USAGE_SAMPLED_BIT | VK_IMAGE_USAGE_TRANSFER_SRC_BIT
    };
    CHECK(vkCreateImage(device, &image_info, NULL, &atlas));
    VkMemoryRequirements requirements;
    vkGetImageMemoryRequirements(device, atlas, &requirements);
    VkDeviceMemory image_memory = allocate(requirements, VK_MEMORY_PROPERTY_DEVICE_LOCAL_BIT);
    CHECK(vkBindImageMemory(device, atlas, image_memory, 0));
    VkImageViewCreateInfo view_info = {
        .sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO, .image = atlas,
        .viewType = VK_IMAGE_VIEW_TYPE_2D, .format = image_info.format,
        .subresourceRange = {VK_IMAGE_ASPECT_COLOR_BIT,0,1,0,1}
    };
    VkDescriptorImageInfo image = {.imageLayout = VK_IMAGE_LAYOUT_SHADER_READ_ONLY_OPTIMAL};
    CHECK(vkCreateImageView(device, &view_info, NULL, &image.imageView));
    VkSamplerCreateInfo sampler = {
        .sType = VK_STRUCTURE_TYPE_SAMPLER_CREATE_INFO, .magFilter = VK_FILTER_LINEAR,
        .minFilter = VK_FILTER_LINEAR
    };
    CHECK(vkCreateSampler(device, &sampler, NULL, &image.sampler));
    VkDescriptorPoolSize sizes[] = {
        {VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER,1}, {VK_DESCRIPTOR_TYPE_STORAGE_BUFFER,4}
    };
    VkDescriptorPoolCreateInfo descriptor_pool = {
        .sType = VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO, .maxSets = 2,
        .poolSizeCount = 2, .pPoolSizes = sizes
    };
    CHECK(vkCreateDescriptorPool(device, &descriptor_pool, NULL, &pool));
    source = buffer(sizeof(full_rgba));
    blocks = buffer(sizeof(full_astc));
    metadata = buffer(16);
    samples = buffer(sizeof(full_rgba));
    encode = kernel(compress_spv,sizeof(compress_spv),NULL);
    sample = kernel(sample_spv,sizeof(sample_spv),&image);
    run(0,0,1);
    run(0,1,0);
    run(1,0,0);
    run(1,1,0);

    vkDestroyCommandPool(device, command_pool, NULL);
    vkDestroyDescriptorPool(device, pool, NULL);
    release_kernel(encode);
    release_kernel(sample);
    release_buffer(source);
    release_buffer(blocks);
    release_buffer(metadata);
    release_buffer(samples);
    vkDestroySampler(device,image.sampler,NULL);
    vkDestroyImageView(device,image.imageView,NULL);
    vkDestroyImage(device,atlas,NULL);
    vkFreeMemory(device,image_memory,NULL);
    vkDestroyDevice(device,NULL);
    vkDestroyInstance(instance,NULL);
    puts("Kaiju ASTC sampling passed");
    return 0;
}
