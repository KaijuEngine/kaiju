package dynlib

import "unsafe"

// DarwinCall describes the native register groups used by AppKit. A CGFloat
// pair travels in FP registers. An NSRect travels in memory on Intel and as
// a homogeneous group of four floating point values on Apple Silicon.
type DarwinCall struct {
	Function uintptr
	Integer  [6]uintptr
	Float    [4]float64
	Result   uintptr
	Returned [4]float64
}

//go:linkname darwinEntry kaijuDarwinCall
var darwinEntry byte

func (f *DarwinCall) Invoke() {
	callLibc(uintptr(unsafe.Pointer(&darwinEntry)), unsafe.Pointer(f), 0, 0)
}
