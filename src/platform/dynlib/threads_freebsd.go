//go:build !cgo

package dynlib

// FreeBSD needs its own pthread startup hooks. Until then, return an
// unavailable loader rather than calling libc without valid TLS.
func loaderFunctions() (uintptr, uintptr, uintptr) { return 0, 0, 0 }
