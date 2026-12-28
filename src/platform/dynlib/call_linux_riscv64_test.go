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
	// The last four arguments cross the register/stack boundary.
	var out [32]byte
	pattern := []byte("%lu%lu%lu%lu%lu%lu%lu%lu%lu\x00")
	n := Call12(format, uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)),
		uintptr(unsafe.Pointer(&pattern[0])), 1, 2, 3, 4, 5, 6, 7, 8, 9)
	if n != 9 || string(out[:9]) != "123456789" {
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
