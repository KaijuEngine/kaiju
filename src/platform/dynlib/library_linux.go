//go:build linux && !android && !cgo

package dynlib

const rtldNowLocal = 2

//go:cgo_import_dynamic kaiju_dlopen dlopen "libdl.so.2"
//go:cgo_import_dynamic kaiju_dlsym dlsym "libdl.so.2"
//go:cgo_import_dynamic kaiju_dlclose dlclose "libdl.so.2"
