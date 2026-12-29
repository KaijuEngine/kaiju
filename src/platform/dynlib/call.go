package dynlib

import "runtime"

// Uint32 packs a native uint32_t or flag argument for CallN. RV64 requires
// sign extension from bit 31 even for unsigned integers. Only the caller
// knows the argument's width once pointers and integers share a call frame.
func Uint32[T ~uint32](v T) uintptr {
	if runtime.GOARCH == "riscv64" {
		return uintptr(int32(v))
	}
	return uintptr(v)
}

// CallN functions use fixed arities because //go:uintptrescapes on a
// variadic function forces the entire argument slice onto the heap.
// Pass pointers directly as uintptr(unsafe.Pointer(p)) in the call
// expression. The compiler then keeps their storage stable and reachable
// until the native call returns. Never store converted pointers in locals.

//go:uintptrescapes
func Call0(fn uintptr) uintptr { return call(fn) }

//go:uintptrescapes
func Call1(fn, a0 uintptr) uintptr { return call(fn, a0) }

//go:uintptrescapes
func Call2(fn, a0, a1 uintptr) uintptr { return call(fn, a0, a1) }

//go:uintptrescapes
func Call3(fn, a0, a1, a2 uintptr) uintptr { return call(fn, a0, a1, a2) }

//go:uintptrescapes
func Call4(fn, a0, a1, a2, a3 uintptr) uintptr { return call(fn, a0, a1, a2, a3) }

//go:uintptrescapes
func Call5(fn, a0, a1, a2, a3, a4 uintptr) uintptr { return call(fn, a0, a1, a2, a3, a4) }

//go:uintptrescapes
func Call6(fn, a0, a1, a2, a3, a4, a5 uintptr) uintptr { return call(fn, a0, a1, a2, a3, a4, a5) }

//go:uintptrescapes
func Call7(fn, a0, a1, a2, a3, a4, a5, a6 uintptr) uintptr {
	return call(fn, a0, a1, a2, a3, a4, a5, a6)
}

//go:uintptrescapes
func Call8(fn, a0, a1, a2, a3, a4, a5, a6, a7 uintptr) uintptr {
	return call(fn, a0, a1, a2, a3, a4, a5, a6, a7)
}

//go:uintptrescapes
func Call9(fn, a0, a1, a2, a3, a4, a5, a6, a7, a8 uintptr) uintptr {
	return call(fn, a0, a1, a2, a3, a4, a5, a6, a7, a8)
}

//go:uintptrescapes
func Call10(fn, a0, a1, a2, a3, a4, a5, a6, a7, a8, a9 uintptr) uintptr {
	return call(fn, a0, a1, a2, a3, a4, a5, a6, a7, a8, a9)
}

//go:uintptrescapes
func Call11(fn, a0, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10 uintptr) uintptr {
	return call(fn, a0, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10)
}

//go:uintptrescapes
func Call12(fn, a0, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11 uintptr) uintptr {
	return call(fn, a0, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11)
}
