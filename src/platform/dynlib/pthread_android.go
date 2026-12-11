//go:build !cgo && (amd64 || arm64)

package dynlib

//go:cgo_import_dynamic kd_malloc malloc "libc.so"
//go:cgo_import_dynamic kd_free free "libc.so"
//go:cgo_import_dynamic kd_abort abort "libc.so"
//go:cgo_import_dynamic kd_setenv setenv "libc.so"
//go:cgo_import_dynamic kd_unsetenv unsetenv "libc.so"
//go:cgo_import_dynamic kd_sigfillset sigfillset "libc.so"
//go:cgo_import_dynamic kd_mask pthread_sigmask "libc.so"
//go:cgo_import_dynamic kd_attr_init pthread_attr_init "libc.so"
//go:cgo_import_dynamic kd_attr_size pthread_attr_getstacksize "libc.so"
//go:cgo_import_dynamic kd_detach pthread_attr_setdetachstate "libc.so"
//go:cgo_import_dynamic kd_create pthread_create "libc.so"
//go:cgo_import_dynamic kd_attr_destroy pthread_attr_destroy "libc.so"
