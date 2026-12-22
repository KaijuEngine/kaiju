//go:build !amd64 || F64 || purego || gilab_local_go

package gilab

func correctionBlend(dst, prev, fresh *layers, oldWeight, resolvedWeight, freshWeight scalar) {
	correctionBlendGo(dst, prev, fresh, oldWeight, resolvedWeight, freshWeight)
}
