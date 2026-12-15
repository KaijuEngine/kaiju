/******************************************************************************
 * MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)
 ******************************************************************************/

package rendering

import (
	"errors"
	"fmt"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Device address allocations are confined to ray tracing. Existing mesh and
// renderer allocations keep their original buffer and memory flags.
type rayBuffer struct {
	handle          vk.Buffer
	memory          vk.DeviceMemory
	size, allocated vk.DeviceSize
	address         vk.DeviceAddress
	mapped          unsafe.Pointer
}

func (b *rayBuffer) free(device vk.Device) {
	if b.mapped != nil {
		vk.UnmapMemory(device, b.memory)
	}
	if b.handle != nil {
		vk.DestroyBuffer(device, b.handle, nil)
	}
	if b.memory != nil {
		vk.FreeMemory(device, b.memory, nil)
	}
	*b = rayBuffer{}
}

// ensure may replace the buffer. The owning slot must be idle.
func (b *rayBuffer) ensure(g *GPUDevice, size vk.DeviceSize, usage vk.BufferUsageFlags, host bool) (err error) {
	return b.ensureBuffer(g, size, usage, host, true)
}

func (b *rayBuffer) ensureBuffer(g *GPUDevice, size vk.DeviceSize, usage vk.BufferUsageFlags, host, allowEviction bool) (err error) {
	if size == 0 {
		return errors.New("empty ray buffer")
	}
	if b.size >= size {
		return nil
	}
	device := vk.Device(g.LogicalDevice.Handle)
	b.free(device)
	defer func() {
		if err != nil {
			b.free(device)
		}
	}()
	info := vk.BufferCreateInfo{
		SType: vc.StructureTypeBufferCreateInfo, Size: size, SharingMode: vc.SharingModeExclusive,
		Usage: usage | vc.BufferUsageShaderDeviceAddressBit,
	}
	var handle vk.Buffer
	if r := vk.CreateBuffer(device, &info, nil, &handle); r != vc.Success {
		return fmt.Errorf("create ray buffer: %d", r)
	}
	b.handle = handle
	var req vk.MemoryRequirements
	vk.GetBufferMemoryRequirements(device, b.handle, &req)
	props := gpu_types.MemoryPropertyDeviceLocalBit
	if host {
		props = gpu_types.MemoryPropertyHostVisibleBit | gpu_types.MemoryPropertyHostCoherentBit
	}
	index := g.PhysicalDevice.FindMemoryType(req.MemoryTypeBits, props)
	if index < 0 {
		return errors.New("no suitable memory for ray buffer")
	}
	flags := vk.MemoryAllocateFlagsInfo{SType: vc.StructureTypeMemoryAllocateFlagsInfo, Flags: vc.MemoryAllocateDeviceAddressBit}
	alloc := vk.MemoryAllocateInfo{
		SType: vc.StructureTypeMemoryAllocateInfo, PNext: unsafe.Pointer(&flags),
		AllocationSize: req.Size, MemoryTypeIndex: uint32(index),
	}
	var memory vk.DeviceMemory
	r := vk.AllocateMemory(device, &alloc, nil, &memory)
	if (r == vc.ErrorOutOfDeviceMemory || r == vc.ErrorOutOfHostMemory || r == vc.ErrorTooManyObjects) &&
		allowEviction && g.rays != nil && g.rays.accel.warm.bytes != 0 {
		// Give current geometry priority over optional, fence-retired BLAS.
		g.rays.accel.flushWarm(device)
		r = vk.AllocateMemory(device, &alloc, nil, &memory)
	}
	if r != vc.Success {
		return fmt.Errorf("allocate ray buffer (%d bytes): %d", req.Size, r)
	}
	b.memory = memory
	if r := vk.BindBufferMemory(device, b.handle, b.memory, 0); r != vc.Success {
		return fmt.Errorf("bind ray buffer: %d", r)
	}
	address := vk.BufferDeviceAddressInfo{SType: vc.StructureTypeBufferDeviceAddressInfo, Buffer: b.handle}
	b.address = vk.GetBufferDeviceAddress(device, &address)
	if b.address == 0 {
		return errors.New("missing ray buffer device address")
	}
	if host {
		var mapped unsafe.Pointer
		if r := vk.MapMemory(device, b.memory, 0, size, 0, &mapped); r != vc.Success {
			return fmt.Errorf("map ray instances: %d", r)
		}
		b.mapped = mapped
	}
	b.size, b.allocated = size, req.Size
	return nil
}

type rayStructure struct {
	handle  vk.AccelerationStructureKHR
	backing rayBuffer
}

func (a *rayStructure) free(device vk.Device) {
	if a.handle != nil {
		vk.DestroyAccelerationStructureKHR(device, a.handle, nil)
		a.handle = nil
	}
	a.backing.free(device)
}

func (a *rayStructure) ensure(g *GPUDevice, size vk.DeviceSize, kind int32) error {
	return a.ensureStructure(g, size, kind, true)
}

func (a *rayStructure) ensureStructure(g *GPUDevice, size vk.DeviceSize, kind int32, allowEviction bool) error {
	if a.handle != nil && a.backing.size >= size {
		return nil
	}
	device := vk.Device(g.LogicalDevice.Handle)
	a.free(device)
	if err := a.backing.ensureBuffer(g, size, vc.BufferUsageAccelerationStructureStorageBitKHR, false, allowEviction); err != nil {
		return err
	}
	info := vk.AccelerationStructureCreateInfoKHR{
		SType:  vc.StructureTypeAccelerationStructureCreateInfoKHR,
		Buffer: a.backing.handle, Size: size, Type: kind,
	}
	var handle vk.AccelerationStructureKHR
	if r := vk.CreateAccelerationStructureKHR(device, &info, nil, &handle); r != vc.Success {
		a.free(device)
		return fmt.Errorf("create acceleration structure: %d", r)
	}
	a.handle = handle
	return nil
}
