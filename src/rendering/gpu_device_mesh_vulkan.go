/******************************************************************************/
/* gpu_device_mesh_vulkan.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"
	"fmt"
	"log/slog"
	"unsafe"

	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

func (g *GPUDevice) createVertexBufferImpl(verts []Vertex, shadow shadowStream, dst shadowLayout) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	var vertexBuffer gpu_types.Buffer
	var vertexBufferMemory gpu_types.DeviceMemory
	if len(verts) == 0 {
		return vertexBuffer, vertexBufferMemory, errors.New("buffer size is 0")
	}
	vertBuff := klib.StructSliceToByteArray(verts)
	layout := shadow.layout(len(verts))
	bufferSize := uintptr(len(vertBuff)) + layout.bytes
	stagingBuffer, stagingBufferMemory, err := g.CreateBuffer(
		bufferSize, gpu_types.BufferUsageTransferSrcBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		slog.Error("Failed to create the staging buffer for the verts")
		return vertexBuffer, vertexBufferMemory, err
	}
	defer g.freeVertexStaging(stagingBuffer, stagingBufferMemory)
	var data unsafe.Pointer
	if err = g.MapMemory(stagingBufferMemory, 0, bufferSize, 0, &data); err != nil {
		return vertexBuffer, vertexBufferMemory, err
	}
	g.Memcopy(data, vertBuff)
	shadow.write(data, layout)
	g.UnmapMemory(stagingBufferMemory)
	useFlags := gpu_types.BufferUsageTransferSrcBit | gpu_types.BufferUsageTransferDstBit | gpu_types.BufferUsageVertexBufferBit
	if dst.block != nil {
		bufferSize = uintptr(len(vertBuff))
	} else if layout.index != 0 {
		useFlags |= gpu_types.BufferUsageIndexBufferBit
	}
	vertexBuffer, vertexBufferMemory, err = g.CreateBuffer(
		bufferSize, useFlags, gpu_types.MemoryPropertyDeviceLocalBit)
	if err != nil {
		slog.Error("Failed to create from staging buffer for the verts")
		return vertexBuffer, vertexBufferMemory, err
	}
	if dst.block == nil {
		g.CopyBuffer(stagingBuffer, vertexBuffer, bufferSize)
	} else {
		// Upload both slices in one submission. The camera buffer retains
		// its original vertex indices, stride and readback interface.
		cmd := g.beginSingleTimeCommands()
		src := vk.Buffer(stagingBuffer.Handle)
		camera := vk.BufferCopy{Size: vk.DeviceSize(bufferSize)}
		depth := vk.BufferCopy{SrcOffset: camera.Size, DstOffset: vk.DeviceSize(dst.offset), Size: vk.DeviceSize(dst.bytes)}
		vk.CmdCopyBuffer(cmd.buffer, src, vk.Buffer(vertexBuffer.Handle), 1, &camera)
		vk.CmdCopyBuffer(cmd.buffer, src, vk.Buffer(dst.block.buffer.Handle), 1, &depth)
		g.endSingleTimeCommands(cmd)
	}
	return vertexBuffer, vertexBufferMemory, nil
}

func (g *GPUDevice) freeVertexStaging(stagingBuffer gpu_types.Buffer, stagingBufferMemory gpu_types.DeviceMemory) {
	g.DestroyBuffer(stagingBuffer)
	g.FreeMemory(stagingBufferMemory)
}

func (g *GPUDevice) updateVertexBufferImpl(dst gpu_types.Buffer, verts []Vertex) error {
	vertBuff := klib.StructSliceToByteArray(verts)
	if len(vertBuff) <= 0 {
		return errors.New("buffer size is 0")
	}
	bufferSize := uintptr(len(vertBuff))
	stagingBuffer, stagingBufferMemory, err := g.CreateBuffer(
		bufferSize, gpu_types.BufferUsageTransferSrcBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		slog.Error("Failed to create staging buffer for vertex update")
		return err
	}
	var data unsafe.Pointer
	g.MapMemory(stagingBufferMemory, 0, bufferSize, 0, &data)
	g.Memcopy(data, vertBuff)
	g.UnmapMemory(stagingBufferMemory)
	g.CopyBuffer(stagingBuffer, dst, bufferSize)
	g.DestroyBuffer(stagingBuffer)
	g.LogicalDevice.dbg.remove(stagingBuffer.Handle)
	g.FreeMemory(stagingBufferMemory)
	g.LogicalDevice.dbg.remove(stagingBufferMemory.Handle)
	return nil
}

func (g *GPUDevice) createDynamicVertexBufferImpl(verts []Vertex) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	vertBuff := klib.StructSliceToByteArray(verts)
	if len(vertBuff) <= 0 {
		return gpu_types.Buffer{}, gpu_types.DeviceMemory{}, errors.New("buffer size is 0")
	}
	bufferSize := uintptr(len(vertBuff))
	buffer, memory, err := g.CreateBuffer(
		bufferSize, gpu_types.BufferUsageTransferSrcBit|gpu_types.BufferUsageVertexBufferBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		slog.Error("Failed to create dynamic vertex buffer")
		return buffer, memory, err
	}
	var data unsafe.Pointer
	g.MapMemory(memory, 0, bufferSize, 0, &data)
	g.Memcopy(data, vertBuff)
	g.UnmapMemory(memory)
	return buffer, memory, nil
}

func (g *GPUDevice) updateDynamicVertexBufferImpl(memory gpu_types.DeviceMemory, verts []Vertex) {
	vertBuff := klib.StructSliceToByteArray(verts)
	bufferSize := uintptr(len(vertBuff))
	var data unsafe.Pointer
	g.MapMemory(memory, 0, bufferSize, 0, &data)
	g.Memcopy(data, vertBuff)
	g.UnmapMemory(memory)
}

func (g *GPUDevice) createIndexBufferImpl(indices []uint32) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	var indexBuffer gpu_types.Buffer
	var indexBufferMemory gpu_types.DeviceMemory
	indexBuff := klib.StructSliceToByteArray(indices)
	if len(indexBuff) <= 0 {
		return indexBuffer, indexBufferMemory, errors.New("buffer size is 0")
	}
	bufferSize := uintptr(len(indexBuff))
	stagingBuffer, stagingBufferMemory, err := g.CreateBuffer(
		bufferSize, gpu_types.BufferUsageTransferSrcBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		slog.Error("Failed to create the staging index buffer")
		return indexBuffer, indexBufferMemory, err
	}
	var data unsafe.Pointer
	g.MapMemory(stagingBufferMemory, 0, bufferSize, 0, &data)
	g.Memcopy(data, indexBuff)
	g.UnmapMemory(stagingBufferMemory)
	indexBuffer, indexBufferMemory, err = g.CreateBuffer(bufferSize,
		gpu_types.BufferUsageTransferSrcBit|gpu_types.BufferUsageTransferDstBit|gpu_types.BufferUsageIndexBufferBit,
		gpu_types.MemoryPropertyDeviceLocalBit)
	if err != nil {
		slog.Error("Failed to create the index buffer")
		return indexBuffer, indexBufferMemory, err
	}
	g.CopyBuffer(stagingBuffer, indexBuffer, bufferSize)
	g.DestroyBuffer(stagingBuffer)
	g.LogicalDevice.dbg.remove(stagingBuffer.Handle)
	g.FreeMemory(stagingBufferMemory)
	g.LogicalDevice.dbg.remove(stagingBufferMemory.Handle)
	return indexBuffer, indexBufferMemory, nil
}

func (g *GPUDevice) meshReadImpl(id MeshId) ([]Vertex, []uint32, error) {
	defer tracing.NewRegion("GPUDevice.meshReadImpl").End()
	verts := make([]Vertex, int(id.vertexCount))
	indexes := make([]uint32, int(id.indexCount))
	if err := readBufferToSlice(g, id.vertexBuffer, verts); err != nil {
		return nil, nil, fmt.Errorf("failed to read mesh vertices: %w", err)
	}
	if err := readBufferToSlice(g, id.indexBuffer, indexes); err != nil {
		return nil, nil, fmt.Errorf("failed to read mesh indexes: %w", err)
	}
	return verts, indexes, nil
}

func readBufferToSlice[T any](g *GPUDevice, src gpu_types.Buffer, dst []T) error {
	defer tracing.NewRegion("GPUDevice.readBufferToSlice").End()
	if len(dst) == 0 {
		return nil
	}
	size := uintptr(len(dst)) * unsafe.Sizeof(dst[0])
	stagingBuffer, stagingMemory, err := g.CreateBuffer(size,
		gpu_types.BufferUsageTransferDstBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		return err
	}
	defer func() {
		g.DestroyBuffer(stagingBuffer)
		g.LogicalDevice.dbg.remove(stagingBuffer.Handle)
		g.FreeMemory(stagingMemory)
		g.LogicalDevice.dbg.remove(stagingMemory.Handle)
	}()
	g.CopyBuffer(src, stagingBuffer, size)
	var data unsafe.Pointer
	if err = g.MapMemory(stagingMemory, 0, size, 0, &data); err != nil {
		return err
	}
	defer g.UnmapMemory(stagingMemory)
	byteCount := int(size)
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&dst[0])), byteCount),
		unsafe.Slice((*byte)(data), byteCount))
	return nil
}
