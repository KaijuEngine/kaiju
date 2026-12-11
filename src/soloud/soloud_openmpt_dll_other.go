//go:build !windows

package soloud

// This file corresponds to the non-Windows branches of
// src/audiosource/openmpt/soloud_openmpt_dll.c (SoLoud 20200207).
//
// The C++ has three branches: WINDOWS_VERSION (LoadLibraryA), __vita__
// (openDll() returns NULL — the "platform cannot load libraries" graceful
// path), and a generic dlfcn branch (dlopen("libopenmpt.so")). This shim
// implements the __vita__ branch on every non-Windows platform, for the same
// reason the ALSA backend documents in backend/alsa.go: dlopen from a
// pure-Go thread dies inside glibc's TLS setup (__libc_malloc via
// _dl_open), so attempting the dlfcn path would crash the process instead of
// degrading gracefully. The vita branch is the C++'s own precedent for
// "this platform has no DLL → every shim returns NULL/0".
//
// When the fakecgo follow-up lands (PORTING.md, Phase 12 notes) or the
// kaiju/platform/dynlib trampoline gains a safe dlopen on this platform,
// this file can grow a real dlopen path mirroring the generic branch; until
// then the graceful failure IS the 1:1 behavior of a machine without
// libopenmpt.

// openmptLoadDLL mirrors static int load_dll() on a platform whose openDll()
// returns NULL: the library is never found.
func openmptLoadDLL() bool {
	return false
}

// openmptModuleCreateFromMemory mirrors
// void *openmpt_module_create_from_memory(...) with no DLL: returns 0.
func openmptModuleCreateFromMemory(aFiledata []byte, aFilesize uint32) uintptr {
	return 0
}

// openmptModuleDestroy mirrors void openmpt_module_destroy(void *mod) with
// no DLL: a no-op.
func openmptModuleDestroy(aMod uintptr) {
}

// openmptModuleReadFloatStereo mirrors
// int openmpt_module_read_float_stereo(...) with no DLL: returns 0.
func openmptModuleReadFloatStereo(aMod uintptr, aSamplerate int, aCount int, aLeft []float32, aRight []float32) int {
	return 0
}
