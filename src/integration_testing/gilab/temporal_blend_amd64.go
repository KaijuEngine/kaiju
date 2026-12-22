//go:build amd64 && gilab_temporal_sse && !purego && !F64

package gilab

// The SSE2 offsets assume six tightly packed RGB triples with float32 lanes.
var _ [6]vec = layers{}

//go:noescape
func blendHigher(dst, prev, fresh *layers, mix, alpha scalar)
