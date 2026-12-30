// Copyright (c) 2015-present Brent Farris. MIT License.

package offscreen

import (
	"errors"
	"runtime"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	c "kaijuengine.com/rendering/vulkan_const"
)

// BatchReplay may synchronously update work, submit a dispatch and read results
// any number of times. Neither work nor dispatch may outlive this callback.
type BatchReplay func(adapter string, work []uint32, dispatch func(groupsX uint32) error) error

type batchKernel struct {
	vertices []float32
	run      BatchReplay
	adapter  string
	started  bool
}

// RunBatches keeps an offscreen compute pipeline resident between dispatches.
// Binding 0 starts with the three reserved words of a VkDispatchIndirectCommand,
// followed by workWords words shared with the host. Binding 1 is either a read-only
// storage buffer (data) or a ray query TLAS (non-indexed xyz triangles).
func RunBatches(spirv []byte, maxGroups, workWords uint32, data []uint32, triangles []float32, run BatchReplay) error {
	if maxGroups == 0 || workWords == 0 || workWords > 1<<28 || run == nil ||
		(len(data) == 0) == (len(triangles) == 0) || len(triangles)%9 != 0 {
		return errors.New("invalid batched compute inputs")
	}
	bindings := [][]uint32{make([]uint32, 3+workWords)}
	if len(data) > 0 {
		bindings = append(bindings, data)
	}
	return runKernel([]Pass{{spirv, maxGroups, 1}}, bindings, 0, nil, nil, &batchKernel{vertices: triangles, run: run})
}

// This path owns its device and acceleration structures, independent of
// rendered geometry, camera position, framebuffer and frame slot lifetime.
type rayScene struct {
	bottom, top vk.AccelerationStructureKHR
	blas, tlas  rayBuffer
	align       uint32
}

func (s *rayScene) enableQueries(pd vk.PhysicalDevice, info *vk.DeviceCreateInfo, count int) error {
	q := vk.PhysicalDeviceRayQueryFeaturesKHR{SType: c.StructureTypePhysicalDeviceRayQueryFeaturesKHR}
	a := vk.PhysicalDeviceAccelerationStructureFeaturesKHR{SType: c.StructureTypePhysicalDeviceAccelerationStructureFeaturesKHR, PNext: unsafe.Pointer(&q)}
	b := vk.PhysicalDeviceBufferDeviceAddressFeatures{SType: c.StructureTypePhysicalDeviceBufferDeviceAddressFeatures, PNext: unsafe.Pointer(&a)}
	f := vk.PhysicalDeviceFeatures2{SType: c.StructureTypePhysicalDeviceFeatures2, PNext: unsafe.Pointer(&b)}
	if !vk.GetPhysicalDeviceFeatures2(pd, &f) || q.RayQuery == 0 || a.AccelerationStructure == 0 || b.BufferDeviceAddress == 0 {
		return errors.New("device lacks hardware ray queries")
	}
	var format vk.FormatProperties
	vk.GetPhysicalDeviceFormatProperties(pd, c.FormatR32g32b32Sfloat, &format)
	limits := vk.PhysicalDeviceAccelerationStructurePropertiesKHR{SType: c.StructureTypePhysicalDeviceAccelerationStructurePropertiesKHR}
	p := vk.PhysicalDeviceProperties2{SType: c.StructureTypePhysicalDeviceProperties2, PNext: unsafe.Pointer(&limits)}
	if !vk.GetPhysicalDeviceProperties2(pd, &p) || limits.MaxPrimitiveCount < uint64(count) || limits.MaxInstanceCount == 0 ||
		limits.MaxPerStageDescriptorAccelerationStructures == 0 || limits.MaxDescriptorSetAccelerationStructures == 0 ||
		limits.MaxGeometryCount == 0 || limits.MinAccelerationStructureScratchOffsetAlignment == 0 ||
		format.BufferFeatures&c.FormatFeatureAccelerationStructureVertexBufferBitKHR == 0 || uint64(count) > uint64(^uint32(0))/3 {
		return errors.New("scene exceeds acceleration structure limits")
	}
	s.align = limits.MinAccelerationStructureScratchOffsetAlignment
	names := []string{c.KhrDeferredHostOperationsExtensionName, c.KhrAccelerationStructureExtensionName, c.KhrRayQueryExtensionName}
	if runtime.GOOS == "darwin" {
		names = append(names, "VK_KHR_portability_subset")
	}
	info.SetEnabledExtensionNames(names)
	// Enable only the three checked features, not capture/replay or host builds.
	a = vk.PhysicalDeviceAccelerationStructureFeaturesKHR{SType: a.SType, PNext: a.PNext, AccelerationStructure: c.True}
	b = vk.PhysicalDeviceBufferDeviceAddressFeatures{SType: b.SType, PNext: b.PNext, BufferDeviceAddress: c.True}
	info.PNext = unsafe.Pointer(&b)
	return nil
}

func (s *rayScene) destroy(dev vk.Device) {
	if s.top != 0 {
		vk.DestroyAccelerationStructureKHR(dev, s.top, nil)
	}
	if s.bottom != 0 {
		vk.DestroyAccelerationStructureKHR(dev, s.bottom, nil)
	}
	s.tlas.free(dev)
	s.blas.free(dev)
}

type rayBuffer struct {
	buffer  vk.Buffer
	memory  vk.DeviceMemory
	address uint64
}

func (b *rayBuffer) free(dev vk.Device) {
	if b.buffer != vk.NullBuffer {
		vk.DestroyBuffer(dev, b.buffer, nil)
	}
	if b.memory != vk.NullDeviceMemory {
		vk.FreeMemory(dev, b.memory, nil)
	}
}

func (b *rayBuffer) alloc(dev vk.Device, props *vk.PhysicalDeviceMemoryProperties, size vk.DeviceSize, usage vk.BufferUsageFlags, data []byte) error {
	bi := vk.BufferCreateInfo{SType: c.StructureTypeBufferCreateInfo, Size: size, Usage: usage | c.BufferUsageShaderDeviceAddressBit}
	if err := vk.Error(vk.CreateBuffer(dev, &bi, nil, &b.buffer)); err != nil {
		return err
	}
	var req vk.MemoryRequirements
	vk.GetBufferMemoryRequirements(dev, b.buffer, &req)
	flags := vk.MemoryPropertyFlags(c.MemoryPropertyDeviceLocalBit)
	if data != nil {
		flags = vk.MemoryPropertyFlags(c.MemoryPropertyHostVisibleBit | c.MemoryPropertyHostCoherentBit)
	}
	i := uint32(0)
	for ; i < props.MemoryTypeCount; i++ {
		if req.MemoryTypeBits&(1<<i) != 0 && props.MemoryTypes[i].PropertyFlags&flags == flags {
			break
		}
	}
	if i == props.MemoryTypeCount {
		return errors.New("no compatible Vulkan memory for ray queries")
	}
	af := vk.MemoryAllocateFlagsInfo{SType: c.StructureTypeMemoryAllocateFlagsInfo, Flags: c.MemoryAllocateDeviceAddressBit}
	mi := vk.MemoryAllocateInfo{SType: c.StructureTypeMemoryAllocateInfo, PNext: unsafe.Pointer(&af), AllocationSize: req.Size, MemoryTypeIndex: i}
	if err := vk.Error(vk.AllocateMemory(dev, &mi, nil, &b.memory)); err != nil {
		return err
	}
	if err := vk.Error(vk.BindBufferMemory(dev, b.buffer, b.memory, 0)); err != nil {
		return err
	}
	if data != nil {
		var p unsafe.Pointer
		if err := vk.Error(vk.MapMemory(dev, b.memory, 0, size, 0, &p)); err != nil {
			return err
		}
		copy(unsafe.Slice((*byte)(p), size), data)
		vk.UnmapMemory(dev, b.memory)
	}
	address := vk.BufferDeviceAddressInfo{SType: c.StructureTypeBufferDeviceAddressInfo, Buffer: b.buffer}
	b.address = vk.GetBufferDeviceAddress(dev, &address)
	if b.address == 0 {
		return errors.New("no Vulkan buffer device address")
	}
	return nil
}

func (s *rayScene) build(dev vk.Device, pd vk.PhysicalDevice, family uint32, vertices []float32) error {
	var props vk.PhysicalDeviceMemoryProperties
	vk.GetPhysicalDeviceMemoryProperties(pd, &props)
	var commands vk.CommandPool
	ci := vk.CommandPoolCreateInfo{SType: c.StructureTypeCommandPoolCreateInfo, QueueFamilyIndex: family}
	if err := vk.Error(vk.CreateCommandPool(dev, &ci, nil, &commands)); err != nil {
		return err
	}
	defer vk.DestroyCommandPool(dev, commands, nil)
	var cmd vk.CommandBuffer
	ba := vk.CommandBufferAllocateInfo{SType: c.StructureTypeCommandBufferAllocateInfo, CommandPool: commands, CommandBufferCount: 1}
	if err := vk.Error(vk.AllocateCommandBuffers(dev, &ba, &cmd)); err != nil {
		return err
	}
	if err := vk.Error(vk.BeginCommandBuffer(cmd, &vk.CommandBufferBeginInfo{SType: c.StructureTypeCommandBufferBeginInfo})); err != nil {
		return err
	}
	var input, placement, bottomScratch, topScratch rayBuffer
	defer input.free(dev)
	defer placement.free(dev)
	defer bottomScratch.free(dev)
	defer topScratch.free(dev)
	data := unsafe.Slice((*byte)(unsafe.Pointer(&vertices[0])), len(vertices)*4)
	const buildInput = c.BufferUsageAccelerationStructureBuildInputReadOnlyBitKHR
	if err := input.alloc(dev, &props, vk.DeviceSize(len(data)), buildInput, data); err != nil {
		return err
	}
	// VK_INDEX_TYPE_NONE_KHR is valid for a non-indexed triangle BLAS.
	const indexNone c.IndexType = 1000165000
	tris := vk.AccelerationStructureGeometryTrianglesDataKHR{
		SType: c.StructureTypeAccelerationStructureGeometryTrianglesDataKHR, VertexFormat: c.FormatR32g32b32Sfloat,
		VertexData:   vk.DeviceOrHostAddressConstKHR{DeviceAddress: input.address},
		VertexStride: 12, MaxVertex: uint32(len(vertices)/3) - 1, IndexType: indexNone,
	}
	geometry := vk.AccelerationStructureGeometryKHR{
		SType: c.StructureTypeAccelerationStructureGeometryKHR, GeometryType: c.GeometryTypeTrianglesKHR, Flags: c.GeometryOpaqueBitKHR,
		Geometry: vk.AccelerationStructureGeometryDataKHR{Triangles: tris},
	}
	record := func(geometry *vk.AccelerationStructureGeometryKHR, count uint32, kind int32, storage, scratch *rayBuffer, handle *vk.AccelerationStructureKHR) error {
		info := vk.AccelerationStructureBuildGeometryInfoKHR{
			SType: c.StructureTypeAccelerationStructureBuildGeometryInfoKHR, Type: kind,
			Flags: c.BuildAccelerationStructurePreferFastTraceBitKHR, GeometryCount: 1, PGeometries: geometry,
		}
		size := vk.AccelerationStructureBuildSizesInfoKHR{SType: c.StructureTypeAccelerationStructureBuildSizesInfoKHR}
		vk.GetAccelerationStructureBuildSizesKHR(dev, c.AccelerationStructureBuildTypeDeviceKHR, &info, &count, &size)
		if size.AccelerationStructureSize == 0 {
			return errors.New("empty acceleration structure allocation")
		}
		if err := storage.alloc(dev, &props, size.AccelerationStructureSize, c.BufferUsageAccelerationStructureStorageBitKHR, nil); err != nil {
			return err
		}
		ai := vk.AccelerationStructureCreateInfoKHR{SType: c.StructureTypeAccelerationStructureCreateInfoKHR, Buffer: storage.buffer, Size: size.AccelerationStructureSize, Type: kind}
		if err := vk.Error(vk.CreateAccelerationStructureKHR(dev, &ai, nil, handle)); err != nil {
			return err
		}
		mask := uint64(s.align - 1)
		if err := scratch.alloc(dev, &props, size.BuildScratchSize+vk.DeviceSize(s.align), vk.BufferUsageFlags(c.BufferUsageStorageBufferBit), nil); err != nil {
			return err
		}
		info.ScratchData.DeviceAddress = (scratch.address + mask) & ^mask
		info.DstAccelerationStructure = *handle
		r := &vk.AccelerationStructureBuildRangeInfoKHR{PrimitiveCount: count}
		vk.CmdBuildAccelerationStructuresKHR(cmd, 1, &info, &r)
		return nil
	}
	if err := record(&geometry, uint32(len(vertices)/9), c.AccelerationStructureTypeBottomLevelKHR, &s.blas, &bottomScratch, &s.bottom); err != nil {
		return err
	}
	const build = c.PipelineStageAccelerationStructureBuildBitKHR
	barrier := vk.MemoryBarrier{SType: c.StructureTypeMemoryBarrier, SrcAccessMask: c.AccessAccelerationStructureWriteBitKHR, DstAccessMask: c.AccessAccelerationStructureReadBitKHR}
	vk.CmdPipelineBarrier(cmd, build, build, 0, 1, &barrier, 0, nil, 0, nil)
	address := vk.AccelerationStructureDeviceAddressInfoKHR{SType: c.StructureTypeAccelerationStructureDeviceAddressInfoKHR, AccelerationStructure: s.bottom}
	instance := vk.AccelerationStructureInstanceKHR{
		Transform: [3][4]float32{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, InstanceCustomIndexAndMask: 0xff000000,
		AccelerationStructureReference: vk.GetAccelerationStructureDeviceAddressKHR(dev, &address),
	}
	if instance.AccelerationStructureReference == 0 {
		return errors.New("missing BLAS device address")
	}
	bytes := unsafe.Slice((*byte)(unsafe.Pointer(&instance)), unsafe.Sizeof(instance))
	if err := placement.alloc(dev, &props, vk.DeviceSize(len(bytes)), buildInput, bytes); err != nil {
		return err
	}
	top := vk.AccelerationStructureGeometryKHR{
		SType: c.StructureTypeAccelerationStructureGeometryKHR, GeometryType: c.GeometryTypeInstancesKHR,
		Geometry: vk.InstancesGeometryData(vk.AccelerationStructureGeometryInstancesDataKHR{
			SType: c.StructureTypeAccelerationStructureGeometryInstancesDataKHR, Data: vk.DeviceOrHostAddressConstKHR{DeviceAddress: placement.address},
		}),
	}
	if err := record(&top, 1, c.AccelerationStructureTypeTopLevelKHR, &s.tlas, &topScratch, &s.top); err != nil {
		return err
	}
	vk.CmdPipelineBarrier(cmd, build, vk.PipelineStageFlags(c.PipelineStageComputeShaderBit), 0, 1, &barrier, 0, nil, 0, nil)
	if err := vk.Error(vk.EndCommandBuffer(cmd)); err != nil {
		return err
	}
	var queue vk.Queue
	vk.GetDeviceQueue(dev, family, 0, &queue)
	submit := vk.SubmitInfo{SType: c.StructureTypeSubmitInfo, CommandBufferCount: 1, PCommandBuffers: &cmd}
	if err := vk.Error(vk.QueueSubmit(queue, 1, &submit, vk.NullFence)); err != nil {
		return err
	}
	return vk.Error(vk.QueueWaitIdle(queue))
}
