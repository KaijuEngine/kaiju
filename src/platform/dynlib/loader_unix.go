//go:build (darwin || (linux && !cgo) || (freebsd && cgo)) && (amd64 || arm64 || (riscv64 && linux && !android))

package dynlib

import "unsafe"

//go:linkname dlOpen kaijuDlopen
var dlOpen byte

//go:linkname dlSym kaijuDlsym
var dlSym byte

//go:linkname dlClose kaijuDlclose
var dlClose byte

func loaderFunctions() (uintptr, uintptr, uintptr) {
	return uintptr(unsafe.Pointer(&dlOpen)), uintptr(unsafe.Pointer(&dlSym)), uintptr(unsafe.Pointer(&dlClose))
}
