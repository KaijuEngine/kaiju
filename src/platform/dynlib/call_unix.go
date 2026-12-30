//go:build (linux || darwin || freebsd) && (amd64 || arm64 || (riscv64 && linux && !android))

package dynlib

import "unsafe"

// A native ABI entry point, not a Go function. The assembly shim runs on
// the system stack, where foreign frames cannot overlap a moving Go stack.
//
//go:linkname trampoline kaijuNativeCall
var trampoline byte

type frame struct {
	fn     uintptr
	args   [12]uintptr
	result uintptr
}

func call(fn uintptr, args ...uintptr) uintptr {
	var f frame
	if len(args) > len(f.args) {
		panic("dynlib: too many arguments")
	}
	f.fn = fn
	copy(f.args[:], args)
	invoke(&f)
	return f.result
}

// CallFloats passes a handle followed by up to three float32 bit patterns.
// The trampoline mirrors argument slots 1..3 into floating point registers.
func CallFloats(fn, first, x, y, z uintptr) { Call4(fn, first, x, y, z) }

func open(name string) Library {
	fn, _, _ := loaderFunctions()
	if fn == 0 {
		return 0
	}
	path := append([]byte(name), 0)
	return Library(Call2(fn, uintptr(unsafe.Pointer(&path[0])), rtldNowLocal))
}
func (l Library) lookup(name string) uintptr {
	_, fn, _ := loaderFunctions()
	symbol := append([]byte(name), 0)
	return Call2(fn, uintptr(l), uintptr(unsafe.Pointer(&symbol[0])))
}
func (l Library) Close() { _, _, fn := loaderFunctions(); Call1(fn, uintptr(l)) }
