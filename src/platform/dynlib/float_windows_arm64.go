package dynlib

import "unsafe"

//go:linkname floatEntry kaijuWinFloat
var floatEntry byte

func CallFloats(fn, first, x, y, z uintptr) {
	Call5(uintptr(unsafe.Pointer(&floatEntry)), first, x, y, z, fn)
}
