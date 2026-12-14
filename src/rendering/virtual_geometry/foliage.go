package virtual_geometry

import "kaijuengine.com/matrix"

// BuildFoliage cooks a static alpha-tested section. Pack small connected
// cards whole, without welding separate faces, thinning leaves or changing
// winding. Only planar interiors with affine UVs and constant vertex alpha
// can simplify. Material selection and two-sided rasterization stay with
// the caller. Alpha-blended sections require their original draw order.
func BuildFoliage(verts []Vertex, indices []uint32, locked map[matrix.Vec3]bool) (*Hierarchy, error) {
	return build(verts, indices, locked, true)
}

type cardSize struct{ triangles, vertices int }

// orderCards collects triangles sharing source vertices, preserving the
// Morton order of their first triangles. Oversized islands continue to use
// the ordinary spatial partitioner. Return packing budgets at card starts.
func orderCards(in []uint32, order []triangleEntry) []cardSize {
	parent := make([]int, len(order))
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	owner := make(map[uint32]int, len(in)/2)
	for i, t := range order {
		parent[i] = i
		for _, id := range in[t.first : t.first+3] {
			if prev, ok := owner[id]; ok {
				a, c := root(prev), root(i)
				parent[max(a, c)] = min(a, c)
			} else {
				owner[id] = i
			}
		}
	}
	sizes := make([]cardSize, len(order))
	for _, i := range owner {
		sizes[root(i)].vertices++
	}
	for i := range order {
		parent[i] = root(i)
		sizes[parent[i]].triangles++
	}
	next := make([]int, len(order))
	starts := make([]cardSize, len(order))
	packed := make([]triangleEntry, len(order))
	at := 0
	for i, t := range order {
		first := parent[i]
		size := sizes[first]
		if size.triangles > MaxClusterTriangles || size.vertices > MaxClusterVertices {
			packed[at] = t
			at++
			continue
		}
		if i == first {
			starts[at] = size
			next[first] = at
			at += size.triangles
		}
		t.key = order[first].key
		packed[next[first]] = t
		next[first]++
	}
	copy(order, packed)
	return starts
}

// A planar fan with one affine UV mapping gives the same interpolated
// texture coordinates after retriangulation. Compare cross products without
// division. Any uncertainty keeps the original triangles and alpha coverage.
func (s *simplifier) affineCardFan(b *builder, p *point) bool {
	center := b.verts[p.source]
	base := p.ring[0]
	n := s.faces[base.face].normal
	a, c := b.verts[s.points[base.a].source], b.verts[s.points[base.b].source]
	u, v := a.Position.Subtract(center.Position), c.Position.Subtract(center.Position)
	du, dv := a.UV0.Subtract(center.UV0), c.UV0.Subtract(center.UV0)
	area := n.Dot(u.Cross(v))
	if area <= 0 || !finite(area) {
		return false
	}
	for _, e := range p.ring {
		w := b.verts[s.points[e.a].source]
		if s.faces[e.face].normal != n || w.Color[3] != center.Color[3] {
			return false
		}
		x := w.Position.Subtract(center.Position)
		want := du.Scale(n.Dot(x.Cross(v))).Add(dv.Scale(n.Dot(u.Cross(x))))
		if w.UV0.Subtract(center.UV0).Scale(area) != want {
			return false
		}
	}
	return true
}
