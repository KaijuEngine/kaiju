/******************************************************************************/
/* gpu_device_texture_vulkan.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"unsafe"
	"weak"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

type TextureCleanup struct {
	id     TextureId
	device weak.Pointer[GPUDevice]
}

func releaseTexture(state TextureCleanup) {
	if state.id.native != nil {
		state.id.native.Close()
	} else if d := state.device.Value(); d != nil && state.id.IsValid() {
		d.Painter.scheduleCleanup(func() { d.LogicalDevice.FreeTexture(&state.id) })
	}
}

// Keep a batched upload private until the transfer fence completes. A reload
// or eviction between recording and completion supersedes this generation.
type textureUpload struct {
	texture    *Texture
	generation uint64
	id         TextureId
	gray       bool
	uniform    uniformMap
	image      *rayImage
	mask       *rayCoverage
}

func (u *textureUpload) publish(g *GPUDevice) bool {
	t := u.texture
	t.pendingDataMutex.Lock()
	defer t.pendingDataMutex.Unlock()
	if t.uploadGeneration != u.generation || t.TextureId.IsValid() {
		return false
	}
	u.adopt(g)
	return true
}

func (u *textureUpload) adopt(g *GPUDevice) {
	t := u.texture
	if u.image != nil {
		u.image.rawWrite = g.LogicalDevice.surfaceImages.watch(u.id.Image)
	} else if t == g.Painter.fallbackShadowMap {
		// EnableSurfaceGIInputs can decode this shared texture later.
		g.LogicalDevice.surfaceImages.watch(u.id.Image)
	}
	t.TextureId, t.grayView = u.id, u.gray
	t.uniform = u.uniform
	t.rayImage, t.rayMask = u.image, u.mask
	t.contentRevision++
	t.owner = weak.Make(g)
	t.cleanup = runtime.AddCleanup(t, releaseTexture, TextureCleanup{u.id, t.owner})
}

// Check the full upload, never a reduced ray tile. Only sRGB endpoints
// survive the sampler's RGB conversion unchanged. Alpha is always linear.
func (g *GPUDevice) uniformTextureMap(data *textures.TextureData, id *TextureId) uniformMap {
	if !g.uniformMapInputs.Load() || data.Dimensions != textures.TextureDimensions2 ||
		data.InternalFormat != textures.TextureInputTypeRgba8 || data.Type != textures.TextureMemTypeUnsignedByte ||
		data.Format == textures.TextureColorFormatLuminance || id.LayerCount != 1 ||
		(id.Format != gpu_types.FormatR8g8b8a8Unorm && id.Format != gpu_types.FormatR8g8b8a8Srgb) {
		return uniformMap{}
	}
	p := data.Mem
	n := len(p) / 4
	if id.Width <= 0 || id.Height <= 0 || len(p)%4 != 0 || n%id.Width != 0 || n/id.Width != id.Height {
		return uniformMap{}
	}
	if id.Format == gpu_types.FormatR8g8b8a8Srgb {
		for _, c := range p[:3] {
			if c != 0 && c != 255 {
				return uniformMap{}
			}
		}
	}
	// A shift by one texel compares each pixel with its neighbor.
	if !bytes.Equal(p[4:], p[:len(p)-4]) {
		return uniformMap{}
	}
	return uniformMap{epoch: currentUniformMapEpoch(), image: id.Image, rgba: binary.LittleEndian.Uint32(p)}
}

// A bake's file, host and device layouts must agree. No implicit gamma or
// channel expansion is applied during staging or readback.
var bakedGPUFormats = [...]struct {
	input textures.InputType
	gpu   gpu_types.Format
	name  string
}{
	{textures.TextureInputTypeR8, gpu_types.FormatR8Unorm, "r8"},
	{textures.TextureInputTypeRg8, gpu_types.FormatR8g8Unorm, "rg8"},
	{textures.TextureInputTypeRgba8, gpu_types.FormatR8g8b8a8Unorm, "rgba8"},
	{textures.TextureInputTypeR16F, gpu_types.FormatR16Sfloat, "r16f"},
	{textures.TextureInputTypeRg16F, gpu_types.FormatR16g16Sfloat, "rg16f"},
	{textures.TextureInputTypeRgba16F, gpu_types.FormatR16g16b16a16Sfloat, "rgba16f"},
	{textures.TextureInputTypeRgba32F, gpu_types.FormatR32g32b32a32Sfloat, "rgba32f"},
}

func bakedGPUFormat(d *textures.TextureData) (gpu_types.Format, error) {
	for _, f := range bakedGPUFormats {
		if d.InternalFormat == f.input && len(d.Mem) == d.Width*d.Height*textureReadBytesPerPixel(f.gpu) {
			return f.gpu, nil
		}
	}
	return 0, errors.New("invalid baked texture upload layout")
}

// Texture.Filter retains the requested filter for cache lookups. Resolve its
// device fallback identically on initial upload and subsequent mip rebuilds.
func supportedTextureFilter(filter gpu_types.Filter, features gpu_types.FormatFeatureFlags) gpu_types.Filter {
	if filter == gpu_types.FilterLinear && features&gpu_types.FormatFeatureSampledImageFilterLinearBit == 0 {
		return gpu_types.FilterNearest
	}
	return filter
}

func (g *GPUDevice) setupTextureImpl(texture *Texture, data *textures.TextureData, batch *TextureUploadBatch) error {
	defer tracing.NewRegion("GPUDevice.setupTextureImpl").End()
	width := max(data.Width, texture.Width)
	height := max(data.Height, texture.Height)
	if texture.TextureId.IsValid() {
		return errors.New("texture already has a live image")
	}
	if batch != nil && (batch.device != g || batch.cmd == nil) {
		return errors.New("invalid texture upload batch")
	}
	format := gpu_types.FormatR8g8b8a8Srgb
	baked := data.InputType == textures.FileFormatKTX
	switch data.InternalFormat {
	case textures.TextureInputTypeR8, textures.TextureInputTypeRg8, textures.TextureInputTypeR16F,
		textures.TextureInputTypeRg16F, textures.TextureInputTypeRgba16F, textures.TextureInputTypeRgba32F:
		baked = true
	case textures.TextureInputTypeRgba8:
		switch data.Format {
		case textures.TextureColorFormatRgbaSrgb:
			format = gpu_types.FormatR8g8b8a8Srgb
		case textures.TextureColorFormatRgbaUnorm:
			format = gpu_types.FormatR8g8b8a8Unorm
		}
	case textures.TextureInputTypeRgb8:
		switch data.Format {
		case textures.TextureColorFormatRgbSrgb:
			format = gpu_types.FormatR8g8b8Srgb
		case textures.TextureColorFormatRgbUnorm:
			format = gpu_types.FormatR8g8b8Unorm
		}
	case textures.TextureInputTypeCompressedRgbaAstc4x4:
		format = gpu_types.FormatAstc4x4SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc5x4:
		format = gpu_types.FormatAstc5x4SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc5x5:
		format = gpu_types.FormatAstc5x5SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc6x5:
		format = gpu_types.FormatAstc6x5SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc6x6:
		format = gpu_types.FormatAstc6x6SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc8x5:
		format = gpu_types.FormatAstc8x5SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc8x6:
		format = gpu_types.FormatAstc8x6SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc8x8:
		format = gpu_types.FormatAstc8x8SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc10x5:
		format = gpu_types.FormatAstc10x5SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc10x6:
		format = gpu_types.FormatAstc10x6SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc10x8:
		format = gpu_types.FormatAstc10x8SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc10x10:
		format = gpu_types.FormatAstc10x10SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc12x10:
		format = gpu_types.FormatAstc12x10SrgbBlock
	case textures.TextureInputTypeCompressedRgbaAstc12x12:
		format = gpu_types.FormatAstc12x12SrgbBlock
	case textures.TextureInputTypeLuminance:
		panic("Luminance textures are not supported")
	}
	filter := gpu_types.FilterLinear
	switch texture.Filter {
	case textures.TextureFilterLinear:
		filter = gpu_types.FilterLinear
	case textures.TextureFilterNearest:
		filter = gpu_types.FilterNearest
	}
	tile := gpu_types.ImageTilingOptimal
	use := gpu_types.ImageUsageTransferSrcBit | gpu_types.ImageUsageTransferDstBit | gpu_types.ImageUsageSampledBit
	props := gpu_types.MemoryPropertyDeviceLocalBit
	mip := texture.MipLevels
	if mip <= 0 {
		w, h := float32(width), float32(height)
		mip = uint32(matrix.Floor(matrix.Log2(max(w, h)))) + 1
	}
	if baked {
		if width != data.Width || height != data.Height || width <= 0 || height <= 0 {
			return errors.New("baked texture dimensions do not match payload")
		}
		var err error
		format, err = bakedGPUFormat(data)
		if err != nil {
			return err
		}
		features := g.PhysicalDevice.FormatProperties(format).OptimalTilingFeatures
		if features&gpu_types.FormatFeatureSampledImageBit == 0 {
			return fmt.Errorf("device cannot sample baked texture format %v", format)
		}
		// Float32 filtering and blit support are optional on some devices.
		// Preserve authored precision even when a full mip chain isn't possible.
		if supported := supportedTextureFilter(filter, features); supported != filter {
			filter = supported
			slog.Warn("Baked texture format requires nearest filtering on this device", "format", format)
		}
		const blit = gpu_types.FormatFeatureBlitSrcBit | gpu_types.FormatFeatureBlitDstBit
		if mip > 1 && features&blit != blit {
			mip = 1
			slog.Warn("Baked texture format doesn't support mip generation on this device", "format", format)
		}
	}
	layerCount := uintptr(1)
	flags := gpu_types.ImageCreateFlags(0)
	// TODO:  Deal with cube maps the correct way
	if data.Dimensions == textures.TextureDimensionsCube {
		layerCount = 6
		flags = gpu_types.ImageCreateCubeCompatibleBit
	}
	memLen := uintptr(len(data.Mem)) * layerCount
	stagingBuffer, stagingBufferMemory, err := g.CreateBuffer(
		memLen, gpu_types.BufferUsageTransferSrcBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		return err
	}
	cleanupStaging := func() {
		g.DestroyBuffer(stagingBuffer)
		g.LogicalDevice.dbg.remove(stagingBuffer.Handle)
		g.FreeMemory(stagingBufferMemory)
		g.LogicalDevice.dbg.remove(stagingBufferMemory.Handle)
	}
	var stageData unsafe.Pointer
	err = g.MapMemory(stagingBufferMemory, 0, memLen, 0, &stageData)
	if err != nil {
		cleanupStaging()
		return err
	}
	offset := uintptr(0)
	// TODO:  This is just copying the same texture over and over, it needs to be fixed
	for range layerCount {
		// TODO:  the /layerCount is due to the above todo for this just copying same image
		g.Memcopy(unsafe.Pointer(uintptr(stageData)+offset), data.Mem[:memLen/layerCount])
		offset += uintptr(memLen / layerCount)
	}
	g.UnmapMemory(stagingBufferMemory)
	// TODO:  Provide the desired sample as part of texture data?
	var id TextureId
	err = g.CreateImage(&id, props, GPUImageCreateRequest{
		ImageType:   imageTypeFromDimensions(data),
		Extent:      matrix.Vec3i{int32(width), int32(height), 1},
		MipLevels:   uint32(mip),
		ArrayLayers: uint32(layerCount),
		Format:      format,
		Tiling:      tile,
		Usage:       use,
		Samples:     gpu_types.SampleCount1Bit,
		Flags:       flags,
	})
	if err != nil {
		cleanupStaging()
		return err
	}
	id.LayerCount = int(layerCount)
	cmd := (*CommandRecorder)(nil)
	if batch != nil {
		cmd = batch.cmd
	} else {
		cmd = g.beginSingleTimeCommands()
	}
	g.TransitionImageLayout(&id,
		gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit,
		gpu_types.AccessTransferWriteBit, cmd)
	g.copyBufferToImageWithCommand(cmd, stagingBuffer, id.Image,
		uint32(width), uint32(height), int(layerCount))
	err = g.generateMipMapsWithCommand(cmd, &id, format,
		uint32(width), uint32(height), uint32(mip), filter)
	if batch != nil {
		batch.DeferCleanup(cleanupStaging)
	} else {
		if submit := g.endSingleTimeCommands(cmd); submit != nil {
			err = submit
		}
		cleanupStaging()
	}
	var components vk.ComponentMapping
	gray := data.Format == textures.TextureColorFormatLuminance
	if gray {
		components.G, components.B = vulkan_const.ComponentSwizzleR, vulkan_const.ComponentSwizzleR
	}
	if err == nil {
		err = g.LogicalDevice.createMappedImageView(&id,
			gpu_types.ImageAspectColorBit, viewTypeFromDimensions(data), components)
	}
	if err == nil {
		id.Sampler, err = g.CreateTextureSampler(mip, filter)
	}
	if err != nil {
		// A batched copy may still reference this unpublished destination.
		if batch != nil {
			batch.DeferCleanup(func() { g.LogicalDevice.freeTextureImpl(&id) })
		} else {
			g.LogicalDevice.freeTextureImpl(&id)
		}
		return err
	}
	u := textureUpload{texture: texture, generation: texture.uploadGeneration, id: id, gray: gray}
	u.uniform = g.uniformTextureMap(data, &id)
	g.captureMaterialTexels(texture, data, id)
	u.image, u.mask = g.rayTextureInputs(data, width, height)
	if batch != nil {
		batch.uploads = append(batch.uploads, u)
	} else {
		u.adopt(g)
	}
	return nil
}

func (g *GPUDevice) generateMipMapsImpl(texId *TextureId, imageFormat gpu_types.Format, texWidth, texHeight, mipLevels uint32, filter gpu_types.Filter) error {
	defer tracing.NewRegion("GPUDevice.generateMipMapsImpl").End()
	cmd := g.beginSingleTimeCommands()
	defer g.endSingleTimeCommands(cmd)
	return g.generateMipMapsWithCommand(cmd, texId, imageFormat, texWidth, texHeight, mipLevels, filter)
}

func (g *GPUDevice) generateMipMapsWithCommand(cmd *CommandRecorder, texId *TextureId, imageFormat gpu_types.Format, texWidth, texHeight, mipLevels uint32, filter gpu_types.Filter) error {
	defer tracing.NewRegion("GPUDevice.generateMipMapsWithCommand").End()
	if mipLevels > 1 {
		features := g.PhysicalDevice.FormatProperties(imageFormat).OptimalTilingFeatures
		const blit = gpu_types.FormatFeatureBlitSrcBit | gpu_types.FormatFeatureBlitDstBit
		if features&blit != blit {
			return fmt.Errorf("texture format %v does not support mip blits", imageFormat)
		}
		filter = supportedTextureFilter(filter, features)
	}
	// Graphs can also sample these textures for vertex displacement and compute.
	const consumers = vk.PipelineStageFlags(vulkan_const.PipelineStageVertexShaderBit |
		vulkan_const.PipelineStageFragmentShaderBit | vulkan_const.PipelineStageComputeShaderBit)
	barrier := vk.ImageMemoryBarrier{
		SType:               vulkan_const.StructureTypeImageMemoryBarrier,
		Image:               vk.Image(texId.Image.Handle),
		SrcQueueFamilyIndex: vulkan_const.QueueFamilyIgnored,
		DstQueueFamilyIndex: vulkan_const.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{
			AspectMask:     vk.ImageAspectFlags(vulkan_const.ImageAspectColorBit),
			BaseArrayLayer: 0,
			LayerCount:     uint32(texId.LayerCount),
			LevelCount:     1,
		},
	}
	mipWidth := texWidth
	mipHeight := texHeight
	for i := uint32(1); i < mipLevels; i++ {
		barrier.SubresourceRange.BaseMipLevel = i - 1
		barrier.OldLayout = vulkan_const.ImageLayoutTransferDstOptimal
		barrier.NewLayout = vulkan_const.ImageLayoutTransferSrcOptimal
		barrier.SrcAccessMask = vk.AccessFlags(vulkan_const.AccessTransferWriteBit)
		barrier.DstAccessMask = vk.AccessFlags(vulkan_const.AccessTransferReadBit)
		vk.CmdPipelineBarrier(cmd.buffer, vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit),
			vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit), 0, 0, nil, 0, nil, 1, &barrier)
		blit := vk.ImageBlit{}
		blit.SrcOffsets[0] = vk.Offset3D{X: 0, Y: 0, Z: 0}
		blit.SrcOffsets[1] = vk.Offset3D{X: int32(mipWidth), Y: int32(mipHeight), Z: 1}
		blit.SrcSubresource.AspectMask = vk.ImageAspectFlags(vulkan_const.ImageAspectColorBit)
		blit.SrcSubresource.MipLevel = i - 1
		blit.SrcSubresource.BaseArrayLayer = 0
		blit.SrcSubresource.LayerCount = uint32(texId.LayerCount)
		blit.DstOffsets[0] = vk.Offset3D{X: 0, Y: 0, Z: 0}
		blit.DstOffsets[1] = vk.Offset3D{X: 1, Y: 1, Z: 1}
		if mipWidth > 1 {
			blit.DstOffsets[1].X = int32(mipWidth / 2)
		}
		if mipHeight > 1 {
			blit.DstOffsets[1].Y = int32(mipHeight / 2)
		}
		blit.DstSubresource.AspectMask = vk.ImageAspectFlags(vulkan_const.ImageAspectColorBit)
		blit.DstSubresource.MipLevel = i
		blit.DstSubresource.BaseArrayLayer = 0
		blit.DstSubresource.LayerCount = uint32(texId.LayerCount)
		vk.CmdBlitImage(cmd.buffer, vk.Image(texId.Image.Handle),
			vulkan_const.ImageLayoutTransferSrcOptimal,
			vk.Image(texId.Image.Handle),
			vulkan_const.ImageLayoutTransferDstOptimal,
			1, &blit, filter.ToVulkan())
		barrier.OldLayout = vulkan_const.ImageLayoutTransferSrcOptimal
		barrier.NewLayout = vulkan_const.ImageLayoutShaderReadOnlyOptimal
		barrier.SrcAccessMask = vk.AccessFlags(vulkan_const.AccessTransferReadBit)
		barrier.DstAccessMask = vk.AccessFlags(vulkan_const.AccessShaderReadBit)
		vk.CmdPipelineBarrier(cmd.buffer, vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit),
			consumers, 0, 0, nil, 0, nil, 1, &barrier)
		if mipWidth > 1 {
			mipWidth /= 2
		}
		if mipHeight > 1 {
			mipHeight /= 2
		}
	}
	barrier.SubresourceRange.BaseMipLevel = mipLevels - 1
	barrier.OldLayout = vulkan_const.ImageLayoutTransferDstOptimal
	barrier.NewLayout = vulkan_const.ImageLayoutShaderReadOnlyOptimal
	barrier.SrcAccessMask = vk.AccessFlags(vulkan_const.AccessTransferWriteBit)
	barrier.DstAccessMask = vk.AccessFlags(vulkan_const.AccessShaderReadBit)
	vk.CmdPipelineBarrier(cmd.buffer, vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit),
		consumers, 0, 0, nil, 0, nil, 1, &barrier)
	texId.Layout.FromVulkan(barrier.NewLayout)
	texId.Access = gpu_types.AccessShaderReadBit
	return nil
}

func textureReadBytesPerPixel(format gpu_types.Format) int {
	switch format {
	case gpu_types.FormatR8Unorm, gpu_types.FormatR8Snorm, gpu_types.FormatR8Uscaled,
		gpu_types.FormatR8Sscaled, gpu_types.FormatR8Uint, gpu_types.FormatR8Sint,
		gpu_types.FormatR8Srgb:
		return 1
	case gpu_types.FormatR16Unorm, gpu_types.FormatR16Snorm, gpu_types.FormatR16Uscaled,
		gpu_types.FormatR16Sscaled, gpu_types.FormatR16Uint, gpu_types.FormatR16Sint,
		gpu_types.FormatR16Sfloat, gpu_types.FormatR8g8Unorm, gpu_types.FormatR8g8Snorm,
		gpu_types.FormatR8g8Uscaled, gpu_types.FormatR8g8Sscaled, gpu_types.FormatR8g8Uint,
		gpu_types.FormatR8g8Sint, gpu_types.FormatR8g8Srgb:
		return 2
	case gpu_types.FormatR8g8b8Unorm, gpu_types.FormatR8g8b8Snorm,
		gpu_types.FormatR8g8b8Uscaled, gpu_types.FormatR8g8b8Sscaled,
		gpu_types.FormatR8g8b8Uint, gpu_types.FormatR8g8b8Sint,
		gpu_types.FormatR8g8b8Srgb, gpu_types.FormatB8g8r8Unorm,
		gpu_types.FormatB8g8r8Snorm, gpu_types.FormatB8g8r8Uscaled,
		gpu_types.FormatB8g8r8Sscaled, gpu_types.FormatB8g8r8Uint,
		gpu_types.FormatB8g8r8Sint, gpu_types.FormatB8g8r8Srgb:
		return 3
	case gpu_types.FormatR32Uint, gpu_types.FormatR32Sint, gpu_types.FormatR32Sfloat,
		gpu_types.FormatR16g16Unorm, gpu_types.FormatR16g16Snorm,
		gpu_types.FormatR16g16Uscaled, gpu_types.FormatR16g16Sscaled,
		gpu_types.FormatR16g16Uint, gpu_types.FormatR16g16Sint,
		gpu_types.FormatR16g16Sfloat, gpu_types.FormatR8g8b8a8Unorm,
		gpu_types.FormatR8g8b8a8Snorm, gpu_types.FormatR8g8b8a8Uscaled,
		gpu_types.FormatR8g8b8a8Sscaled, gpu_types.FormatR8g8b8a8Uint,
		gpu_types.FormatR8g8b8a8Sint, gpu_types.FormatR8g8b8a8Srgb,
		gpu_types.FormatB8g8r8a8Unorm, gpu_types.FormatB8g8r8a8Snorm,
		gpu_types.FormatB8g8r8a8Uscaled, gpu_types.FormatB8g8r8a8Sscaled,
		gpu_types.FormatB8g8r8a8Uint, gpu_types.FormatB8g8r8a8Sint,
		gpu_types.FormatB8g8r8a8Srgb, gpu_types.FormatA8b8g8r8UnormPack32,
		gpu_types.FormatA8b8g8r8SnormPack32, gpu_types.FormatA8b8g8r8UscaledPack32,
		gpu_types.FormatA8b8g8r8SscaledPack32, gpu_types.FormatA8b8g8r8UintPack32,
		gpu_types.FormatA8b8g8r8SintPack32, gpu_types.FormatA8b8g8r8SrgbPack32,
		gpu_types.FormatA2r10g10b10UnormPack32, gpu_types.FormatA2r10g10b10SnormPack32,
		gpu_types.FormatA2r10g10b10UscaledPack32, gpu_types.FormatA2r10g10b10SscaledPack32,
		gpu_types.FormatA2r10g10b10UintPack32, gpu_types.FormatA2r10g10b10SintPack32,
		gpu_types.FormatA2b10g10r10UnormPack32, gpu_types.FormatA2b10g10r10SnormPack32,
		gpu_types.FormatA2b10g10r10UscaledPack32, gpu_types.FormatA2b10g10r10SscaledPack32,
		gpu_types.FormatA2b10g10r10UintPack32, gpu_types.FormatA2b10g10r10SintPack32,
		gpu_types.FormatB10g11r11UfloatPack32, gpu_types.FormatE5b9g9r9UfloatPack32:
		return 4
	case gpu_types.FormatR16g16b16Unorm, gpu_types.FormatR16g16b16Snorm,
		gpu_types.FormatR16g16b16Uscaled, gpu_types.FormatR16g16b16Sscaled,
		gpu_types.FormatR16g16b16Uint, gpu_types.FormatR16g16b16Sint,
		gpu_types.FormatR16g16b16Sfloat:
		return 6
	case gpu_types.FormatR32g32Uint, gpu_types.FormatR32g32Sint, gpu_types.FormatR32g32Sfloat,
		gpu_types.FormatR16g16b16a16Unorm, gpu_types.FormatR16g16b16a16Snorm,
		gpu_types.FormatR16g16b16a16Uscaled, gpu_types.FormatR16g16b16a16Sscaled,
		gpu_types.FormatR16g16b16a16Uint, gpu_types.FormatR16g16b16a16Sint,
		gpu_types.FormatR16g16b16a16Sfloat, gpu_types.FormatR64Uint,
		gpu_types.FormatR64Sint, gpu_types.FormatR64Sfloat:
		return 8
	case gpu_types.FormatR32g32b32Uint, gpu_types.FormatR32g32b32Sint,
		gpu_types.FormatR32g32b32Sfloat:
		return 12
	case gpu_types.FormatR32g32b32a32Uint, gpu_types.FormatR32g32b32a32Sint,
		gpu_types.FormatR32g32b32a32Sfloat, gpu_types.FormatR64g64Uint,
		gpu_types.FormatR64g64Sint, gpu_types.FormatR64g64Sfloat:
		return 16
	case gpu_types.FormatR64g64b64Uint, gpu_types.FormatR64g64b64Sint,
		gpu_types.FormatR64g64b64Sfloat:
		return 24
	case gpu_types.FormatR64g64b64a64Uint, gpu_types.FormatR64g64b64a64Sint,
		gpu_types.FormatR64g64b64a64Sfloat:
		return 32
	default:
		return BytesInPixel
	}
}

func clampTextureReadRegion(id *TextureId, rect matrix.Vec4i) (matrix.Vec4i, error) {
	if id == nil {
		return matrix.Vec4i{}, errors.New("texture id is nil")
	}
	if id.Width <= 0 || id.Height <= 0 {
		return matrix.Vec4i{}, fmt.Errorf("texture has invalid dimensions %dx%d", id.Width, id.Height)
	}
	x := int(rect.X())
	y := int(rect.Y())
	w := int(rect.Width())
	h := int(rect.Height())
	if w <= 0 || h <= 0 {
		return matrix.Vec4i{}, fmt.Errorf("read region must have positive size, got %dx%d", w, h)
	}
	x2 := x + w
	y2 := y + h
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x2 > id.Width {
		x2 = id.Width
	}
	if y2 > id.Height {
		y2 = id.Height
	}
	if x >= x2 || y >= y2 {
		return matrix.Vec4i{}, fmt.Errorf("read region is outside texture bounds %dx%d", id.Width, id.Height)
	}
	return matrix.Vec4i{int32(x), int32(y), int32(x2 - x), int32(y2 - y)}, nil
}

func textureReadRegionBufferSize(id *TextureId, rect matrix.Vec4i) (matrix.Vec4i, uintptr, error) {
	rect, err := clampTextureReadRegion(id, rect)
	if err != nil {
		return matrix.Vec4i{}, 0, err
	}
	size := uintptr(rect.Width()) * uintptr(rect.Height()) * uintptr(textureReadBytesPerPixel(id.Format))
	return rect, size, nil
}

func textureReadFullBufferSize(id *TextureId) (matrix.Vec4i, uintptr, error) {
	if id == nil {
		return matrix.Vec4i{}, 0, errors.New("texture id is nil")
	}
	rect := matrix.Vec4i{0, 0, int32(id.Width), int32(id.Height)}
	return textureReadRegionBufferSize(id, rect)
}

func (g *GPUDevice) textureReadImpl(id *TextureId) ([]byte, error) {
	defer tracing.NewRegion("GPUDevice.textureReadImpl").End()
	rect, size, err := textureReadFullBufferSize(id)
	if err != nil {
		return []byte{}, err
	}
	return g.readTextureBytes(id, rect, size)
}

func (g *GPUDevice) textureReadRegionImpl(id *TextureId, rect matrix.Vec4i) ([]byte, error) {
	defer tracing.NewRegion("GPUDevice.textureReadRegionImpl").End()
	rect, size, err := textureReadRegionBufferSize(id, rect)
	if err != nil {
		return []byte{}, err
	}
	return g.readTextureBytes(id, rect, size)
}

// Record both transitions around the copy in one submission. A private
// image state keeps the owner's layout intact even if submission fails.
func submitTextureRead(id TextureId, transition func(*TextureId, gpu_types.ImageLayout, gpu_types.AccessFlags),
	copyToHost func(vk.PipelineStageFlags, vk.PipelineStageFlags, *vk.MemoryBarrier), submit func() error) error {
	layout, access := id.Layout, id.Access
	const src = gpu_types.ImageLayoutTransferSrcOptimal
	if layout != src {
		transition(&id, src, gpu_types.AccessTransferReadBit)
	}
	// A fence orders host access but does not make device writes available
	// to the host domain. Coherent memory only avoids an explicit invalidate.
	barrier := vk.MemoryBarrier{
		SType:         vulkan_const.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vulkan_const.AccessTransferWriteBit),
		DstAccessMask: vk.AccessFlags(vulkan_const.AccessHostReadBit),
	}
	copyToHost(vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit), vk.PipelineStageFlags(vulkan_const.PipelineStageHostBit), &barrier)
	if layout != src {
		transition(&id, layout, access)
	}
	return submit()
}

func (g *GPUDevice) readTextureBytes(id *TextureId, rect matrix.Vec4i, bufferSize uintptr) ([]byte, error) {
	g.flushPendingImageWritesSync()
	if id.Layout == gpu_types.ImageLayoutUndefined || id.Layout == gpu_types.ImageLayoutPreinitialized {
		return nil, errors.New("cannot read a texture before its initial layout transition")
	}
	width, height := int(rect.Width()), int(rect.Height())
	stagingBuf, stagingMem, err := g.CreateBuffer(bufferSize,
		gpu_types.BufferUsageTransferDstBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		return nil, fmt.Errorf("create texture read staging buffer: %w", err)
	}
	defer g.FreeMemory(stagingMem)
	defer g.DestroyBuffer(stagingBuf)
	cmd := g.beginSingleTimeCommands()
	region := vk.BufferImageCopy{
		BufferOffset:      0,
		BufferRowLength:   0,
		BufferImageHeight: 0,
		ImageSubresource: vk.ImageSubresourceLayers{
			AspectMask:     vk.ImageAspectFlags(vulkan_const.ImageAspectColorBit),
			MipLevel:       0,
			BaseArrayLayer: 0,
			LayerCount:     1,
		},
		ImageOffset: vk.Offset3D{X: rect.X(), Y: rect.Y(), Z: 0},
		ImageExtent: vk.Extent3D{
			Width:  uint32(width),
			Height: uint32(height),
			Depth:  1,
		},
	}
	err = submitTextureRead(*id, func(state *TextureId, layout gpu_types.ImageLayout, access gpu_types.AccessFlags) {
		g.TransitionImageLayout(state, layout, gpu_types.ImageAspectColorBit, access, cmd)
	}, func(src, dst vk.PipelineStageFlags, barrier *vk.MemoryBarrier) {
		vk.CmdCopyImageToBuffer(cmd.buffer, vk.Image(id.Image.Handle),
			vulkan_const.ImageLayoutTransferSrcOptimal, vk.Buffer(stagingBuf.Handle), 1, &region)
		vk.CmdPipelineBarrier(cmd.buffer, src, dst, 0, 1, barrier, 0, nil, 0, nil)
	}, func() error { return g.endSingleTimeCommands(cmd) })
	if err != nil {
		return nil, fmt.Errorf("submit texture read: %w", err)
	}
	var mapped unsafe.Pointer
	if err = g.MapMemory(stagingMem, 0, bufferSize, 0, &mapped); err != nil {
		return nil, fmt.Errorf("map texture read staging memory: %w", err)
	}
	defer g.UnmapMemory(stagingMem)
	data := make([]byte, bufferSize)
	copy(data, unsafe.Slice((*byte)(mapped), bufferSize))
	return data, nil
}

func texturePixelColor(texture *Texture, raw []byte) matrix.Color {
	for _, f := range bakedGPUFormats {
		if texture.Format == f.gpu {
			p := textures.BakedPixel(f.name, raw)
			if texture.grayView {
				p[1], p[2] = p[0], p[0]
			}
			return matrix.Color{float32(p[0]), float32(p[1]), float32(p[2]), float32(p[3])}
		}
	}
	var pixel matrix.Color
	for i := range min(len(raw), 4) {
		pixel[i] = float32(raw[i]) / 255
	}
	return pixel
}

func (g *GPUDevice) textureWritePixelsImpl(texture *Texture, requests []GPUImageWriteRequest) error {
	defer tracing.NewRegion("GPUDevice.textureWritePixelsImpl").End()
	return g.queueTextureWritePixels(texture, requests)
}
