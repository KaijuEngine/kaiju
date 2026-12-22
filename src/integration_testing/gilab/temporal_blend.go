//go:build !amd64 || !gilab_temporal_sse || purego || F64

package gilab

func blendHigher(dst, prev, fresh *layers, mix, alpha scalar) {
	blendHigherGo(dst, prev, fresh, mix, alpha)
}
