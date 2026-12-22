package gilab

import (
	"cmp"
	"slices"

	"kaijuengine.com/matrix"
)

// A software BVH over the lab's analytic rectangles. Keep the reference
// tracer independent, including its brute-force intersection tests.
type faceBVH struct {
	nodes   []boundsNode
	ids     []int
	faces   []face
	packets []slab4
	// Experiment 21 can replace only traversal while retaining the
	// frozen receiver layout. The reference tracer never sees this BVH.
	triangleTrace func(p, d vec, limit scalar) hit
}
type boundsNode struct {
	lo, hi     vec
	first, end int
	skip       int // next node after this subtree, for stackless traversal
}

func buildBVH(w *world) *faceBVH {
	b := &faceBVH{ids: make([]int, len(w.faces)), faces: w.faces}
	for i := range b.ids {
		b.ids[i] = i
	}
	var split func(int, int)
	split = func(first, end int) {
		f := w.faces[b.ids[first]]
		node := boundsNode{lo: f.origin, hi: f.end}
		for _, id := range b.ids[first+1 : end] {
			f := &w.faces[id]
			node.lo = matrix.Vec3Min(node.lo, f.origin)
			node.hi = matrix.Vec3Max(node.hi, f.end)
		}
		idx := len(b.nodes)
		b.nodes = append(b.nodes, node)
		if end-first <= 4 {
			node.first, node.end = first, end
		} else {
			extent := node.hi.Subtract(node.lo)
			axis := 0
			for i := 1; i < 3; i++ {
				if extent[i] > extent[axis] {
					axis = i
				}
			}
			slices.SortFunc(b.ids[first:end], func(i, j int) int {
				a, c := &w.faces[i], &w.faces[j]
				return cmp.Compare(a.origin[axis]+a.end[axis], c.origin[axis]+c.end[axis])
			})
			mid := (first + end) / 2
			split(first, mid)
			split(mid, end)
		}
		node.skip = len(b.nodes)
		// Keep zero-thickness faces and shared edges inside the slab test.
		for i := range 3 {
			node.lo[i] -= .00001
			node.hi[i] += .00001
		}
		b.nodes[idx] = node
	}
	split(0, len(b.ids))
	return b
}

func (n *boundsNode) intersects(p, inv vec, far scalar) bool {
	near := scalar(0)
	for i := range 3 {
		a, b := (n.lo[i]-p[i])*inv[i], (n.hi[i]-p[i])*inv[i]
		near = max(near, min(a, b))
		far = min(far, max(a, b))
		if near > far {
			return false
		}
	}
	return true
}

func (b *faceBVH) trace(faces []face, p, d vec, limit scalar) hit {
	if b.triangleTrace != nil {
		return b.triangleTrace(p, d, limit)
	}
	var inv vec
	for i, v := range d {
		if v == 0 {
			inv[i] = matrix.FloatMax
		} else {
			inv[i] = 1 / v
		}
	}
	h := hit{face: -1}
	for k := 0; k < len(b.nodes); {
		node := &b.nodes[k]
		if !(k == 0 && b.packets != nil && node.end != 0) && !node.intersects(p, inv, limit) {
			k = node.skip
			continue
		}
		k++
		ids := b.ids[node.first:node.end]
		if b.packets != nil && node.end > 0 {
			var scratch [64]int
			k = node.skip
			ids = b.candidates(node, &p, &inv, limit, scratch[:0])
		}
		for _, id := range ids {
			f := &faces[id]
			if d[f.axis]*f.sign >= 0 {
				continue
			}
			t := (f.origin[f.axis] - p[f.axis]) / d[f.axis]
			if t <= 0 || t > limit || t == limit && (h.face < 0 || id >= h.face) {
				continue
			}
			u, v := p[f.u]+d[f.u]*t, p[f.v]+d[f.v]*t
			if u < f.origin[f.u] || u > f.end[f.u] || v < f.origin[f.v] || v > f.end[f.v] {
				continue
			}
			limit, h.face = t, id
			h.pos[f.axis], h.pos[f.u], h.pos[f.v] = f.origin[f.axis], u, v
		}
	}
	return h
}
