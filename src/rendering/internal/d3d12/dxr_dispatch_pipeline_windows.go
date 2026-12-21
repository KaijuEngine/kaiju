//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iidStateObject           = guid("47016943-fca8-4594-93ea-af258b55346d")
	iidStateObjectProperties = guid("de5fa827-9bf9-4f26-89ff-d7f56fde3860")
)

// Native x64 D3D12_STATE_OBJECT_DESC, subobject descriptors and
// D3D12_DISPATCH_RAYS_DESC. No pointer into these structs is retained by DXR.
type rayStateDesc struct {
	kind, count uint32
	subobjects  *raySubobject
}
type raySubobject struct {
	kind uint32
	desc unsafe.Pointer
}
type rayLibraryDesc struct {
	code    shaderBytecode
	count   uint32
	exports unsafe.Pointer
}
type rayHitGroupDesc struct {
	name                             *uint16
	kind                             uint32
	anyHit, closestHit, intersection *uint16
}
type rayTable struct {
	address, size, stride uint64
}
type dispatchRaysDesc struct {
	genAddress, genSize  uint64
	miss, hit, callable  rayTable
	width, height, depth uint32
}

type rayState struct {
	state, table uintptr
	address      uint64
}

// Each table contains a single record with no local root arguments.
// D3D12 requires 64-byte aligned table starts and 32-byte aligned strides.
const (
	rayRecordSize   = 32
	rayTableSpacing = 64
	rayTableBytes   = 2*rayTableSpacing + rayRecordSize
)

func (d *Device) newRayState(root uintptr, code []byte) (rayState, error) {
	if root == 0 || len(code) == 0 || d.dxr.device == 0 {
		return rayState{}, errors.New("invalid DXR library or global root signature")
	}
	// Export every shader from the one library. All groups inherit the
	// global signature. Secondary lighting uses inline visibility queries
	// in ray generation and requires no recursive TraceRay call.
	lib := rayLibraryDesc{code: shaderBytecode{&code[0], uintptr(len(code))}}
	hitName, _ := windows.UTF16PtrFromString("HitGroup")
	anyHit, _ := windows.UTF16PtrFromString("AnyHit")
	closestHit, _ := windows.UTF16PtrFromString("ClosestHit")
	hit := rayHitGroupDesc{name: hitName, anyHit: anyHit, closestHit: closestHit}
	config := [2]uint32{64, 8} // material payload budget, triangle barycentrics
	depth := uint32(1)
	subobjects := [...]raySubobject{
		{5, unsafe.Pointer(&lib)},
		{11, unsafe.Pointer(&hit)},
		{1, unsafe.Pointer(&root)},
		{9, unsafe.Pointer(&config)},
		{10, unsafe.Pointer(&depth)},
	}
	desc := rayStateDesc{3, uint32(len(subobjects)), &subobjects[0]}
	var s rayState
	hr, _, _ := syscall.SyscallN(method(d.dxr.device, 62), d.dxr.device, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidStateObject)), uintptr(unsafe.Pointer(&s.state)))
	if err := check(hr, "DXR CreateStateObject"); err != nil {
		return rayState{}, err
	}
	if err := d.initRayTable(&s); err != nil {
		release(s.state)
		release(s.table)
		return rayState{}, err
	}
	return s, nil
}

func (d *Device) initRayTable(s *rayState) error {
	var properties uintptr
	hr := call(s.state, 0, uintptr(unsafe.Pointer(iidStateObjectProperties)), uintptr(unsafe.Pointer(&properties)))
	if err := check(hr, "DXR state object properties"); err != nil {
		return err
	}
	defer release(properties)
	table, err := d.buffer(rayTableBytes, heapUpload, resourceGenericRead)
	if err != nil {
		return err
	}
	s.table = table
	s.address = uint64(scalarCall(table, 11))
	dst, err := mapBuffer(table, rayTableBytes, false)
	if err != nil {
		return err
	}
	defer scalarCall(table, 9, 0, 0)
	clear(dst)
	for i, name := range [...]string{"RayGen", "Miss", "HitGroup"} {
		wide, _ := windows.UTF16PtrFromString(name)
		address := call(properties, 3, uintptr(unsafe.Pointer(wide)))
		if address == 0 {
			return fmt.Errorf("DXR missing shader identifier for %s", name)
		}
		// GetShaderIdentifier returns a pointer owned by the state object.
		ptr := *(*unsafe.Pointer)(unsafe.Pointer(&address))
		copy(dst[i*rayTableSpacing:], unsafe.Slice((*byte)(ptr), rayRecordSize))
	}
	return nil
}

func (s *rayState) dispatchDesc(w, h int) dispatchRaysDesc {
	return dispatchRaysDesc{
		genAddress: s.address, genSize: rayRecordSize,
		miss:  rayTable{s.address + rayTableSpacing, rayRecordSize, rayRecordSize},
		hit:   rayTable{s.address + 2*rayTableSpacing, rayRecordSize, rayRecordSize},
		width: uint32(w), height: uint32(h), depth: 1,
	}
}

func (s *rayState) record(list uintptr, w, h int) {
	desc := s.dispatchDesc(w, h)
	scalarCall(list, 75, s.state) // SetPipelineState1
	syscall.SyscallN(method(list, 76), list, uintptr(unsafe.Pointer(&desc)))
}
