//go:build !cgo && (amd64 || arm64 || (riscv64 && !android))

package dynlib

import _ "unsafe"

// A Go-only Linux executable normally uses clone and installs its own TLS.
// libc and driver code require a pthread control block on *every* thread.
// Supply the startup hooks consumed by runtime.rt0_go, newm1 and main in
// Go 1.26/1.27. These are static relocations: init functions run too late.
// The assembly entry points follow the host ABI, including during startup.
//
//go:linkname usePthreads runtime.iscgo
var usePthreads = true

//go:linkname initEntry kaijuThreadInit
var initEntry byte

//go:linkname initHook _cgo_init
var initHook = &initEntry

//go:linkname startEntry kaijuThreadStart
var startEntry byte

//go:linkname startHook _cgo_thread_start
var startHook = &startEntry

//go:linkname setEntry kaijuSetenv
var setEntry byte

//go:linkname setHook runtime._cgo_setenv
var setHook = &setEntry

//go:linkname unsetEntry kaijuUnsetenv
var unsetEntry byte

//go:linkname unsetHook runtime._cgo_unsetenv
var unsetHook = &unsetEntry

// No foreign threads call back into Go through this package. There are
// no callback waiters or thread destructors to register.
//
//go:linkname notifyEntry kaijuNotify
var notifyEntry byte

//go:linkname notifyHook _cgo_notify_runtime_init_done
var notifyHook = &notifyEntry

var key uint64

//go:linkname pthreadKey _cgo_pthread_key_created
var pthreadKey = &key

func noCallbacks() {}

//go:linkname installCallbacks runtime.set_crosscall2
var installCallbacks = noCallbacks

var setG uintptr
