//go:build amd64 && !F64 && !purego && !gilab_local_go

package gilab

import "unsafe"

var _ [16]byte = [unsafe.Sizeof(splitFlux{})]byte{}

//go:noescape
func transferSplitNative(dst, src []splitFlux, weights []scalar)
