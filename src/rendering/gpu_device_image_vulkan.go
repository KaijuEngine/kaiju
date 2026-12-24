/******************************************************************************/
/* gpu_device_image_vulkan.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"log/slog"
	"math"
	"unsafe"

	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

var accessMaskPipelineStageFlagsDefault = uint32(vulkan_const.PipelineStageVertexShaderBit |
	vulkan_const.PipelineStageTessellationControlShaderBit |
	vulkan_const.PipelineStageTessellationEvaluationShaderBit |
	vulkan_const.PipelineStageGeometryShaderBit |
	vulkan_const.PipelineStageFragmentShaderBit |
	vulkan_const.PipelineStageComputeShaderBit)

func (g *GPUDevice) createImageImpl(id *TextureId, properties gpu_types.MemoryPropertyFlags, req GPUImageCreateRequest) error {
	defer tracing.NewRegion("GPUDevice.createImageImpl").End()
	id.Layout.FromVulkan(vulkan_const.ImageLayoutUndefined)
	info := vk.ImageCreateInfo{
		SType:         vulkan_const.StructureTypeImageCreateInfo,
		InitialLayout: vulkan_const.ImageLayoutUndefined,
		SharingMode:   vulkan_const.SharingModeExclusive,
		Flags:         req.Flags.ToVulkan(),
		ImageType:     req.ImageType.ToVulkan(),
		Format:        req.Format.ToVulkan(),
		MipLevels:     req.MipLevels,
		ArrayLayers:   req.ArrayLayers,
		Samples:       vulkan_const.SampleCountFlagBits(req.Samples.ToVulkan()),
		Tiling:        req.Tiling.ToVulkan(),
		Usage:         req.Usage.ToVulkan(),
		Extent: vk.Extent3D{
			Width:  uint32(req.Extent.Width()),
			Height: uint32(req.Extent.Height()),
			Depth:  max(uint32(req.Extent.Depth()), 1),
		},
	}
	var image vk.Image
	res := vk.CreateImage(vk.Device(g.LogicalDevice.Handle), &info, nil, &image)
	if res != vulkan_const.Success {
		slog.Error("Failed to create image", "code", res)
		return fmt.Errorf("failed to create image: %d", res)
	}
	id.Image.Handle = unsafe.Pointer(image)
	g.LogicalDevice.dbg.track(id.Image.Handle)
	memRequirements := g.LogicalDevice.ImageMemoryRequirements(id.Image)
	aInfo := vk.MemoryAllocateInfo{
		SType:          vulkan_const.StructureTypeMemoryAllocateInfo,
		AllocationSize: vk.DeviceSize(memRequirements.Size),
	}
	memType := g.PhysicalDevice.FindMemoryType(memRequirements.MemoryTypeBits, properties)
	if memType == -1 {
		g.LogicalDevice.freeTextureImpl(id)
		slog.Error("Failed to find suitable memory type")
		return fmt.Errorf("failed to find suitable memory type")
	}
	aInfo.MemoryTypeIndex = uint32(memType)
	var tidMemory vk.DeviceMemory
	if vk.AllocateMemory(vk.Device(g.LogicalDevice.Handle), &aInfo, nil, &tidMemory) != vulkan_const.Success {
		g.LogicalDevice.freeTextureImpl(id)
		slog.Error("Failed to allocate image memory")
		return fmt.Errorf("failed to allocate image memory")
	}
	g.LogicalDevice.dbg.track(unsafe.Pointer(tidMemory))

	id.Memory.Handle = unsafe.Pointer(tidMemory)
	if res := vk.BindImageMemory(vk.Device(g.LogicalDevice.Handle),
		vk.Image(id.Image.Handle), vk.DeviceMemory(id.Memory.Handle), 0); res != vulkan_const.Success {
		g.LogicalDevice.freeTextureImpl(id)
		return fmt.Errorf("failed to bind image memory: %d", res)
	}
	id.Access = 0
	id.Format.FromVulkan(info.Format)
	id.Width = int(info.Extent.Width)
	id.Height = int(info.Extent.Height)
	id.LayerCount = 1
	id.MipLevels = info.MipLevels
	id.Samples.FromVulkan(vk.SampleCountFlags(info.Samples))
	return nil
}

func (g *GPUDevice) createTextureSamplerImpl(mipLevels uint32, filter gpu_types.Filter) (gpu_types.Sampler, error) {
	defer tracing.NewRegion("GPULogicalDevice.createTextureSamplerImpl").End()
	var sampler gpu_types.Sampler
	samplerInfo := vk.SamplerCreateInfo{
		SType:                   vulkan_const.StructureTypeSamplerCreateInfo,
		MagFilter:               filter.ToVulkan(),
		MinFilter:               filter.ToVulkan(),
		AddressModeU:            vulkan_const.SamplerAddressModeRepeat,
		AddressModeV:            vulkan_const.SamplerAddressModeRepeat,
		AddressModeW:            vulkan_const.SamplerAddressModeRepeat,
		MaxAnisotropy:           g.PhysicalDevice.Properties.Limits.MaxSamplerAnisotropy,
		BorderColor:             vulkan_const.BorderColorIntOpaqueBlack,
		UnnormalizedCoordinates: vulkan_const.False,
		CompareEnable:           vulkan_const.False,
		CompareOp:               vulkan_const.CompareOpAlways,
		MipLodBias:              0.0,
		MinLod:                  0.0,
		MaxLod:                  float32(mipLevels + 1),
	}
	switch filter {
	case gpu_types.FilterNearest:
		samplerInfo.MipmapMode = vulkan_const.SamplerMipmapModeNearest
		samplerInfo.AnisotropyEnable = vulkan_const.False
	case gpu_types.FilterCubicImg:
		fallthrough
	case gpu_types.FilterLinear:
		samplerInfo.MipmapMode = vulkan_const.SamplerMipmapModeLinear
		samplerInfo.AnisotropyEnable = vulkan_const.True
	}
	var localSampler vk.Sampler
	res := vk.CreateSampler(vk.Device(g.LogicalDevice.Handle), &samplerInfo, nil, &localSampler)
	if res != vulkan_const.Success {
		slog.Error("Failed to create texture sampler")
		return sampler, fmt.Errorf("failed to create texture sampler: %d", res)
	}
	sampler.Handle = unsafe.Pointer(localSampler)
	g.LogicalDevice.dbg.track(unsafe.Pointer(localSampler))
	return sampler, nil
}

func imageBarrierSource(vt *TextureId, next gpu_types.ImageLayout) (gpu_types.AccessFlags, gpu_types.PipelineStageFlags) {
	// Presentation and discarded contents have no prior device access to flush.
	switch vt.Layout {
	case gpu_types.ImageLayoutPresentSrc:
		return 0, gpu_types.PipelineStageColorAttachmentOutputBit
	case gpu_types.ImageLayoutUndefined:
		// A newly acquired swapchain image starts undefined. Its first
		// transition must still be ordered after the acquire semaphore wait.
		if next == gpu_types.ImageLayoutTransferDstOptimal {
			return 0, gpu_types.PipelineStageTransferBit
		}
		return 0, gpu_types.PipelineStageTopOfPipeBit
	default:
		return vt.Access, makeAccessMaskPipelineStageFlags(vt.Access)
	}
}

func (g *GPUDevice) transitionImageLayoutImpl(vt *TextureId, newLayout gpu_types.ImageLayout, aspectMask gpu_types.ImageAspectFlags, newAccess gpu_types.AccessFlags, cmd *CommandRecorder) {
	defer tracing.NewRegion("GPUDevice.transitionImageLayoutImpl").End()
	if vt.Layout == newLayout {
		return
	}
	// Note that in larger applications, we could batch together pipeline
	// barriers for better performance!
	if aspectMask == 0 {
		if newLayout == gpu_types.ImageLayoutDepthStencilAttachmentOptimal {
			aspectMask = gpu_types.ImageAspectDepthBit
		} else {
			aspectMask = gpu_types.ImageAspectColorBit
		}
	}
	// A combined depth/stencil image must transition BOTH aspects together
	// (separateDepthStencilLayouts is not enabled). This must hold for every
	// caller, not just the aspectMask==0 auto-detect: render-pass attachment
	// transitions pass GPUImageAspectDepthBit explicitly, and if the stencil
	// aspect is left in VK_IMAGE_LAYOUT_UNDEFINED, any later use of the image is
	// undefined behavior — which MoltenVK turns into a GPU fault (the resize
	// crash). VUID-VkImageMemoryBarrier-image-03320 / VUID-vkCmdDraw-None-09600.
	if aspectMask&gpu_types.ImageAspectDepthBit != 0 && formatHasStencil(vt.Format) {
		aspectMask |= gpu_types.ImageAspectStencilBit
	}
	commandBuffer := cmd
	if cmd == nil {
		commandBuffer = g.beginSingleTimeCommands()
		defer g.endSingleTimeCommands(commandBuffer)
	}
	srcAccess, sourceStage := imageBarrierSource(vt, newLayout)
	commandBuffer.imageBarrier = vk.ImageMemoryBarrier{
		SType:               vulkan_const.StructureTypeImageMemoryBarrier,
		OldLayout:           vt.Layout.ToVulkan(),
		NewLayout:           newLayout.ToVulkan(),
		SrcQueueFamilyIndex: vulkan_const.QueueFamilyIgnored,
		DstQueueFamilyIndex: vulkan_const.QueueFamilyIgnored,
		Image:               vk.Image(vt.Image.Handle),
		SubresourceRange: vk.ImageSubresourceRange{
			AspectMask:     aspectMask.ToVulkan(),
			BaseMipLevel:   0,
			LevelCount:     vt.MipLevels,
			BaseArrayLayer: 0,
			LayerCount:     uint32(vt.LayerCount),
		},
		SrcAccessMask: srcAccess.ToVulkan(),
		DstAccessMask: newAccess.ToVulkan(),
	}
	destinationStage := makeAccessMaskPipelineStageFlags(newAccess)
	vk.CmdPipelineBarrier(commandBuffer.buffer, vk.PipelineStageFlags(sourceStage), vk.PipelineStageFlags(destinationStage), 0, 0, nil, 0, nil, 1, &commandBuffer.imageBarrier)
	vt.Layout = newLayout
	vt.Access = newAccess
}

func (g *GPUDevice) copyBufferToImageImpl(buffer gpu_types.Buffer, image gpu_types.Image, width, height uint32, layerCount int) {
	defer tracing.NewRegion("Vulkan.copyBufferToImageImpl").End()
	cmd := g.beginSingleTimeCommands()
	defer g.endSingleTimeCommands(cmd)
	g.copyBufferToImageWithCommand(cmd, buffer, image, width, height, layerCount)
}

func (g *GPUDevice) copyBufferToImageWithCommand(cmd *CommandRecorder, buffer gpu_types.Buffer, image gpu_types.Image, width, height uint32, layerCount int) {
	defer tracing.NewRegion("Vulkan.copyBufferToImageWithCommand").End()
	if layerCount <= 0 {
		return
	}
	// The staging buffer is tightly packed. Let Vulkan derive layer strides
	// from the destination format, including narrow and floating-point texels.
	region := vk.BufferImageCopy{
		ImageSubresource: vk.ImageSubresourceLayers{
			AspectMask: vk.ImageAspectFlags(vulkan_const.ImageAspectColorBit),
			LayerCount: uint32(layerCount),
		},
		ImageExtent: vk.Extent3D{Width: width, Height: height, Depth: 1},
	}
	vk.CmdCopyBufferToImage(cmd.buffer, vk.Buffer(buffer.Handle), vk.Image(image.Handle),
		vulkan_const.ImageLayoutTransferDstOptimal, 1, &region)
}

// A raw image handle carries no format or extent. This path takes packed
// four-byte texels. TextureWritePixels handles other formats and checks the
// destination bounds when texture metadata is available.
func rawImageRegionEnd(offset int, req GPUImageWriteRequest) (int, bool) {
	r := req.Region
	w, h := int(r.Width()), int(r.Height())
	if w <= 0 || h <= 0 || r.X() < 0 || r.Y() < 0 ||
		r.X() > math.MaxInt32-r.Width() || r.Y() > math.MaxInt32-r.Height() {
		return 0, false
	}
	// Divide before multiplying to bound both the source and the cumulative
	// mapped byte range, including on 32-bit hosts.
	if offset < 0 || w > min(len(req.Pixels), math.MaxInt-offset)/BytesInPixel/h {
		return 0, false
	}
	return offset + w*h*BytesInPixel, true
}

func stageRawImageRegions(dst []byte, requests []GPUImageWriteRequest, regions []vk.BufferImageCopy) {
	offset := 0
	for i, req := range requests {
		// The entire batch was validated before mapping. Ignore trailing
		// bytes in a larger source slice, including for the final region.
		end := offset + int(req.Region.Width())*int(req.Region.Height())*BytesInPixel
		copy(dst[offset:end], req.Pixels)
		regions[i] = vk.BufferImageCopy{
			BufferOffset: vk.DeviceSize(offset),
			ImageSubresource: vk.ImageSubresourceLayers{
				AspectMask: vk.ImageAspectFlags(vulkan_const.ImageAspectColorBit),
				LayerCount: 1,
			},
			ImageOffset: vk.Offset3D{X: req.Region.X(), Y: req.Region.Y()},
			ImageExtent: vk.Extent3D{
				Width:  uint32(req.Region.Width()),
				Height: uint32(req.Region.Height()),
				Depth:  1,
			},
		}
		offset = end
	}
}

func (g *GPUDevice) writeBufferToImageRegionImpl(image gpu_types.Image, requests []GPUImageWriteRequest) error {
	defer tracing.NewRegion("Vulkan.writeBufferToImageRegion").End()
	if len(requests) == 0 {
		return nil
	}
	if !image.IsValid() || uint64(len(requests)) > math.MaxUint32 ||
		len(requests) > math.MaxInt/int(unsafe.Sizeof(vk.BufferImageCopy{})) {
		return fmt.Errorf("invalid raw image write target or region count")
	}
	size := 0
	for i, req := range requests {
		end, ok := rawImageRegionEnd(size, req)
		if !ok {
			return fmt.Errorf("invalid raw image region %d: rectangle %v, %d source bytes", i, req.Region, len(req.Pixels))
		}
		size = end
	}
	stagingBuffer, stagingBufferMemory, err := g.CreateBuffer(uintptr(size),
		gpu_types.BufferUsageTransferSrcBit, gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		return err
	}
	defer g.FreeMemory(stagingBufferMemory)
	defer g.DestroyBuffer(stagingBuffer)
	regions := make([]vk.BufferImageCopy, len(requests))
	var stageData unsafe.Pointer
	if err = g.MapMemory(stagingBufferMemory, 0, uintptr(size), 0, &stageData); err != nil {
		return err
	}
	stageRawImageRegions(unsafe.Slice((*byte)(stageData), size), requests, regions)
	g.UnmapMemory(stagingBufferMemory)
	cmd := g.beginSingleTimeCommands()
	defer g.endSingleTimeCommands(cmd)
	vk.CmdCopyBufferToImage(cmd.buffer, vk.Buffer(stagingBuffer.Handle), vk.Image(image.Handle),
		vulkan_const.ImageLayoutTransferDstOptimal, uint32(len(regions)), &regions[0])
	// TODO:  Generate mips?
	return nil
}

func makeAccessMaskPipelineStageFlags(access gpu_types.AccessFlags) gpu_types.PipelineStageFlags {
	defer tracing.NewRegion("rendering.makeAccessMaskPipelineStageFlags").End()
	if access == 0 {
		return gpu_types.PipelineStageTopOfPipeBit
	}
	accessPipes := []uint32{
		uint32(gpu_types.AccessIndirectCommandReadBit),
		uint32(gpu_types.PipelineStageDrawIndirectBit),
		uint32(gpu_types.AccessIndexReadBit),
		uint32(gpu_types.PipelineStageVertexInputBit),
		uint32(gpu_types.AccessVertexAttributeReadBit),
		uint32(gpu_types.PipelineStageVertexInputBit),
		uint32(gpu_types.AccessUniformReadBit),
		accessMaskPipelineStageFlagsDefault,
		uint32(gpu_types.AccessInputAttachmentReadBit),
		uint32(gpu_types.PipelineStageFragmentShaderBit),
		uint32(gpu_types.AccessShaderReadBit),
		accessMaskPipelineStageFlagsDefault,
		uint32(gpu_types.AccessShaderWriteBit),
		accessMaskPipelineStageFlagsDefault,
		uint32(gpu_types.AccessColorAttachmentReadBit),
		uint32(gpu_types.PipelineStageColorAttachmentOutputBit),
		uint32(gpu_types.AccessColorAttachmentReadNoncoherentBit),
		uint32(gpu_types.PipelineStageColorAttachmentOutputBit),
		uint32(gpu_types.AccessColorAttachmentWriteBit),
		uint32(gpu_types.PipelineStageColorAttachmentOutputBit),
		uint32(gpu_types.AccessDepthStencilAttachmentReadBit),
		uint32(gpu_types.PipelineStageEarlyFragmentTestsBit | gpu_types.PipelineStageLateFragmentTestsBit),
		uint32(gpu_types.AccessDepthStencilAttachmentWriteBit),
		uint32(gpu_types.PipelineStageEarlyFragmentTestsBit | gpu_types.PipelineStageLateFragmentTestsBit),
		uint32(gpu_types.AccessTransferReadBit),
		uint32(gpu_types.PipelineStageTransferBit),
		uint32(gpu_types.AccessTransferWriteBit),
		uint32(gpu_types.PipelineStageTransferBit),
		uint32(gpu_types.AccessHostReadBit),
		uint32(gpu_types.PipelineStageHostBit),
		uint32(gpu_types.AccessHostWriteBit),
		uint32(gpu_types.PipelineStageHostBit),
		uint32(gpu_types.AccessMemoryReadBit),
		0,
		uint32(gpu_types.AccessMemoryWriteBit),
		0,
		uint32(gpu_types.AccessCommandProcessReadBitNvx),
		uint32(gpu_types.PipelineStageCommandProcessBitNvx),
		uint32(gpu_types.AccessCommandProcessWriteBitNvx),
		uint32(gpu_types.PipelineStageCommandProcessBitNvx),
	}
	pipes := uint32(0)
	for i := uint32(0); i < uint32(len(accessPipes)); i += 2 {
		if (accessPipes[i] & uint32(access)) != 0 {
			pipes |= accessPipes[i+1]
		}
	}
	if pipes == 0 {
		panic("invalid access flags")
	}
	return gpu_types.PipelineStageFlags(pipes)
}
