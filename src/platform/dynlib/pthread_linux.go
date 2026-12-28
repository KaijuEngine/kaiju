//go:build !cgo && !android && (amd64 || arm64 || riscv64)

package dynlib

//go:cgo_import_dynamic kd_malloc malloc "libc.so.6"
//go:cgo_import_dynamic kd_free free "libc.so.6"
//go:cgo_import_dynamic kd_abort abort "libc.so.6"
//go:cgo_import_dynamic kd_setenv setenv "libc.so.6"
//go:cgo_import_dynamic kd_unsetenv unsetenv "libc.so.6"
//go:cgo_import_dynamic kd_sigfillset sigfillset "libc.so.6"
//go:cgo_import_dynamic kd_mask pthread_sigmask "libpthread.so.0"
//go:cgo_import_dynamic kd_attr_init pthread_attr_init "libpthread.so.0"
//go:cgo_import_dynamic kd_attr_size pthread_attr_getstacksize "libpthread.so.0"
//go:cgo_import_dynamic kd_detach pthread_attr_setdetachstate "libpthread.so.0"
//go:cgo_import_dynamic kd_create pthread_create "libpthread.so.0"
//go:cgo_import_dynamic kd_attr_destroy pthread_attr_destroy "libpthread.so.0"
