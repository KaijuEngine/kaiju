package tinybvh

import "kaijuengine.com/matrix"

// IntersectSphere tests a closed sphere against triangles or solid AABBs
// in tree-local space. Custom shapes and TLASes are unsupported.
func (b *BVH) IntersectSphere(center matrix.Vec3, radius matrix.Float) bool {
	if b == nil || len(b.nodes) == 0 || (b.kind != kindTriangles && b.kind != kindBoxes) ||
		!finitePoint(center) || !(radius >= 0 && radius <= matrix.FloatMax) {
		return false
	}
	r2 := radius * radius
	var buf [128]uint32
	stack := buf[:1]
	for len(stack) > 0 {
		last := len(stack) - 1
		n := b.nodes[stack[last]]
		stack = stack[:last]
		if !sphereBounds(center, r2, n.Bounds()) {
			continue
		}
		if n.Count == 0 {
			stack = append(stack, n.LeftFirst, n.LeftFirst+1)
			continue
		}
		for _, id := range b.prim[n.LeftFirst : n.LeftFirst+n.Count] {
			if b.kind == kindBoxes {
				if sphereBounds(center, r2, b.boxes[id]) {
					return true
				}
				continue
			}
			a, c, d := b.triangle(id)
			if sphereTriangle(center, r2, a, c, d) {
				return true
			}
		}
	}
	return false
}

func sphereBounds(p matrix.Vec3, r2 matrix.Float, b Bounds) bool {
	var d matrix.Float
	for i := range 3 {
		s := max(b.Min[i]-p[i], p[i]-b.Max[i], 0)
		d += s * s
	}
	return d <= r2
}

// Reject separated planes, then test the projected point against the three
// edge half-spaces. Collapsed triangles reduce to segments or a point.
func sphereTriangle(p matrix.Vec3, r2 matrix.Float, a, b, c matrix.Vec3) bool {
	normal := b.Subtract(a).Cross(c.Subtract(a))
	nn := normal.LengthSquared()
	h := p.Subtract(a).Dot(normal)
	if h*h > r2*nn {
		return false
	}
	inside := nn > 0
	for range 3 {
		edge := b.Subtract(a)
		delta := p.Subtract(a)
		if edge.Cross(delta).Dot(normal) < 0 {
			inside = false
		}
		if len2 := edge.LengthSquared(); len2 > 0 {
			t := matrix.Clamp(delta.Dot(edge)/len2, 0, 1)
			delta = delta.Subtract(edge.Scale(t))
		}
		if delta.LengthSquared() <= r2 {
			return true
		}
		a, b, c = b, c, a
	}
	return inside
}
