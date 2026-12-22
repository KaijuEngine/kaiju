package gilab

// Old and current luminance from each of two independent donor groups.
// Four adjacent float32 lanes let each matrix weight advance both groups.
type splitFlux struct{ a, b fluxPair }

// The caller supplies disjoint fields, clearing dst before each pass.
// Check matrix dimensions before handing the slices to assembly.
func transferSplit(dst, src []splitFlux, weights []scalar) {
	n := len(src)
	if len(dst) != n || len(weights) != n*n || (n > 0 && len(weights)/n != n) {
		panic("invalid GI transfer dimensions")
	}
	transferSplitNative(dst, src, weights)
}

func transferSplitGo(dst, src []splitFlux, weights []scalar) {
	n := len(src)
	for j, pair := range src {
		for i, w := range weights[j*n : (j+1)*n] {
			dst[i].a.old += w * pair.a.old
			dst[i].a.now += w * pair.a.now
			dst[i].b.old += w * pair.b.old
			dst[i].b.now += w * pair.b.now
		}
	}
}
