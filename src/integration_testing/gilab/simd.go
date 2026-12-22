package gilab

import "math/bits"

// Four adjacent BVH face bounds, interleaved by axis for packed slab tests.
// A positive lane is only a candidate. Go still computes the exact intersection,
// backface check, original face ID tie break and shadow distance limit.
type slab4 struct {
	lo, hi [3][4]scalar
}

func (b *faceBVH) simdBytes() int { return storage(b.packets) }

func (b *faceBVH) candidates(n *boundsNode, p, inv *vec, limit scalar, ids []int) []int {
	start := n.first / 4
	mask := intersectPackets(&b.packets[start], (n.end+3)/4-start, p, inv, limit) >> (n.first % 4)
	for mask != 0 {
		i := n.first + bits.TrailingZeros64(mask)
		if i >= n.end {
			break
		}
		ids = append(ids, b.ids[i])
		mask &= mask - 1
	}
	return ids
}

func (b *faceBVH) enableSIMD() bool {
	if !packedSlabs {
		return false
	}
	if b.packets != nil {
		return true
	}
	b.packets = make([]slab4, (len(b.ids)+3)/4)
	for i, id := range b.ids {
		f := &b.faces[id]
		for axis := range 3 {
			b.packets[i/4].lo[axis][i%4] = f.origin[axis] - .00001
			b.packets[i/4].hi[axis][i%4] = f.end[axis] + .00001
		}
	}
	// Combine adjacent leaves while their packets still fit one 64-bit
	// result. First/last packets can straddle a subtree boundary. Traversal
	// masks the leading lanes and stops at the original exclusive end.
	for k := 0; k < len(b.nodes); {
		n := &b.nodes[k]
		left := k
		for b.nodes[left].end == 0 {
			left++
		}
		first, end := b.nodes[left].first, b.nodes[n.skip-1].end
		if (end+3)/4-first/4 <= 16 {
			n.first, n.end = first, end
			k = n.skip
		} else {
			k++
		}
	}
	return true
}
