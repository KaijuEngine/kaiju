// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"errors"

	"kaijuengine.com/tinybvh"
)

// Scene owns the mutable top level. GPU frames only see serialized copies.
// Each instance's primitive range follows the order of its input mesh.
type Scene struct {
	Tree  *tinybvh.BVH
	count int
}

type Changes struct {
	Rebuilt bool
	Refits  int
}

func (s *Scene) Update(placements []tinybvh.Instance) (Changes, error) {
	var c Changes
	if len(placements) == 0 {
		return c, errors.New("patches: empty scene")
	}
	if s.Tree == nil || s.count != len(placements) {
		tree, err := tinybvh.NewTLAS(placements, tinybvh.Options{LeafSize: 1})
		if err != nil {
			return c, err
		}
		s.Tree, s.count = tree, len(placements)
		c.Rebuilt = true
		return c, nil
	}
	for i, p := range placements {
		// Compare both the transform and the referenced BLAS. Unchanged
		// placement counts alone cannot distinguish a wall from its debris.
		if s.Tree.InstanceAt(uint32(i)) == p {
			continue
		}
		if _, err := s.Tree.UpdateInstance(uint32(i), p); err != nil {
			return c, err
		}
		c.Refits++
	}
	return c, nil
}

// Thread each binary hierarchy with escape links. Leaf payloads reference
// slots in the placement table or primitive indices local to a shared BLAS.
func appendTree(w []uint32, tree *tinybvh.BVH) []uint32 {
	nodes := uint32(len(w))
	refs := nodes + nodeWords*uint32(tree.NodeCount())
	w = append(w, make([]uint32, nodeWords*tree.NodeCount()+tree.ReferenceCount())...)
	var visit func(uint32, uint32)
	visit = func(index, escape uint32) {
		node := tree.NodeAt(index)
		at := nodes + nodeWords*index
		put(w[at:], node.Min)
		put(w[at+4:], node.Max)
		w[at+3], w[at+7] = escape, node.Count
		if node.Count > 0 {
			w[at+8] = refs + node.LeftFirst
			return
		}
		left := nodes + nodeWords*node.LeftFirst
		w[at+8] = left
		visit(node.LeftFirst, left+nodeWords)
		visit(node.LeftFirst+1, escape)
	}
	visit(0, 0)
	for i := 0; i < tree.ReferenceCount(); i++ {
		w[int(refs)+i] = tree.PrimitiveAt(uint32(i))
	}
	return w
}

const instanceWords = 14

func (s *Scene) pack(total int) ([]uint32, error) {
	return s.packInto(nil, total, nil)
}

// Include shared meshes once, even when multiple placements reference them.
func (s *Scene) treeWords(p *packing) int {
	words := func(t *tinybvh.BVH) int { return nodeWords*t.NodeCount() + t.ReferenceCount() }
	n := p.end(LightOffset + LightWords + words(s.Tree) + s.count*instanceWords)
	seen := make(map[*tinybvh.BVH]bool)
	for i := 0; i < s.count; i++ {
		tree := s.Tree.InstanceAt(uint32(i)).BLAS
		if !seen[tree] {
			n += words(tree)
			seen[tree] = true
		}
	}
	return p.end(n)
}

func (s *Scene) packInto(dst []uint32, total int, layout *packing) ([]uint32, error) {
	if s.Tree == nil {
		return nil, errors.New("patches: scene not initialized")
	}
	w := append(dst[:0], make([]uint32, LightOffset+LightWords)...)
	w[16] = uint32(len(w))
	w = appendTree(w, s.Tree)
	base := len(w)
	w[17] = uint32(base)
	w = layout.pad(append(w, make([]uint32, s.count*instanceWords)...))
	roots := make(map[*tinybvh.BVH]uint32)
	first := 0
	for i := 0; i < s.count; i++ {
		p := s.Tree.InstanceAt(uint32(i))
		root, ok := roots[p.BLAS]
		if !ok {
			root = uint32(len(w))
			roots[p.BLAS] = root
			w = layout.mesh(w, p.BLAS)
		}
		at := base + i*instanceWords
		w[at], w[at+1] = root, uint32(first)
		inv := p.Transform
		inv.Inverse()
		for k := 0; k < 4; k++ {
			for axis := 0; axis < 3; axis++ {
				w[at+2+3*k+axis] = bits(inv[4*k+axis])
			}
		}
		first += p.BLAS.PrimitiveCount()
	}
	if first != total {
		return nil, errors.New("patches: placement primitive count mismatch")
	}
	w = layout.pad(w)
	w[18] = uint32(len(w))
	return w, nil
}
