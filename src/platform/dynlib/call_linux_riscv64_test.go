//go:build !android

package dynlib

import (
	"math"
	"testing"
	"unsafe"
)

// Exercise both halves of the native ABI without a window or graphics driver.
func TestRISCVNativeArguments(t *testing.T) {
	libc, err := Open("libc.so.6")
	if err != nil {
		t.Fatal(err)
	}
	defer libc.Close()
	format, err := libc.Lookup("snprintf")
	if err != nil {
		t.Fatal(err)
	}
	// Print whole machine words so a 32-bit conversion in libc cannot
	// hide missing sign extension. The last four arguments are on the stack.
	type flags uint32
	var out [80]byte
	pattern := []byte("%lx %lx %lx %lx %lx %lx %lx %lx %lx\x00")
	n := Call12(format, uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)),
		uintptr(unsafe.Pointer(&pattern[0])), Uint32(uint32(0x80000000)), 2, 3, 4,
		Uint32(flags(0x7fffffff)), Uint32(flags(0xffffffff)), 7, 8, 0x1234567880000000)
	const want = "ffffffff80000000 2 3 4 7fffffff ffffffffffffffff 7 8 1234567880000000"
	if n != uintptr(len(want)) || string(out[:n]) != want {
		t.Fatalf("snprintf returned %d, buffer %q", n, out)
	}

	libm, err := Open("libm.so.6")
	if err != nil {
		t.Fatal(err)
	}
	defer libm.Close()
	modf, err := libm.Lookup("modff")
	if err != nil {
		t.Fatal(err)
	}
	// modff receives its pointer in A0 and float in FA0. A missing
	// NaN-box on the single-precision argument changes the result.
	var whole float32
	Call2(modf, uintptr(unsafe.Pointer(&whole)), uintptr(math.Float32bits(-14.25)))
	if whole != -14 {
		t.Fatalf("integer part = %v, want -14", whole)
	}
}
