//go:build amd64 && !F64 && !purego && !gilab_local_go

package gilab

import "unsafe"

// The assembly reads six tightly packed RGB triples with float32 lanes.
var _ [6]vec = layers{}
var _ [12]byte = [unsafe.Sizeof(vec{})]byte{}

//go:noescape
func correctionBlend(dst, prev, fresh *layers, oldWeight, resolvedWeight, freshWeight scalar)
