//go:build (!amd64 && (!arm64 || !gilab_neon)) || purego || F64

package gilab

const packedSlabs = false

func intersectPackets(start *slab4, count int, p, inv *vec, limit scalar) uint64 {
	panic("packed slab tests unavailable")
}
