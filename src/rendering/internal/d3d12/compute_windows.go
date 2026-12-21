//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"syscall"
	"unsafe"
)

type computePipelineDesc struct {
	root      uintptr
	cs        shaderBytecode
	nodeMask  uint32
	cachedPSO [2]uintptr
	flags     uint32
}

// Dispatch handles the public ComputeShaderBuffer contract, a single
// read/write storage buffer at set 0, binding 0. Use a bounded raw UAV
// rather than a root address so buffer-length queries remain well-defined.
// Run between frames. The submission fence protects all temporary objects.
func (d *Device) Dispatch(code, data []byte, groups [3]uint32) error {
	if d.device == 0 || d.recording || len(code) == 0 || len(data) == 0 || len(data)%4 != 0 || len(data) > 1<<29 {
		return errors.New("D3D12: invalid compute dispatch")
	}
	for _, count := range groups {
		if count == 0 || count > 65535 {
			return errors.New("D3D12: invalid compute workgroup count")
		}
	}
	table := descriptorRange{kind: 1, count: 1} // u0
	params := [...]rootParameter{
		{count: 1, ranges: &table},
		{kind: 2, count: 1, space: 1}, // b1, space1: SPIRV_Cross_NumWorkgroups
	}
	root, err := d.createSignature(rootDescription{count: uint32(len(params)), params: &params[0]})
	if err != nil {
		return err
	}
	defer release(root)
	desc := computePipelineDesc{root: root, cs: shaderBytecode{&code[0], uintptr(len(code))}}
	var state uintptr
	if err := check(call(d.device, 11, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidPipelineState)), uintptr(unsafe.Pointer(&state))), "CreateComputePipelineState"); err != nil {
		return err
	}
	defer release(state)
	upload, err := d.upload(256+len(data), func(dst []byte) {
		copy(dst, unsafe.Slice((*byte)(unsafe.Pointer(&groups)), unsafe.Sizeof(groups)))
		copy(dst[256:], data)
	})
	if err != nil {
		return err
	}
	defer release(upload)
	buf, err := d.newResource(heapDefault, resourceDesc{
		dimension: 1, width: uint64(len(data)), height: 1, depthOrArraySize: 1,
		mipLevels: 1, sampleCount: 1, layout: 1, flags: 4, // ALLOW_UNORDERED_ACCESS
	}, resourceCopyDest, 0)
	if err != nil {
		return err
	}
	defer release(buf)
	readback, err := d.buffer(len(data), heapReadback, resourceCopyDest)
	if err != nil {
		return err
	}
	defer release(readback)
	heap, err := d.descriptorHeap(0, 1, 1)
	if err != nil {
		return err
	}
	defer release(heap)
	uav := struct {
		format, dimension uint32
		first             uint64
		count, stride     uint32
		counter           uint64
		flags             uint32
	}{format: 39, dimension: 1, count: uint32(len(data) / 4), flags: 1} // R32_TYPELESS, RAW
	syscall.SyscallN(method(d.device, 19), d.device, buf, 0, uintptr(unsafe.Pointer(&uav)), cpuStart(heap))
	if err := d.reset(); err != nil {
		return err
	}
	const unorderedAccess = 8
	scalarCall(d.list, 15, buf, 0, upload, 256, uintptr(len(data)))
	d.transition(buf, resourceCopyDest, unorderedAccess)
	d.graphics.unbind()
	scalarCall(d.list, 25, state)
	scalarCall(d.list, 29, root)
	syscall.SyscallN(method(d.list, 28), d.list, 1, uintptr(unsafe.Pointer(&heap)))
	scalarCall(d.list, 31, 0, gpuStart(heap))
	scalarCall(d.list, 37, 1, scalarCall(upload, 11))
	scalarCall(d.list, 14, uintptr(groups[0]), uintptr(groups[1]), uintptr(groups[2]))
	d.transition(buf, unorderedAccess, resourceCopySource)
	scalarCall(d.list, 15, readback, 0, buf, 0, uintptr(len(data)))
	if err := d.submit(); err != nil {
		return err
	}
	src, err := mapBuffer(readback, len(data), true)
	if err != nil {
		return err
	}
	copy(data, src)
	var noWrites [2]uintptr
	syscall.SyscallN(method(readback, 9), readback, 0, uintptr(unsafe.Pointer(&noWrites)))
	return nil
}
