package tinybvh

import "kaijuengine.com/matrix"

// EPOCost blends SAH with TinyBVH's end-point overlap metric. This is
// intended for offline comparisons. Non-triangle and zero-area inputs
// return SAHCost alone.
func (b *BVH) EPOCost() matrix.Float {
	sah := b.SAHCost()
	if b == nil || b.kind != kindTriangles {
		return sah
	}
	var area, overlap float64
	for i := range b.PrimitiveCount() {
		a, c, d := b.triangle(uint32(i))
		area += float64(c.Subtract(a).Cross(d.Subtract(a)).Length()) * .5
	}
	if !(area > 0) {
		return sah
	}
	for i, n := range b.nodes {
		w := b.opts.TraversalCost
		if n.Count != 0 {
			w = matrix.Float(n.Count) * b.opts.IntersectionCost
		}
		overlap += float64(w) * b.epoArea(uint32(i), 0)
	}
	const weight = .71
	return (1-weight)*sah + weight*matrix.Float(overlap/area)
}

func (b *BVH) epoArea(target, id uint32) float64 {
	if target == id {
		return 0
	}
	box, n := b.nodes[target], b.nodes[id]
	for k := range 3 {
		if n.Max[k] < box.Min[k] || n.Min[k] > box.Max[k] {
			return 0
		}
	}
	if n.Count == 0 {
		return b.epoArea(target, n.LeftFirst) + b.epoArea(target, n.LeftFirst+1)
	}
	var area float64
	for _, p := range b.prim[n.LeftFirst : n.LeftFirst+n.Count] {
		a, c, d := b.triangle(p)
		area += clippedArea(a, c, d, box.Bounds())
	}
	return area
}

// Clip the triangle against all six faces. Cutting a convex polygon by
// one plane can add at most one vertex, so nine slots suffice.
func clippedArea(a, b, c matrix.Vec3, box Bounds) float64 {
	src, dst := &[9]matrix.Vec3{a, b, c}, &[9]matrix.Vec3{}
	count := 3
	for face := range 6 {
		k := face / 2
		low := face%2 == 0
		plane := box.Max[k]
		if low {
			plane = box.Min[k]
		}
		next := 0
		prev := src[count-1]
		for _, p := range src[:count] {
			x, y := prev[k]-plane, p[k]-plane
			if x < 0 && y > 0 || x > 0 && y < 0 {
				q := prev.Add(p.Subtract(prev).Scale(x / (x - y)))
				q[k] = plane
				dst[next] = q
				next++
			}
			if low && y >= 0 || !low && y <= 0 {
				dst[next] = p
				next++
			}
			prev = p
		}
		if next < 3 {
			return 0
		}
		src, dst = dst, src
		count = next
	}
	var area float64
	for i := 2; i < count; i++ {
		area += .5 * float64(src[i-1].Subtract(src[0]).Cross(src[i].Subtract(src[0])).Length())
	}
	return area
}
