//go:build (linux || freebsd) && (amd64 || arm64 || (riscv64 && linux && !android))

package dynlib

import "unsafe"

// The runtime switches stacks and releases the scheduler while the driver
// is blocked. The Linux !cgo startup hooks supply real pthread TLS.
//
//go:linkname nativeCall runtime.cgocall
//go:noescape
func nativeCall(fn, arg unsafe.Pointer) int32

func invoke(f *frame) { nativeCall(unsafe.Pointer(&trampoline), unsafe.Pointer(f)) }
