//go:build !amd64 || F64 || purego || gilab_local_go

package gilab

func transferSplitNative(dst, src []splitFlux, weights []scalar) {
	transferSplitGo(dst, src, weights)
}
