package dynlib

import "unsafe"

const rtldNowLocal = 6

//go:cgo_import_dynamic kaiju_dlopen dlopen "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic kaiju_dlsym dlsym "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic kaiju_dlclose dlclose "/usr/lib/libSystem.B.dylib"

// Use the same libc stack transition as syscall on Go 1.26 and 1.27.
//
//go:linkname callLibc syscall.syscall
//go:noescape
func callLibc(fn uintptr, arg unsafe.Pointer, unused1, unused2 uintptr) (uintptr, uintptr, uintptr)

func invoke(f *frame) {
	callLibc(uintptr(unsafe.Pointer(&trampoline)), unsafe.Pointer(f), 0, 0)
}
