//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// One immutable world-space triangle stream. Each primitive index is
// exactly the index into the transport face array, including hidden faces.
// The owning generation keeps the inputs and scratch for submission retry.
type freshAccel struct {
	frame   *rayFrame
	bottom  rayStructure
	count   uint32
	scratch vk.DeviceAddress
}

func (a *freshAccel) prepare(g *GPUDevice, faces []incident.Triangle) (address uint64, bytes int, err error) {
	if a.frame != nil || g == nil || g.LogicalDevice.Handle == nil || !g.LogicalDevice.RayQueriesEnabled() ||
		matrix.FloatBits != 32 || unsafe.Sizeof(matrix.Vec3{}) != 12 || unsafe.Sizeof(uintptr(0)) != 8 {
		return 0, 0, errors.New("surface GI: fresh ray queries unavailable or already prepared")
	}
	l := g.LogicalDevice.RayTracingLimits()
	align := l.MinAccelerationStructureScratchOffsetAlignment
	if len(faces) == 0 || len(faces) > math.MaxUint32/3 || uint64(len(faces)) > l.MaxPrimitiveCount ||
		l.MaxGeometryCount == 0 || l.MaxInstanceCount == 0 || align == 0 || align&(align-1) != 0 {
		return 0, 0, errors.New("surface GI: invalid fresh geometry or build limits")
	}
	f := new(rayFrame)
	a.frame, a.count = f, uint32(len(faces))
	if err := f.staging.ensure(g, vk.DeviceSize(a.count)*36, rayInput, true); err != nil {
		return 0, 0, err
	}
	if f.staging.address%4 != 0 || f.staging.mapped == nil {
		return 0, 0, errors.New("surface GI: invalid fresh vertex buffer")
	}
	vertices := unsafe.Slice((*[3]matrix.Vec3)(f.staging.mapped), len(faces))
	for i := range faces {
		for _, p := range faces[i].P {
			for _, v := range p {
				if !(v >= -math.MaxFloat32 && v <= math.MaxFloat32) {
					return 0, 0, errors.New("surface GI: nonfinite fresh vertex")
				}
			}
		}
		vertices[i] = faces[i].P
	}
	const indexNone vc.IndexType = 1000165000 // VK_INDEX_TYPE_NONE_KHR
	triangles := vk.AccelerationStructureGeometryTrianglesDataKHR{
		SType:        vc.StructureTypeAccelerationStructureGeometryTrianglesDataKHR,
		VertexFormat: vc.FormatR32g32b32Sfloat, VertexStride: 12, MaxVertex: 3*a.count - 1,
		IndexType: indexNone,
	}
	triangles.VertexData.DeviceAddress = f.staging.address
	f.bottom.geometry[0] = vk.AccelerationStructureGeometryKHR{
		SType:        vc.StructureTypeAccelerationStructureGeometryKHR,
		GeometryType: vc.GeometryTypeTrianglesKHR, Flags: vc.GeometryOpaqueBitKHR,
		Geometry: vk.AccelerationStructureGeometryDataKHR{Triangles: triangles},
	}
	info := &f.bottom.infos[0]
	*info = vk.AccelerationStructureBuildGeometryInfoKHR{
		SType: vc.StructureTypeAccelerationStructureBuildGeometryInfoKHR,
		Type:  vc.AccelerationStructureTypeBottomLevelKHR, Flags: vc.BuildAccelerationStructurePreferFastTraceBitKHR,
		Mode: vc.BuildAccelerationStructureModeBuildKHR, GeometryCount: 1, PGeometries: &f.bottom.geometry[0],
	}
	size := raySizes(g, info, a.count)
	if err := a.bottom.ensure(g, size.AccelerationStructureSize, info.Type); err != nil {
		return 0, 0, err
	}
	device := vk.Device(g.LogicalDevice.Handle)
	addr := vk.AccelerationStructureDeviceAddressInfoKHR{
		SType: vc.StructureTypeAccelerationStructureDeviceAddressInfoKHR, AccelerationStructure: a.bottom.handle,
	}
	ref := vk.GetAccelerationStructureDeviceAddressKHR(device, &addr)
	if ref == 0 || ref%256 != 0 {
		return 0, 0, errors.New("surface GI: invalid fresh BLAS address")
	}
	// One identity instance with both triangle orientations enabled.
	if err := f.input.ensure(g, rayInstanceSize, rayInput, true); err != nil {
		return 0, 0, err
	}
	if f.input.address%16 != 0 || f.input.mapped == nil {
		return 0, 0, errors.New("surface GI: invalid fresh instance input")
	}
	*(*vk.AccelerationStructureInstanceKHR)(f.input.mapped) = rayPlacement(matrix.Mat4Identity(), ref)
	instance := vk.AccelerationStructureGeometryInstancesDataKHR{SType: vc.StructureTypeAccelerationStructureGeometryInstancesDataKHR}
	instance.Data.DeviceAddress = f.input.address
	f.geometry = vk.AccelerationStructureGeometryKHR{
		SType: vc.StructureTypeAccelerationStructureGeometryKHR, GeometryType: vc.GeometryTypeInstancesKHR,
		Geometry: vk.InstancesGeometryData(instance),
	}
	f.topInfo = vk.AccelerationStructureBuildGeometryInfoKHR{
		SType: vc.StructureTypeAccelerationStructureBuildGeometryInfoKHR,
		Type:  vc.AccelerationStructureTypeTopLevelKHR, Flags: vc.BuildAccelerationStructurePreferFastTraceBitKHR,
		Mode: vc.BuildAccelerationStructureModeBuildKHR, GeometryCount: 1, PGeometries: &f.geometry,
	}
	top := raySizes(g, &f.topInfo, 1)
	if err := f.top.ensure(g, top.AccelerationStructureSize, f.topInfo.Type); err != nil {
		return 0, 0, err
	}
	addr.AccelerationStructure = f.top.handle
	address = vk.GetAccelerationStructureDeviceAddressKHR(device, &addr)
	if address == 0 || address%256 != 0 {
		return 0, 0, errors.New("surface GI: invalid fresh TLAS address")
	}
	// Both builds are serialized so the same aligned scratch range suffices.
	scratch := max(size.BuildScratchSize, top.BuildScratchSize)
	if scratch > math.MaxInt64-vk.DeviceSize(align) {
		return 0, 0, errors.New("surface GI: oversized fresh build scratch")
	}
	if err := f.scratch.ensure(g, max(1, scratch)+vk.DeviceSize(align)-1, rayScratchUsage, false); err != nil {
		return 0, 0, err
	}
	a.scratch = rayScratch(f.scratch.address, align)
	if a.scratch < f.scratch.address || vk.DeviceSize(a.scratch-f.scratch.address) > f.scratch.size-scratch {
		return 0, 0, errors.New("surface GI: invalid fresh scratch alignment")
	}
	for _, b := range []*rayBuffer{&f.staging, &a.bottom.backing, &f.input, &f.top.backing, &f.scratch} {
		if b.allocated > vk.DeviceSize(math.MaxInt-bytes) {
			return 0, 0, errors.New("surface GI: fresh allocation accounting overflow")
		}
		bytes += int(b.allocated)
	}
	return address, bytes, nil
}

// Called outside a render pass on the graphics queue. Discarding the
// recording leaves no CPU-side built flag, so a retry records both builds.
func (a *freshAccel) record(cmd vk.CommandBuffer) {
	f := a.frame
	f.sync(cmd, vk.PipelineStageFlags(vc.PipelineStageHostBit), rayBuildStage, vk.AccessFlags(vc.AccessHostWriteBit), vk.AccessFlags(vc.AccessShaderReadBit))
	f.record(cmd, &f.bottom.infos[0], a.count, a.bottom.handle, a.scratch)
	f.sync(cmd, rayBuildStage, rayBuildStage, rayRead|rayWrite, rayRead|rayWrite)
	f.record(cmd, &f.topInfo, 1, f.top.handle, a.scratch)
	f.sync(cmd, rayBuildStage, vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), rayWrite, rayRead)
}

// The caller has either abandoned preparation or retired all queue readers.
func (a *freshAccel) release(g *GPUDevice) {
	f := a.frame
	if f == nil {
		return
	}
	device := vk.Device(g.LogicalDevice.Handle)
	f.top.free(device)
	a.bottom.free(device)
	f.scratch.free(device)
	f.input.free(device)
	f.staging.free(device)
	*a = freshAccel{}
}
