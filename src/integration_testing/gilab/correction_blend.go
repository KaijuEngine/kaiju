package gilab

// The first two layers have their own direct and paired RGB updates.
// Only the remaining four bounces share all three reconstruction weights.
func correctionBlendGo(dst, prev, fresh *layers, oldWeight, resolvedWeight, freshWeight scalar) {
	for b := 2; b <= bounces; b++ {
		for k := range 3 {
			dst[b][k] = dst[b][k]*oldWeight + prev[b][k]*resolvedWeight + fresh[b][k]*freshWeight
		}
	}
}
