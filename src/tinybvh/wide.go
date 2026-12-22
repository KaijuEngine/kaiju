package tinybvh

import (
	"math/bits"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh/internal/simd"
)

// Collapse a binary tree by opening the largest interior child first.
// A tagged reference names a terminal subtree, other references name wide nodes.
const leafTag uint32 = 1 << 31

type leafRange struct{ first, count, block uint32 }

type wideNode struct {
	boxes simd.Boxes
	child [8]uint32
	count int
}

func putLane(dst *simd.Vec, i int, p matrix.Vec3) {
	dst[0][i], dst[1][i], dst[2][i] = p[0], p[1], p[2]
}
func (b *BVH) width() int {
	if b.opts.Layout == Wide4 {
		return 4
	}
	return 8
}
func (b *BVH) repack() {
	if b.paths != nil {
		b.paths.rebuild(b)
	}
	if b.opts.Layout == Binary || len(b.nodes) == 0 {
		b.wide, b.blocks, b.ranges = nil, nil, nil
		return
	}
	b.wide = b.wide[:0]
	b.blocks = b.blocks[:0]
	if b.kind == kindTriangles {
		// A terminal subtree fitting in a single SIMD test needs no child
		// box tests. Only combine contiguous primitive ranges. The binary
		// tree stays intact for packet traversal and refits.
		b.ranges = resized(b.ranges, len(b.nodes))
		for i := len(b.nodes) - 1; i >= 0; i-- {
			n := b.nodes[i]
			span := leafRange{first: n.LeftFirst, count: n.Count}
			if n.Count == 0 {
				l, r := b.ranges[n.LeftFirst], b.ranges[n.LeftFirst+1]
				if l.count > 0 && r.count > 0 && l.first+l.count == r.first && int(l.count+r.count) <= b.width() {
					span.first, span.count = l.first, l.count+r.count
				}
			}
			b.ranges[i] = span
		}
		// Avoid growing the packed slice one block at a time on large meshes.
		b.blocks = slices.Grow(b.blocks, (len(b.prim)+b.width()-1)/b.width())
	}
	b.collapse(0)
}

func (b *BVH) terminal(i uint32) bool {
	return b.nodes[i].Count != 0 || b.kind == kindTriangles && b.ranges[i].count != 0
}

func (b *BVH) packLeaf(i uint32) {
	span := &b.ranges[i]
	span.block = uint32(len(b.blocks))
	width := b.width()
	count := (int(span.count) + width - 1) / width
	b.blocks = slices.Grow(b.blocks, count)[:len(b.blocks)+count]
	for j, id := range b.prim[span.first : span.first+span.count] {
		a, c, d := b.triangle(id)
		t := &b.blocks[int(span.block)+j/width]
		putLane(&t.A, j%width, a)
		putLane(&t.E1, j%width, c.Subtract(a))
		putLane(&t.E2, j%width, d.Subtract(a))
	}
}

func (b *BVH) collapse(root uint32) uint32 {
	n := b.nodes[root]
	if b.terminal(root) {
		if b.kind == kindTriangles {
			b.packLeaf(root)
		}
		return root | leafTag
	}
	ids := [8]uint32{n.LeftFirst, n.LeftFirst + 1}
	count := 2
	for count < b.width() {
		split := -1
		best := matrix.Float(-1)
		for i, id := range ids[:count] {
			c := &b.nodes[id]
			if b.terminal(id) {
				continue
			}
			d := c.Max.Subtract(c.Min)
			area := d[0]*d[1] + d[1]*d[2] + d[2]*d[0]
			if area > best {
				best, split = area, i
			}
		}
		if split < 0 {
			break
		}
		first := b.nodes[ids[split]].LeftFirst
		ids[split], ids[count] = first, first+1
		count++
	}
	index := uint32(len(b.wide))
	b.wide = append(b.wide, wideNode{count: count})
	for i, id := range ids[:count] {
		child := b.collapse(id)
		if b.paths != nil {
			b.paths.steps[id].wide = index
			b.paths.steps[id].lane = uint8(i + 1)
		}
		w := &b.wide[index]
		w.child[i] = child
		putLane(&w.boxes.Min, i, b.nodes[id].Min)
		putLane(&w.boxes.Max, i, b.nodes[id].Max)
	}
	return index
}

func (b *BVH) wideLeaf(id uint32, q *query) bool {
	if b.kind != kindTriangles {
		return b.leaf(id, q)
	}
	span := b.ranges[id]
	width := b.width()
	ray := q.packed()
	for i, left := span.block, int(span.count); left > 0; i, left = i+1, left-width {
		var h simd.Hits
		var mask uint32
		if width == 4 {
			mask = simd.Triangle4(&b.blocks[i], &ray, &h)
		} else {
			mask = simd.Triangle(&b.blocks[i], &ray, &h)
		}
		mask &= (1 << min(left, width)) - 1
		if q.any && mask != 0 {
			return true
		}
		for ; mask != 0; mask &= mask - 1 {
			lane := bits.TrailingZeros32(mask)
			if h.T[lane] < ray.Limit && (!q.frontOnly || (h.Det[lane] < 0) == q.mirrored) {
				ray.Limit = h.T[lane]
				prim := b.prim[span.first+span.count-uint32(left)+uint32(lane)]
				q.record(Hit{h.T[lane], h.U[lane], h.V[lane], prim, NoInstance})
			}
		}
	}
	return false
}

func (q *query) packed() simd.Ray {
	return simd.Ray{Origin: q.ray.Origin, Direction: q.ray.Direction, Limit: q.ray.Limit}
}

func (b *BVH) wideChildren(id uint32, q *query, stack []visit) []visit {
	w := &b.wide[id]
	var t [8]matrix.Float
	var mask uint32
	ray := q.packed()
	if b.opts.Layout == Wide4 {
		mask = simd.Box4(&w.boxes, &ray, &t)
	} else {
		mask = simd.Box(&w.boxes, &ray, &t)
	}
	mask &= (1 << w.count) - 1
	// Push in descending distance order, so the closest child is popped first.
	start := len(stack)
	for ; mask != 0; mask &= mask - 1 {
		i := bits.TrailingZeros32(mask)
		j := len(stack)
		stack = append(stack, visit{})
		for j > start && stack[j-1].near < t[i] {
			stack[j] = stack[j-1]
			j--
		}
		stack[j] = visit{w.child[i], t[i]}
	}
	return stack
}
