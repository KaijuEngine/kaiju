//go:build amd64 && !F64 && !purego && !gilab_local_go

package gilab

import "unsafe"

// The packed kernel loads two adjacent float32 observations per region.
var _ [8]byte = [unsafe.Sizeof(fluxPair{})]byte{}

func transferPairs(dst, src []fluxPair, weights []scalar) {
	n := len(src)
	if len(dst) != n || len(weights) != n*n {
		panic("invalid GI transfer dimensions")
	}
	transferPairsSSE2(dst, src, weights)
}

//go:noescape
func transferPairsSSE2(dst, src []fluxPair, weights []scalar)
