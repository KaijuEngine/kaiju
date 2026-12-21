package recast

import "testing"

// The Go port uses slices for temporary vectors. Verify ownership at the
// Recast operations that retain or grow storage across calls.
func TestMeshStorageOwnership(t *testing.T) {
	src := PolyMesh{Nverts: 1, Npolys: 1, Nvp: 3, Verts: []uint16{1, 2, 3}, Polys: []uint16{0, 0, 0, 0xffff, 0xffff, 0xffff}, Regs: []uint16{5}, Areas: []uint8{3}, Flags: []uint16{6}}
	var dst PolyMesh
	CopyPolyMesh(&src, &dst)
	dst.Verts[0] = 8
	dst.Polys[0] = 9
	dst.Regs[0] = 10
	dst.Areas[0] = 11
	dst.Flags[0] = 12
	if src.Verts[0] != 1 || src.Polys[0] != 0 || src.Regs[0] != 5 || src.Areas[0] != 3 || src.Flags[0] != 6 {
		t.Fatal("copied mesh aliases the source")
	}
	var hf Heightfield
	first := allocSpan(&hf)
	first.Smin = 7
	for range SpansPerPool * 2 {
		allocSpan(&hf)
	}
	if first.Smin != 7 {
		t.Fatal("pool growth invalidated a retained span")
	}
	freeSpan(&hf, first)
	if allocSpan(&hf) != first {
		t.Fatal("free list lost released span")
	}
}
