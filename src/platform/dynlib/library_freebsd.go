package dynlib

const rtldNowLocal = 2

//go:cgo_import_dynamic kaiju_dlopen dlopen "libc.so.7"
//go:cgo_import_dynamic kaiju_dlsym dlsym "libc.so.7"
//go:cgo_import_dynamic kaiju_dlclose dlclose "libc.so.7"
