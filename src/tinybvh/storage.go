package tinybvh

import "unsafe"

// StorageBytes reports owned backing-array capacity for this tree only.
// Excludes borrowed vertices, indices, any referenced BLAS,
// callbacks, the BVH header, allocator overhead and temporary build buffers.
func (b *BVH) StorageBytes() int {
	if b == nil {
		return 0
	}
	n := cap(b.nodes)*int(unsafe.Sizeof(b.nodes[0])) + cap(b.prim)*int(unsafe.Sizeof(b.prim[0])) +
		cap(b.wide)*int(unsafe.Sizeof(b.wide[0])) + cap(b.blocks)*int(unsafe.Sizeof(b.blocks[0])) +
		cap(b.ranges)*int(unsafe.Sizeof(b.ranges[0]))
	n += cap(b.instances)*int(unsafe.Sizeof(b.instances[0])) + cap(b.boxes)*int(unsafe.Sizeof(b.boxes[0]))
	if p := b.paths; p != nil {
		n += cap(p.leaves)*int(unsafe.Sizeof(p.leaves[0])) + cap(p.steps)*int(unsafe.Sizeof(p.steps[0]))
	}
	return n
}
