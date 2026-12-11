//go:build cgo && (linux || freebsd)

package dynlib

// Mixed builds must use the toolchain's pthread hooks.
import _ "runtime/cgo"
