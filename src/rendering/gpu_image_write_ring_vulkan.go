/******************************************************************************/
/* gpu_image_write_ring_vulkan.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"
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
	image    gpu_types.Image
	requests []stagedImageWrite
}

type stagedImageWrite struct {
	GPUImageWriteRequest
	offset uintptr
}

func (w *pendingImageWrite) current() bool {
	// Reloading a texture may replace its size and texel format before the
	// render thread drains this queue. Old pixels belong to the old image.
	return w.texture != nil && w.image.IsValid() && w.texture.Image == w.image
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
	packed := compressedAtlas(texture.atlasFormat)
	totalBytes := uintptr(0)
	cloned := make([]stagedImageWrite, 0, len(requests))
	for i := range requests {
		rect := requests[i].Region
		w, h := rect.Width(), rect.Height()
		if w <= 0 || h <= 0 || rect.X() < 0 || rect.Y() < 0 ||
			int(rect.X()) > texture.Width-int(w) || int(rect.Y()) > texture.Height-int(h) {
			continue
		}
		need := uintptr(w) * uintptr(h) * bpp
		if packed {
			if (rect.X()|rect.Y()|w|h)&3 != 0 {
				return errors.New("unaligned physical atlas copy")
			}
			need = uintptr(textures.BlockBytes(int(w), int(h)))
			if uintptr(len(requests[i].Pixels)) != need {
				return errors.New("invalid physical atlas block data")
			}
		}
		if uintptr(len(requests[i].Pixels)) < need {
			continue
		}
		if n := len(cloned); n > 0 && cloned[n-1].Region == rect {
			cloned[n-1].Pixels = requests[i].Pixels[:need]
			continue
		}
		cloned = append(cloned, stagedImageWrite{GPUImageWriteRequest: GPUImageWriteRequest{
			Region: rect, Pixels: requests[i].Pixels[:need],
		}})
		totalBytes += need
	}
	if totalBytes == 0 {
		return nil
	}
	g.imageWriteMu.Lock()
	defer g.imageWriteMu.Unlock()
	g.rvtRaster.supersede(texture, cloned)
	if texture.rayMask != nil && bpp == 4 && !packed {
		texture.rayMask = texture.rayMask.updated(cloned)
	}
	if texture.rayImage != nil && bpp == 4 && !packed {
		texture.rayImage = texture.rayImage.updated(cloned)
	}
	// Fold consecutive replacements into the last owned payload. Keep
	// intervening writes in order even if they cover only part of a tile.
	var pending *pendingImageWrite
	for i := range g.pendingImageWrites {
		pw := &g.pendingImageWrites[i]
		if pw.texture == texture && pw.current() {
			pending = pw
			break
		}
	}
	if pending != nil {
		last := pending.requests[len(pending.requests)-1]
		if last.Region == cloned[0].Region && len(last.Pixels) == len(cloned[0].Pixels) {
			copy(last.Pixels, cloned[0].Pixels)
			totalBytes -= uintptr(len(last.Pixels))
			cloned = cloned[1:]
		}
	}
	slab := make([]byte, totalBytes)
	for i := range cloned {
		n := copy(slab, cloned[i].Pixels)
		cloned[i].Pixels = slab[:n:n]
		slab = slab[n:]
	}
	if pending != nil {
		pending.requests = append(pending.requests, cloned...)
		return nil
	}
	g.pendingImageWrites = append(g.pendingImageWrites, pendingImageWrite{
		texture:  texture,
		image:    texture.Image,
		requests: cloned,
	})
	return nil
}

// Plan once so the frame ring, synchronous flush and Vulkan copy regions
// agree on padding. A one-byte R8 update can precede a 16-byte RGBA32F one.
func (g *GPUDevice) pendingImageWriteBytes() uintptr {
	total := uintptr(0)
	for i := range g.pendingImageWrites {
		pw := &g.pendingImageWrites[i]
		if !pw.current() {
			continue
		}
		alignment := uintptr(textureReadBytesPerPixel(pw.texture.Format))
		if compressedAtlas(pw.texture.atlasFormat) {
			alignment = 16
		}
		// The offset must be both word- and texel-aligned, including RGB8.
		for alignment%4 != 0 {
			alignment *= 2
		}
		for j := range pw.requests {
			if rem := total % alignment; rem != 0 {
				total += alignment - rem
			}
			pw.requests[j].offset = total
			total += uintptr(len(pw.requests[j].Pixels))
		}
	}
	return total
}

func (g *GPUDevice) stagePendingImageWrites(data unsafe.Pointer) {
	for i := range g.pendingImageWrites {
		pw := &g.pendingImageWrites[i]
		if !pw.current() {
			continue
		}
		for _, req := range pw.requests {
			g.Memcopy(unsafe.Add(data, req.offset), req.Pixels)
		}
	}
}

func (g *GPUDevice) clearPendingImageWrites() {
	// Keep the queue capacity without pinning the last frame's textures or slabs.
	clear(g.pendingImageWrites)
	g.pendingImageWrites = g.pendingImageWrites[:0]
}

func (g *GPUDevice) recordPendingImageWrites(frame int) {
	defer tracing.NewRegion("GPUDevice.recordPendingImageWrites").End()
	g.imageWriteMu.Lock()
	defer g.imageWriteMu.Unlock()
	if len(g.pendingImageWrites) == 0 || frame < 0 || frame >= len(g.imageWriteRing) {
		return
	}
	totalBytes := g.pendingImageWriteBytes()
	if totalBytes == 0 {
		g.clearPendingImageWrites()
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
			g.flushPendingImageWritesLocked()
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
			g.flushPendingImageWritesLocked()
			return
		}
		ring.cmd = cmd
	}
	// readyFrameImpl already retired this slot's complete submission, including
	// image and geometry transfers. Begin resets the recorder. Its private
	// fence is not signaled by a frame submission.
	var stageData unsafe.Pointer
	if err := g.MapMemory(ring.memory, 0, totalBytes, 0, &stageData); err != nil {
		slog.Error("failed to map image write staging ring", "error", err)
		g.flushPendingImageWritesLocked()
		return
	}
	g.stagePendingImageWrites(stageData)
	g.UnmapMemory(ring.memory)

	ring.cmd.Begin()
	g.recordImageWriteCommands(&ring.cmd, ring.buffer, g.pendingImageWrites)
	ring.cmd.End()
	g.Painter.forceQueueCommand(ring.cmd, true)
	g.clearPendingImageWrites()
}

func (g *GPUDevice) recordImageWriteCommands(cmd *CommandRecorder, stagingBuf gpu_types.Buffer, writes []pendingImageWrite) {
	for i := range writes {
		pw := &writes[i]
		if !pw.current() || len(pw.requests) == 0 {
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
				BufferOffset:      vk.DeviceSize(req.offset),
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
		}
		if len(regions) == 0 {
			continue
		}
		g.TransitionImageLayout(id, gpu_types.ImageLayoutTransferDstOptimal,
			gpu_types.ImageAspectColorBit, gpu_types.AccessTransferWriteBit, cmd)
		recordImageRegionCopies(cmd, stagingBuf, id.Image, regions)
		pw.texture.contentRevision++
		if id.MipLevels > 1 {
			filter := gpu_types.FilterLinear
			if pw.texture.Filter == textures.TextureFilterNearest {
				filter = gpu_types.FilterNearest
			}
			if err := g.generateMipMapsWithCommand(cmd, id, id.Format, uint32(id.Width), uint32(id.Height), id.MipLevels, filter); err == nil {
				continue
			}
		}
		g.TransitionImageLayout(id, gpu_types.ImageLayoutShaderReadOnlyOptimal,
			gpu_types.ImageAspectColorBit, gpu_types.AccessShaderReadBit, cmd)
	}
}

func (g *GPUDevice) flushPendingImageWritesSync() {
	g.imageWriteMu.Lock()
	defer g.imageWriteMu.Unlock()
	g.flushPendingImageWritesLocked()
}

func (g *GPUDevice) flushPendingImageWritesLocked() {
	defer tracing.NewRegion("GPUDevice.flushPendingImageWritesSync").End()
	if len(g.pendingImageWrites) == 0 {
		return
	}
	totalBytes := g.pendingImageWriteBytes()
	if totalBytes == 0 {
		g.clearPendingImageWrites()
		return
	}
	buf, mem, err := g.CreateBuffer(totalBytes,
		gpu_types.BufferUsageTransferSrcBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		slog.Error("failed to allocate sync image write staging buffer", "error", err)
		g.clearPendingImageWrites()
		return
	}
	defer g.DestroyBuffer(buf)
	defer g.FreeMemory(mem)
	var stageData unsafe.Pointer
	if err = g.MapMemory(mem, 0, totalBytes, 0, &stageData); err != nil {
		slog.Error("failed to map sync image write staging buffer", "error", err)
		g.clearPendingImageWrites()
		return
	}
	g.stagePendingImageWrites(stageData)
	g.UnmapMemory(mem)
	cmd := g.beginSingleTimeCommands()
	g.recordImageWriteCommands(cmd, buf, g.pendingImageWrites)
	g.endSingleTimeCommands(cmd)
	g.clearPendingImageWrites()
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
