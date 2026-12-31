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
	vc "kaijuengine.com/rendering/vulkan_const"
)

// A cache drain records copies into distinct device-local buffers from a
// shared coherent mapping. Fence before reusing any bytes or returning to
// the caller. Extra-large streams can exceed the staging target individually.
type meshUploadBatch struct {
	device       *GPUDevice
	staging      *geometryBlock
	cmd          *CommandRecorder
	target, used int
}

const meshStagingLimit = 8 << 20

func meshStagingSize(meshes []*Mesh) int {
	bytes := 0
	for _, m := range meshes {
		if m.dynamic || m.IsReady() || len(m.pendingVerts) == 0 {
			continue
		}
		bytes += len(m.pendingVerts)*geometryStride + len(m.pendingIndexes)*4
		if bytes >= meshStagingLimit {
			return meshStagingLimit
		}
	}
	return bytes
}

func (b *meshUploadBatch) flush() {
	if b.cmd == nil {
		return
	}
	barrier := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vc.AccessTransferWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessMemoryReadBit)}
	vk.CmdPipelineBarrier(b.cmd.buffer, vk.PipelineStageFlags(vc.PipelineStageTransferBit),
		vk.PipelineStageFlags(vc.PipelineStageAllCommandsBit), 0, 1, &barrier, 0, nil, 0, nil)
	b.device.endSingleTimeCommands(b.cmd)
	b.cmd = nil
	b.used = 0
}

func (b *meshUploadBatch) close() {
	b.flush()
	if b.staging != nil {
		b.staging.destroy(b.device)
		b.staging = nil
	}
}

func (b *meshUploadBatch) reserve(size int) error {
	if b.staging != nil {
		if size <= b.staging.capacity-b.used {
			return nil
		}
		b.flush()
		if size <= b.staging.capacity {
			return nil
		}
		b.close()
	}
	capacity := max(size, b.target)
	b.staging = newGeometryBlock(b.device, capacity, gpu_types.BufferUsageTransferSrcBit)
	if b.staging == nil && capacity > size {
		b.staging = newGeometryBlock(b.device, size, gpu_types.BufferUsageTransferSrcBit)
	}
	if b.staging == nil {
		return fmt.Errorf("failed to allocate mesh staging buffer of %d bytes", size)
	}
	return nil
}

func (b *meshUploadBatch) upload(indices []byte, vertices []Vertex, shadow shadowStream, layout shadowLayout, usage gpu_types.BufferUsageFlags) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	size := len(indices) + len(vertices)*geometryStride + int(layout.bytes)
	if err := b.reserve(size); err != nil {
		return gpu_types.Buffer{}, gpu_types.DeviceMemory{}, err
	}
	dst, memory, err := b.device.CreateBuffer(uintptr(size),
		usage|gpu_types.BufferUsageTransferSrcBit|gpu_types.BufferUsageTransferDstBit, gpu_types.MemoryPropertyDeviceLocalBit)
	if err != nil {
		return gpu_types.Buffer{}, gpu_types.DeviceMemory{}, err
	}
	region := b.stage(indices, vertices, shadow, layout)
	if b.cmd == nil {
		b.cmd = b.device.beginSingleTimeCommands()
	}
	vk.CmdCopyBuffer(b.cmd.buffer, vk.Buffer(b.staging.buffer.Handle), vk.Buffer(dst.Handle), 1, &region)
	return dst, memory, nil
}

// Vertex records, packed shadow streams and uint32 indices are all
// four-byte aligned. Each destination buffer begins at offset zero.
func (b *meshUploadBatch) stage(indices []byte, vertices []Vertex, shadow shadowStream, layout shadowLayout) vk.BufferCopy {
	size := len(indices) + len(vertices)*geometryStride + int(layout.bytes)
	data := b.staging.mapped[b.used : b.used+size]
	if len(vertices) != 0 {
		copyGPUVertices(unsafe.Slice((*gpuVertex)(unsafe.Pointer(&data[0])), len(vertices)), vertices)
	} else {
		copy(data, indices)
	}
	if layout.rigid {
		src := unsafe.Slice((*gpuVertex)(unsafe.Pointer(&data[0])), len(vertices))
		dst := unsafe.Slice((*rigidVertex)(unsafe.Pointer(&data[layout.offset])), len(vertices))
		for i := range src {
			v := &src[i]
			dst[i] = rigidVertex{v.Position, v.Normal, v.UV0, v.Color}
		}
	} else {
		shadow.write(unsafe.Pointer(&data[0]), layout)
	}
	region := vk.BufferCopy{SrcOffset: vk.DeviceSize(b.used), Size: vk.DeviceSize(size)}
	b.used += size
	return region
}

func (b *meshUploadBatch) vertices(verts []Vertex, shadow shadowStream) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	if len(verts) == 0 {
		return gpu_types.Buffer{}, gpu_types.DeviceMemory{}, errors.New("empty vertex buffer")
	}
	usage := gpu_types.BufferUsageVertexBufferBit
	layout := shadow.layout(len(verts))
	if layout.index != 0 {
		usage |= gpu_types.BufferUsageIndexBufferBit
	}
	return b.upload(nil, verts, shadow, layout, usage)
}

func (b *meshUploadBatch) indices(indices []uint32) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	if len(indices) == 0 {
		return gpu_types.Buffer{}, gpu_types.DeviceMemory{}, errors.New("empty index buffer")
	}
	return b.upload(klib.StructSliceToByteArray(indices), nil, shadowStream{}, shadowLayout{}, gpu_types.BufferUsageIndexBufferBit)
}

func (g *GPUDevice) updateVertexBufferImpl(dst gpu_types.Buffer, verts []Vertex) error {
	if len(verts) == 0 {
		return errors.New("buffer size is 0")
	}
	bufferSize := uintptr(len(verts) * geometryStride)
	stagingBuffer, stagingBufferMemory, err := g.CreateBuffer(
		bufferSize, gpu_types.BufferUsageTransferSrcBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		slog.Error("Failed to create staging buffer for vertex update")
		return err
	}
	var data unsafe.Pointer
	if err = g.MapMemory(stagingBufferMemory, 0, bufferSize, 0, &data); err == nil {
		copyGPUVertices(unsafe.Slice((*gpuVertex)(data), len(verts)), verts)
		g.UnmapMemory(stagingBufferMemory)
		g.CopyBuffer(stagingBuffer, dst, bufferSize)
	}
	g.DestroyBuffer(stagingBuffer)
	g.LogicalDevice.dbg.remove(stagingBuffer.Handle)
	g.FreeMemory(stagingBufferMemory)
	g.LogicalDevice.dbg.remove(stagingBufferMemory.Handle)
	return err
}

func (g *GPUDevice) createDynamicVertexBufferImpl(verts []Vertex, morph bool) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	if len(verts) == 0 {
		return gpu_types.Buffer{}, gpu_types.DeviceMemory{}, errors.New("buffer size is 0")
	}
	bufferSize := uintptr(len(verts) * geometryStride)
	usage := gpu_types.BufferUsageFlags(gpu_types.BufferUsageTransferSrcBit | gpu_types.BufferUsageTransferDstBit | gpu_types.BufferUsageVertexBufferBit)
	if morph {
		usage |= gpu_types.BufferUsageStorageBufferBit
	}
	buffer, memory, err := g.CreateBuffer(
		bufferSize, usage,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		slog.Error("Failed to create dynamic vertex buffer")
		return buffer, memory, err
	}
	var data unsafe.Pointer
	if err := g.MapMemory(memory, 0, bufferSize, 0, &data); err != nil {
		g.DestroyBuffer(buffer)
		g.LogicalDevice.dbg.remove(buffer.Handle)
		g.FreeMemory(memory)
		g.LogicalDevice.dbg.remove(memory.Handle)
		return gpu_types.Buffer{}, gpu_types.DeviceMemory{}, err
	}
	copyGPUVertices(unsafe.Slice((*gpuVertex)(data), len(verts)), verts)
	g.UnmapMemory(memory)
	return buffer, memory, nil
}

func (g *GPUDevice) updateDynamicVertexBufferImpl(memory gpu_types.DeviceMemory, verts []Vertex) error {
	bufferSize := uintptr(len(verts) * geometryStride)
	var data unsafe.Pointer
	if err := g.MapMemory(memory, 0, bufferSize, 0, &data); err != nil {
		return err
	}
	copyGPUVertices(unsafe.Slice((*gpuVertex)(data), len(verts)), verts)
	g.UnmapMemory(memory)
	return nil
}

func (g *GPUDevice) meshReadImpl(id MeshId) ([]Vertex, []uint32, error) {
	defer tracing.NewRegion("GPUDevice.meshReadImpl").End()
	verts := make([]gpuVertex, int(id.vertexCount))
	indexes := make([]uint32, int(id.indexCount))
	if err := readBufferToSlice(g, id.vertexBuffer, verts); err != nil {
		return nil, nil, fmt.Errorf("failed to read mesh vertices: %w", err)
	}
	if err := readBufferToSlice(g, id.indexBuffer, indexes); err != nil {
		return nil, nil, fmt.Errorf("failed to read mesh indexes: %w", err)
	}
	return cpuVertices(verts), indexes, nil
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
