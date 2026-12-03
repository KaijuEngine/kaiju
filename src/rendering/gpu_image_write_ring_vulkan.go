/******************************************************************************/
/* gpu_image_write_ring_vulkan.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"log/slog"
	"unsafe"

	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

const defaultImageWriteRingBytes = uintptr(4 * 1024 * 1024)

type pendingImageWrite struct {
	texture  *Texture
	requests []GPUImageWriteRequest
}

type imageWriteFrameRing struct {
	buffer   gpu_types.Buffer
	memory   gpu_types.DeviceMemory
	capacity uintptr
	cmd      CommandRecorder
}

func (g *GPUDevice) queueTextureWritePixels(texture *Texture, requests []GPUImageWriteRequest) error {
	defer tracing.NewRegion("GPUDevice.queueTextureWritePixels").End()
	if texture == nil || !texture.TextureId.IsValid() || len(requests) == 0 {
		return nil
	}
	bpp := uintptr(textureReadBytesPerPixel(texture.Format))
	if bpp == 0 {
		bpp = BytesInPixel
	}
	totalBytes := uintptr(0)
	validCount := 0
	for i := range requests {
		w := requests[i].Region.Width()
		h := requests[i].Region.Height()
		if w <= 0 || h <= 0 {
			continue
		}
		need := uintptr(w) * uintptr(h) * bpp
		if uintptr(len(requests[i].Pixels)) < need {
			continue
		}
		totalBytes += need
		validCount++
	}
	if totalBytes == 0 || validCount == 0 {
		return nil
	}
	slab := make([]byte, totalBytes)
	cloned := make([]GPUImageWriteRequest, 0, validCount)
	off := uintptr(0)
	for i := range requests {
		w := requests[i].Region.Width()
		h := requests[i].Region.Height()
		if w <= 0 || h <= 0 {
			continue
		}
		need := uintptr(w) * uintptr(h) * bpp
		if uintptr(len(requests[i].Pixels)) < need {
			continue
		}
		dst := slab[off : off+need]
		copy(dst, requests[i].Pixels[:need])
		cloned = append(cloned, GPUImageWriteRequest{
			Region: requests[i].Region,
			Pixels: dst,
		})
		off += need
	}
	for i := range g.pendingImageWrites {
		if g.pendingImageWrites[i].texture == texture {
			g.pendingImageWrites[i].requests = append(g.pendingImageWrites[i].requests, cloned...)
			return nil
		}
	}
	g.pendingImageWrites = append(g.pendingImageWrites, pendingImageWrite{
		texture:  texture,
		requests: cloned,
	})
	return nil
}

func (g *GPUDevice) pendingImageWriteBytes() uintptr {
	total := uintptr(0)
	for i := range g.pendingImageWrites {
		pw := &g.pendingImageWrites[i]
		if pw.texture == nil || !pw.texture.TextureId.IsValid() {
			continue
		}
		for j := range pw.requests {
			total += uintptr(len(pw.requests[j].Pixels))
		}
	}
	return total
}

func (g *GPUDevice) recordPendingImageWrites(frame int) {
	defer tracing.NewRegion("GPUDevice.recordPendingImageWrites").End()
	if len(g.pendingImageWrites) == 0 || frame < 0 || frame >= len(g.imageWriteRing) {
		return
	}
	totalBytes := g.pendingImageWriteBytes()
	if totalBytes == 0 {
		g.pendingImageWrites = g.pendingImageWrites[:0]
		return
	}
	ring := &g.imageWriteRing[frame]
	if !ring.buffer.IsValid() || ring.capacity < totalBytes {
		neededCap := defaultImageWriteRingBytes
		if ring.capacity > neededCap {
			neededCap = ring.capacity
		}
		for neededCap < totalBytes {
			neededCap *= 2
		}
		if ring.buffer.IsValid() {
			g.DestroyBuffer(ring.buffer)
			ring.buffer.Reset()
		}
		if ring.memory.IsValid() {
			g.FreeMemory(ring.memory)
			ring.memory.Reset()
		}
		buf, mem, err := g.CreateBuffer(neededCap,
			gpu_types.BufferUsageTransferSrcBit,
			gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
		if err != nil {
			slog.Error("failed to allocate image write staging ring", "bytes", neededCap, "error", err)
			g.flushPendingImageWritesSync()
			return
		}
		ring.buffer = buf
		ring.memory = mem
		ring.capacity = neededCap
	}
	if ring.cmd.buffer == vk.NullCommandBuffer {
		cmd, err := NewCommandRecorder(g)
		if err != nil {
			slog.Error("failed to allocate image write command recorder", "error", err)
			g.flushPendingImageWritesSync()
			return
		}
		ring.cmd = cmd
	} else {
		if ring.cmd.fence != vk.NullFence {
			f := ring.cmd.fence
			vk.WaitForFences(vk.Device(g.LogicalDevice.Handle), 1, &f, vulkan_const.True, 1e9)
		}
		ring.cmd.Reset()
	}
	var stageData unsafe.Pointer
	if err := g.MapMemory(ring.memory, 0, totalBytes, 0, &stageData); err != nil {
		slog.Error("failed to map image write staging ring", "error", err)
		g.flushPendingImageWritesSync()
		return
	}
	off := uintptr(0)
	for i := range g.pendingImageWrites {
		pw := &g.pendingImageWrites[i]
		if pw.texture == nil || !pw.texture.TextureId.IsValid() {
			continue
		}
		for j := range pw.requests {
			px := pw.requests[j].Pixels
			if len(px) == 0 {
				continue
			}
			g.Memcopy(unsafe.Pointer(uintptr(stageData)+off), px)
			off += uintptr(len(px))
		}
	}
	g.UnmapMemory(ring.memory)

	ring.cmd.Begin()
	g.recordImageWriteCommands(&ring.cmd, ring.buffer, g.pendingImageWrites)
	ring.cmd.End()
	g.Painter.forceQueueCommand(ring.cmd, true)
	g.pendingImageWrites = g.pendingImageWrites[:0]
}

func (g *GPUDevice) recordImageWriteCommands(cmd *CommandRecorder, stagingBuf gpu_types.Buffer, writes []pendingImageWrite) {
	bufOffset := vk.DeviceSize(0)
	for i := range writes {
		pw := &writes[i]
		if pw.texture == nil || !pw.texture.TextureId.IsValid() || len(pw.requests) == 0 {
			continue
		}
		id := &pw.texture.TextureId
		regions := make([]vk.BufferImageCopy, 0, len(pw.requests))
		for j := range pw.requests {
			req := pw.requests[j]
			if len(req.Pixels) == 0 {
				continue
			}
			regions = append(regions, vk.BufferImageCopy{
				BufferOffset:      bufOffset,
				BufferRowLength:   0,
				BufferImageHeight: 0,
				ImageSubresource: vk.ImageSubresourceLayers{
					AspectMask:     vk.ImageAspectFlags(vulkan_const.ImageAspectColorBit),
					MipLevel:       0,
					BaseArrayLayer: 0,
					LayerCount:     1,
				},
				ImageOffset: vk.Offset3D{
					X: req.Region.X(),
					Y: req.Region.Y(),
					Z: 0,
				},
				ImageExtent: vk.Extent3D{
					Width:  uint32(req.Region.Width()),
					Height: uint32(req.Region.Height()),
					Depth:  1,
				},
			})
			bufOffset += vk.DeviceSize(len(req.Pixels))
		}
		if len(regions) == 0 {
			continue
		}
		g.TransitionImageLayout(id, gpu_types.ImageLayoutTransferDstOptimal,
			gpu_types.ImageAspectColorBit, gpu_types.AccessTransferWriteBit, cmd)
		vk.CmdCopyBufferToImage(cmd.buffer, vk.Buffer(stagingBuf.Handle), vk.Image(id.Image.Handle),
			vulkan_const.ImageLayoutTransferDstOptimal, uint32(len(regions)), &regions[0])
		if id.MipLevels > 1 {
			filter := gpu_types.FilterLinear
			if pw.texture.Filter == textures.TextureFilterNearest {
				filter = gpu_types.FilterNearest
			}
			if err := g.generateMipMapsWithCommand(cmd, id, id.Format, uint32(id.Width), uint32(id.Height), id.MipLevels, filter); err == nil {
				id.Access = gpu_types.AccessShaderReadBit
				continue
			}
		}
		g.TransitionImageLayout(id, gpu_types.ImageLayoutShaderReadOnlyOptimal,
			gpu_types.ImageAspectColorBit, gpu_types.AccessShaderReadBit, cmd)
	}
}

func (g *GPUDevice) flushPendingImageWritesSync() {
	defer tracing.NewRegion("GPUDevice.flushPendingImageWritesSync").End()
	if len(g.pendingImageWrites) == 0 {
		return
	}
	totalBytes := g.pendingImageWriteBytes()
	if totalBytes == 0 {
		g.pendingImageWrites = g.pendingImageWrites[:0]
		return
	}
	buf, mem, err := g.CreateBuffer(totalBytes,
		gpu_types.BufferUsageTransferSrcBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		slog.Error("failed to allocate sync image write staging buffer", "error", err)
		g.pendingImageWrites = g.pendingImageWrites[:0]
		return
	}
	defer g.DestroyBuffer(buf)
	defer g.FreeMemory(mem)
	var stageData unsafe.Pointer
	if err = g.MapMemory(mem, 0, totalBytes, 0, &stageData); err != nil {
		slog.Error("failed to map sync image write staging buffer", "error", err)
		g.pendingImageWrites = g.pendingImageWrites[:0]
		return
	}
	off := uintptr(0)
	for i := range g.pendingImageWrites {
		pw := &g.pendingImageWrites[i]
		if pw.texture == nil || !pw.texture.TextureId.IsValid() {
			continue
		}
		for j := range pw.requests {
			px := pw.requests[j].Pixels
			if len(px) == 0 {
				continue
			}
			g.Memcopy(unsafe.Pointer(uintptr(stageData)+off), px)
			off += uintptr(len(px))
		}
	}
	g.UnmapMemory(mem)
	cmd := g.beginSingleTimeCommands()
	g.recordImageWriteCommands(cmd, buf, g.pendingImageWrites)
	g.endSingleTimeCommands(cmd)
	g.pendingImageWrites = g.pendingImageWrites[:0]
}

func (g *GPUDevice) destroyImageWriteRing() {
	defer tracing.NewRegion("GPUDevice.destroyImageWriteRing").End()
	g.pendingImageWrites = nil
	for i := range g.imageWriteRing {
		ring := &g.imageWriteRing[i]
		if ring.cmd.buffer != vk.NullCommandBuffer {
			ring.cmd.Destroy(g)
			ring.cmd = CommandRecorder{}
		}
		if ring.buffer.IsValid() {
			g.DestroyBuffer(ring.buffer)
			ring.buffer.Reset()
		}
		if ring.memory.IsValid() {
			g.FreeMemory(ring.memory)
			ring.memory.Reset()
		}
		ring.capacity = 0
	}
}
