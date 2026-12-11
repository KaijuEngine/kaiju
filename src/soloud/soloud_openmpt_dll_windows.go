//go:build windows

package soloud

// This file corresponds to the WINDOWS_VERSION branch of
// src/audiosource/openmpt/soloud_openmpt_dll.c (SoLoud 20200207).
//
// libopenmpt.dll is loaded at runtime through syscall.NewLazyDLL (the same
// pure-Go technique as window_windows.go and backend/winmm.go — no cgo, no
// import-lib). The three exports are plain C functions; on windows/amd64 and
// windows/arm64 the LazyProc Call path uses the platform's native calling
// convention, which is what those DLLs are built with. (The C++ also supports
// 32-bit x86 builds, where the exports are cdecl; Go's syscall layer on
// windows/386 assumes stdcall, so a mismatched cdecl DLL would misbehave —
// the same limitation every NewLazyDLL consumer in the codebase has.)

import (
	"syscall"
	"unsafe"
)

// openmptDLL mirrors static HMODULE openDll(): LoadLibraryA("libopenmpt.dll").
var openmptDLL = syscall.NewLazyDLL("libopenmpt.dll")

var (
	// openmptProcCreateFromMemory mirrors d_openmpt_module_create_from_memory.
	openmptProcCreateFromMemory = openmptDLL.NewProc("openmpt_module_create_from_memory")
	// openmptProcDestroy mirrors d_openmpt_module_destroy.
	openmptProcDestroy = openmptDLL.NewProc("openmpt_module_destroy")
	// openmptProcReadFloatStereo mirrors d_openmpt_module_read_float_stereo.
	openmptProcReadFloatStereo = openmptDLL.NewProc("openmpt_module_read_float_stereo")
)

// openmptLoadDLL mirrors static int load_dll(): resolve the library and all
// three exports; cache the result (LazyDLL/LazyProc.Find are idempotent and
// memoized, matching the C++ d_* != NULL early-out). Returns false when the
// DLL or any export is missing — the C++ load_dll() returning 0.
func openmptLoadDLL() bool {
	if openmptDLL.Load() != nil {
		return false
	}
	if openmptProcCreateFromMemory.Find() != nil ||
		openmptProcDestroy.Find() != nil ||
		openmptProcReadFloatStereo.Find() != nil {
		return false
	}
	return true
}

// openmptModuleCreateFromMemory mirrors
// void *openmpt_module_create_from_memory(const void *filedata,
// size_t filesize, void *logfunc, void *user, void *ctls): returns 0 (NULL)
// when the DLL is absent, exactly like the C shim.
func openmptModuleCreateFromMemory(aFiledata []byte, aFilesize uint32) uintptr {
	if !openmptLoadDLL() {
		return 0
	}
	var dataPtr uintptr
	if len(aFiledata) > 0 {
		dataPtr = uintptr(unsafe.Pointer(&aFiledata[0]))
	}
	// (The C++ passes the new char[0] pointer for a zero-length image; a
	// NULL/0-size pair is equivalent for the callee — module parsing fails
	// and NULL comes back.)
	mod, _, _ := openmptProcCreateFromMemory.Call(dataPtr, uintptr(aFilesize), 0, 0, 0)
	return mod
}

// openmptModuleDestroy mirrors void openmpt_module_destroy(void *mod): a
// no-op when the DLL is absent, exactly like the C shim.
func openmptModuleDestroy(aMod uintptr) {
	if !openmptLoadDLL() {
		return
	}
	openmptProcDestroy.Call(aMod)
}

// openmptModuleReadFloatStereo mirrors
// int openmpt_module_read_float_stereo(void *mod, int samplerate,
// size_t count, float *left, float *right): returns 0 when the DLL is
// absent, exactly like the C shim.
func openmptModuleReadFloatStereo(aMod uintptr, aSamplerate int, aCount int, aLeft []float32, aRight []float32) int {
	if !openmptLoadDLL() {
		return 0
	}
	if aCount <= 0 || len(aLeft) == 0 || len(aRight) == 0 {
		return 0
	}
	ret, _, _ := openmptProcReadFloatStereo.Call(aMod,
		uintptr(aSamplerate),
		uintptr(aCount),
		uintptr(unsafe.Pointer(&aLeft[0])),
		uintptr(unsafe.Pointer(&aRight[0])))
	return int(int32(ret))
}
