//go:build !amd64 || F64 || purego || gilab_local_go

package gilab

func transferPairs(dst, src []fluxPair, weights []scalar) {
	transferPairsGo(dst, src, weights)
}
