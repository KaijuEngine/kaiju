package gilab

// Transfer both observations through the same donor-major matrix. The
// caller supplies disjoint fields, with dst cleared before the first pass.
// Keep donor order identical in both implementations for reproducibility.
func transferPairsGo(dst, src []fluxPair, weights []scalar) {
	n := len(src)
	for j, pair := range src {
		for i, w := range weights[j*n : (j+1)*n] {
			dst[i].old += w * pair.old
			dst[i].now += w * pair.now
		}
	}
}
