// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const (
	chartTexelLimit    = 131072
	pieceTexelLimit    = 1024 * 512
	chartImageFeatures = gpu_types.FormatFeatureSampledImageBit |
		gpu_types.FormatFeatureSampledImageFilterLinearBit | gpu_types.FormatFeatureTransferDstBit
)

func chartImageRequest(width, height int, pixels []byte, limit uint32) (GPUImageCreateRequest, error) {
	return chartRequest(width, height, pixels, limit, false)
}

func chartRequest(width, height int, pixels []byte, limit uint32, compute bool) (GPUImageCreateRequest, error) {
	return atlasRequest(width, height, pixels, limit, compute, chartTexelLimit)
}

func atlasRequest(width, height int, pixels []byte, limit uint32, compute bool, capacity int) (GPUImageCreateRequest, error) {
	if width <= 0 || height <= 0 || width > capacity/height ||
		uint32(max(width, height)) > limit || (compute && pixels != nil) || (!compute && len(pixels) != width*height*8) {
		return GPUImageCreateRequest{}, errors.New("invalid RGBA16F chart atlas size")
	}
	// Input is tightly packed little-endian binary16. Never publish a NaN
	// or infinity into an atlas where filtering could spread it to neighbors.
	for i := 0; i < len(pixels); i += 2 {
		v := binary.LittleEndian.Uint16(pixels[i:])
		if v&0x7c00 == 0x7c00 {
			return GPUImageCreateRequest{}, errors.New("non-finite chart atlas value")
		}
		if i%8 != 6 && v > 0x8000 {
			return GPUImageCreateRequest{}, errors.New("negative chart irradiance")
		}
	}
	return GPUImageCreateRequest{
		ImageType: gpu_types.ImageType2d,
		Extent:    matrix.Vec3i{int32(width), int32(height), 1},
		MipLevels: 1, ArrayLayers: 1, Samples: gpu_types.SampleCount1Bit,
		Format: gpu_types.FormatR16g16b16a16Sfloat,
		Tiling: gpu_types.ImageTilingOptimal,
		Usage:  gpu_types.ImageUsageSampledBit | gpu_types.ImageUsageTransferDstBit,
	}, nil
}

func chartSamplerInfo() vk.SamplerCreateInfo {
	// The shader also clamps to the chart's extreme texel centers. The
	// atlas-wide address mode alone cannot protect adjacent allocations.
	return vk.SamplerCreateInfo{
		SType:     vc.StructureTypeSamplerCreateInfo,
		MinFilter: vc.FilterLinear, MagFilter: vc.FilterLinear,
		MipmapMode: vc.SamplerMipmapModeNearest,
		MinLod:     0, MaxLod: 0, AnisotropyEnable: vc.False,
		AddressModeU: vc.SamplerAddressModeClampToEdge,
		AddressModeV: vc.SamplerAddressModeClampToEdge,
		AddressModeW: vc.SamplerAddressModeClampToEdge,
	}
}

func chartAllocationBytes(image, buffer uint64) (int, error) {
	if image == 0 || buffer == 0 || image > math.MaxInt || buffer > math.MaxInt-image {
		return 0, errors.New("invalid chart image or staging allocation size")
	}
	return int(image + buffer), nil
}

// newChartTexture runs on the render thread before recording consumers.
// The caller owns pixels and any previous image. The returned byte count
// charges the new image and its transient staging allocation, including
// Vulkan padding. It excludes opaque driver objects and caller-owned data.
func (g *GPUDevice) newChartTexture(width, height int, pixels []byte) (*TextureId, int, error) {
	return g.uploadChartTexture(width, height, pixels, nil)
}

func (g *GPUDevice) uploadChartTexture(width, height int, pixels []byte, input *chartPublication) (*TextureId, int, error) {
	return g.uploadAtlasTexture(width, height, pixels, input, chartTexelLimit)
}

func (g *GPUDevice) uploadAtlasTexture(width, height int, pixels []byte, input *chartPublication, capacity int) (*TextureId, int, error) {
	if g == nil || g.LogicalDevice.backend != nil || !g.LogicalDevice.IsValid() ||
		g.PhysicalDevice.handle == nil || g.LogicalDevice.graphicsQueue == nil || g.Painter.cleanupClosed {
		return nil, 0, errors.New("chart atlas requires an active Vulkan graphics queue")
	}
	req, err := atlasRequest(width, height, pixels, g.PhysicalDevice.Properties.Limits.MaxImageDimension2D, input != nil, capacity)
	if err != nil {
		return nil, 0, err
	}
	if g.PhysicalDevice.FormatProperties(req.Format).OptimalTilingFeatures&chartImageFeatures != chartImageFeatures {
		return nil, 0, errors.New("RGBA16F chart transfer and linear sampling unsupported")
	}
	usage := gpu_types.BufferUsageFlags(gpu_types.BufferUsageTransferSrcBit)
	sizeBytes := width * height * 8
	if input != nil {
		pd := &g.PhysicalDevice
		if err = input.validate(width*height, pd.FindGraphicsFamiliy().IsCompute, pd.Properties.Limits); err != nil {
			return nil, 0, err
		}
		sizeBytes += input.bytes()
		usage |= gpu_types.BufferUsageStorageBufferBit
	}
	id := new(TextureId)
	if err = g.CreateImage(id, gpu_types.MemoryPropertyDeviceLocalBit, req); err != nil {
		return nil, 0, err
	}
	if surfacePeakEnabled {
		surfacePeakOwned(g, id.Memory, uint64(g.LogicalDevice.ImageMemoryRequirements(id.Image).Size), "atlas")
	}
	var publisher chartPublisher
	var staging *geometryBlock
	var cmd CommandRecorder
	submitted := false
	releaseUpload := func() {
		if cmd.buffer != vk.NullCommandBuffer {
			cmd.Destroy(g)
		}
		publisher.release(g)
		if staging != nil {
			staging.destroy(g)
		}
	}
	defer func() {
		if !submitted {
			releaseUpload()
			g.releaseChartTexture(id, false)
		}
	}()
	ld := &g.LogicalDevice
	device := vk.Device(ld.Handle)
	if err = ld.CreateImageView(id, gpu_types.ImageAspectColorBit, gpu_types.ImageViewType2d); err != nil {
		return nil, 0, err
	}
	info := chartSamplerInfo()
	var sampler vk.Sampler
	if res := vk.CreateSampler(device, &info, nil, &sampler); res != vc.Success || sampler == vk.NullSampler {
		return nil, 0, fmt.Errorf("create chart sampler: %d", res)
	}
	id.Sampler.Handle = unsafe.Pointer(sampler)
	ld.dbg.track(id.Sampler.Handle)

	staging = newGeometryBlock(g, sizeBytes, usage)
	if staging == nil {
		return nil, 0, errors.New("chart staging allocation failed")
	}
	var bufferReq vk.MemoryRequirements
	vk.GetBufferMemoryRequirements(device, vk.Buffer(staging.buffer.Handle), &bufferReq)
	if surfacePeakEnabled {
		surfacePeakOwned(g, staging.memory, uint64(bufferReq.Size), "upload")
	}
	size, err := chartAllocationBytes(uint64(ld.ImageMemoryRequirements(id.Image).Size), uint64(bufferReq.Size))
	if err != nil {
		return nil, 0, err
	}
	if input == nil {
		copy(staging.mapped, pixels)
	} else {
		input.encode(staging.mapped[width*height*8:])
	}
	cmd, err = NewCommandRecorder(g)
	if err != nil {
		return nil, 0, err
	}
	if res := vk.BeginCommandBuffer(cmd.buffer, &primaryBeginInfo); res != vc.Success {
		return nil, 0, fmt.Errorf("begin chart upload: %d", res)
	}
	if input != nil {
		if err = publisher.record(g, cmd.buffer, staging, uint32(width*height)); err != nil {
			return nil, 0, err
		}
	}
	g.TransitionImageLayout(id, gpu_types.ImageLayoutTransferDstOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessTransferWriteBit, &cmd)
	g.copyBufferToImageWithCommand(&cmd, staging.buffer, id.Image, uint32(width), uint32(height), 1)
	// Only fragment shaders sample this image. Avoid requiring optional
	// geometry and tessellation stages on mobile graphics queues.
	barrier := cmd.imageBarrier
	barrier.OldLayout, barrier.NewLayout = vc.ImageLayoutTransferDstOptimal, vc.ImageLayoutShaderReadOnlyOptimal
	barrier.SrcAccessMask, barrier.DstAccessMask = vk.AccessFlags(vc.AccessTransferWriteBit), vk.AccessFlags(vc.AccessShaderReadBit)
	vk.CmdPipelineBarrier(cmd.buffer, vk.PipelineStageFlags(vc.PipelineStageTransferBit), vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit),
		0, 0, nil, 0, nil, 1, &barrier)
	if res := vk.EndCommandBuffer(cmd.buffer); res != vc.Success {
		return nil, 0, fmt.Errorf("end chart upload: %d", res)
	}
	// A later graphics submission sees the copy and the transition even
	// when the frame is submitted in the same tick. No host wait or readback.
	submit := vk.SubmitInfo{SType: vc.StructureTypeSubmitInfo, CommandBufferCount: 1, PCommandBuffers: &cmd.buffer}
	if res := vk.QueueSubmit(vk.Queue(ld.graphicsQueue), 1, &submit, cmd.fence); res != vc.Success {
		return nil, 0, fmt.Errorf("submit chart upload: %d", res)
	}
	submitted = true
	id.Layout, id.Access = gpu_types.ImageLayoutShaderReadOnlyOptimal, gpu_types.AccessShaderReadBit
	g.Painter.retireChartResource(func() bool { return g.chartFenceReady(cmd.fence) }, releaseUpload)
	return id, size, nil
}

// The painter polls on the render thread after a frame slot's fence. Its
// closing drain follows WaitForRender, so even pending resources can retire.
func (p *GPUPainter) retireChartResource(ready func() bool, release func()) {
	var poll func()
	poll = func() {
		if p.cleanupClosed || ready() {
			release()
			return
		}
		p.scheduleCleanup(poll)
	}
	if p.cleanupClosed {
		release()
		return
	}
	p.scheduleCleanup(poll)
}

func (g *GPUDevice) chartFenceReady(fence vk.Fence) bool {
	switch res := vk.GetFenceStatus(vk.Device(g.LogicalDevice.Handle), fence); res {
	case vc.Success:
		return true
	case vc.NotReady:
		return false
	default:
		// Match the ordinary upload failure path before freeing resources.
		slog.Error("Chart fence poll failed, waiting for device idle", "result", res)
		g.LogicalDevice.WaitIdle()
		return true
	}
}

// releaseChartTexture transfers ownership from the caller. Immediate
// release is for unsubmitted images and device-idle teardown only.
func (g *GPUDevice) releaseChartTexture(id *TextureId, deferred bool) {
	if id == nil || !id.IsValid() {
		return
	}
	ld := &g.LogicalDevice
	if !deferred {
		ld.freeTextureImpl(id)
		return
	}
	old := *id
	*id = TextureId{}
	g.afterGraphicsReaders(func() { ld.freeTextureImpl(&old) })
}

// Schedule destruction after previously recorded commands reach their
// last reader. The shutdown drain also waits for the device to be idle.
func (g *GPUDevice) afterGraphicsReaders(release func()) {
	ld := &g.LogicalDevice
	device := vk.Device(ld.Handle)
	var fence vk.Fence
	// Insert a marker on the next cleanup drain, after any draws that
	// were recorded but had yet to submit when this image was replaced.
	g.Painter.retireChartResource(func() bool {
		if fence == vk.NullFence {
			info := vk.FenceCreateInfo{SType: vc.StructureTypeFenceCreateInfo}
			var f vk.Fence
			if res := vk.CreateFence(device, &info, nil, &f); res != vc.Success || f == vk.NullFence {
				slog.Error("Graphics retirement fence creation failed, waiting for device idle", "result", res)
				ld.WaitIdle()
				return true
			}
			fence = f
			ld.dbg.track(unsafe.Pointer(fence))
			if res := vk.QueueSubmit(vk.Queue(ld.graphicsQueue), 0, nil, fence); res != vc.Success {
				slog.Error("Graphics retirement submission failed, waiting for device idle", "result", res)
				ld.WaitIdle()
				return true
			}
		}
		return g.chartFenceReady(fence)
	}, func() {
		if fence != vk.NullFence {
			vk.DestroyFence(device, fence, nil)
			ld.dbg.remove(unsafe.Pointer(fence))
		}
		release()
	})
}
