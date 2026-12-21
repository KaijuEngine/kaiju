//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Vtable slots include all inherited methods, including IUnknown. The object
// addresses are native COM references. Pass Go addresses as conversions at
// the call site so they stay live and stationary through the syscall.
//
//go:uintptrescapes
func call(obj uintptr, slot int, args ...uintptr) uintptr {
	return scalarCall(obj, slot, args...)
}

// scalarCall accepts only integer values and native addresses. For Go pointers
// use call or convert directly in syscall.SyscallN at the command site.
func scalarCall(obj uintptr, slot int, args ...uintptr) uintptr {
	// The largest method used here fits on the stack. Pointer-heavy
	// commands in the frame loop call SyscallN directly so the compiler
	// keeps descriptors live for the duration of the syscall only.
	var argv [16]uintptr
	argv[0] = obj
	copy(argv[1:], args)
	result, _, _ := syscall.SyscallN(method(obj, slot), argv[:1+len(args)]...)
	return result
}

func desktopMethod(obj uintptr, slot int) uintptr {
	object := *(*unsafe.Pointer)(unsafe.Pointer(&obj))
	table := *(*unsafe.Pointer)(object)
	fn := *(*uintptr)(unsafe.Add(table, uintptr(slot)*unsafe.Sizeof(obj)))
	return fn
}

func check(hr uintptr, op string) error {
	if int32(hr) < 0 {
		return fmt.Errorf("%s: HRESULT 0x%08x", op, uint32(hr))
	}
	return nil
}

func release(obj uintptr) {
	if obj != 0 {
		scalarCall(obj, 2) // IUnknown::Release
	}
}

func guid(id string) *windows.GUID {
	if id[0] != '{' {
		id = "{" + id + "}"
	}
	value, err := windows.GUIDFromString(id)
	if err != nil {
		panic(err) // Only SDK interface identifiers are passed here.
	}
	return &value
}

var (
	iidFactory4            = guid("1bc6ea02-ef36-464f-bf0c-21ca39e5168a")
	iidAdapter             = guid("2411e7e1-12ac-4ccf-bd14-9798e8534dc0")
	iidSwapChain3          = guid("94d99bdb-f1f8-4ab0-b236-7da0170edab1")
	iidDevice              = guid("189819f1-1db6-4b57-be54-1821339b85f7")
	iidQueue               = guid("0ec870a6-5d7e-4c22-8cfc-5baae07616ed")
	iidAllocator           = guid("6102dee4-af59-4b09-b999-b44d73f09b24")
	iidGraphicsCommandList = guid("5b160d0f-ac1b-4185-8ba8-b3ae42a5a455")
	iidFence               = guid("0a753dcf-c4d8-4b91-adf6-be5a60d95a76")
	iidDescriptorHeap      = guid("8efb471d-616c-4f49-90f7-127bb763fa51")
	iidResource            = guid("696442be-a72e-4059-bc79-5b5c98040fad")
)

func (d *Device) descriptorHeap(kind, count, flags uint32) (uintptr, error) {
	desc := [4]uint32{kind, count, flags, 0}
	var heap uintptr
	hr := call(d.device, 14, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidDescriptorHeap)), uintptr(unsafe.Pointer(&heap)))
	return heap, check(hr, "CreateDescriptorHeap")
}

// MSVC returns descriptor handle structs through a hidden output pointer
// following 'this', even for a struct containing only one pointer.
func cpuStart(heap uintptr) uintptr {
	var handle uintptr
	syscall.SyscallN(method(heap, cpuHeapSlot), heap, uintptr(unsafe.Pointer(&handle)))
	return handle
}

func gpuStart(heap uintptr) uintptr {
	var handle uintptr
	syscall.SyscallN(method(heap, 10), heap, uintptr(unsafe.Pointer(&handle)))
	return handle
}
