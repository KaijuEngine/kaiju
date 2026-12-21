// Derived from TinyBVH, Jacco Bikker / Breda University of Applied Sciences (MIT).
package tinybvh

import (
	"errors"

	"kaijuengine.com/matrix"
)

var errLeafSize = errors.New("tinybvh: leaf limit must be positive")

// SplitLeafs subdivides oversized leaves into balanced groups of at most
// maxPrims references. The original primitive order and IDs are preserved.
func (b *BVH) SplitLeafs(maxPrims int) error {
	if maxPrims <= 0 {
		return errLeafSize
	}
	if b == nil || len(b.nodes) == 0 || maxPrims >= len(b.prim) {
		return nil
	}
	e := b.editableTree()
	var split func(i uint32)
	split = func(i uint32) {
		n := e.nodes[i]
		if int(n.count) <= maxPrims {
			return
		}
		groups := (int(n.count) + maxPrims - 1) / maxPrims
		left := uint32(groups / 2 * maxPrims)
		a, c := n, n
		a.count = left
		c.left += left
		c.count -= left
		// Spatial references can be clipped within this leaf. Intersect
		// the subset bounds with the original box to keep that restriction.
		for _, child := range []*buildNode{&a, &c} {
			box := b.primitiveBounds(b.prim[child.left])
			for _, id := range b.prim[child.left+1 : child.left+child.count] {
				box = mergeBoxes(box, b.primitiveBounds(id))
			}
			if b.spatial {
				box.Min = matrix.Vec3Max(n.Min, box.Min)
				box.Max = matrix.Vec3Min(n.Max, box.Max)
			}
			child.Bounds = box
		}
		first := uint32(len(e.nodes))
		e.nodes[i] = buildNode{Bounds: n.Bounds, left: first, right: first + 1}
		e.nodes = append(e.nodes, a, c)
		split(first)
		split(first + 1)
	}
	for i := range b.nodes {
		split(uint32(i))
	}
	if len(e.nodes) == len(b.nodes) {
		return nil
	}
	var next BVH
	e.emit(&next, 0)
	if next.Depth() >= 512 {
		return errors.New("tinybvh: leaf split exceeds depth limit")
	}
	b.nodes, b.prim = next.nodes, next.prim
	b.repack()
	return nil
}

// MergeLeafs collapses sibling leaves if their combined SAH cost would
// not increase and their combined reference count fits maxPrims.
func (b *BVH) MergeLeafs(maxPrims int) error {
	if maxPrims <= 0 {
		return errLeafSize
	}
	if b == nil || len(b.nodes) == 0 || maxPrims == 1 {
		return nil
	}
	e := b.editableTree()
	// A loaded tree can have leaf ranges in any order. Linearize them
	// during the bottom-up pass so every collapsed range is contiguous.
	offset := 0
	var visit func(i uint32)
	visit = func(i uint32) {
		n := &e.nodes[i]
		if n.count != 0 {
			for j, id := range b.prim[n.left : n.left+n.count] {
				e.fragments[offset+j].ID = id
			}
			n.left = uint32(offset)
			offset += int(n.count)
			return
		}
		visit(n.left)
		visit(n.right)
		a, c := e.nodes[n.left], e.nodes[n.right]
		count := a.count + c.count
		if a.count == 0 || c.count == 0 || int(count) > maxPrims {
			return
		}
		area := halfArea(n.Bounds)
		merged := area * matrix.Float(count) * b.opts.IntersectionCost
		separate := area*b.opts.TraversalCost + (halfArea(a.Bounds)*matrix.Float(a.count)+halfArea(c.Bounds)*matrix.Float(c.count))*b.opts.IntersectionCost
		if merged <= separate {
			n.left, n.count = a.left, count
		}
	}
	visit(0)
	e.emit(b, 0)
	b.repack()
	return nil
}
