package simd

import "kaijuengine.com/matrix"

type Float = matrix.Float

// The eight lanes hold either sibling bounds / leaf primitives or rays in
// a packet. No alignment is required. Return masks have bit i set for a hit
// in lane i. Only read results for those lanes. Inputs must be finite (except
// Limit, which can be +Inf). Negative limits disable individual lanes.
type Vec [3][8]Float
type Boxes struct{ Min, Max Vec }
type Tris struct{ A, E1, E2 Vec }
type Rays struct {
	Origin, Direction Vec
	Limit             [8]Float
}
type Ray struct {
	Origin, Direction [3]Float
	Limit             Float
}

// Det carries the signed determinant for winding-sensitive mesh queries.
type Hits struct{ T, U, V, Det [8]Float }

// Each binary node holds Min.xyz and Max.xyz at four-scalar strides.
// Skip both metadata words. They can contain arbitrary bit patterns.
func pairScalar(nodes *[16]Float, r *Ray, near *[2]Float) (mask uint32) {
	for i := range 2 {
		n := nodes[8*i:]
		if t, ok := slab(*r, [3]Float(n), [3]Float(n[4:])); ok {
			near[i] = t
			mask |= 1 << i
		}
	}
	return
}

func lane(v *Vec, i int) [3]Float {
	return [3]Float{v[0][i], v[1][i], v[2][i]}
}

func (r *Rays) lane(i int) Ray {
	return Ray{lane(&r.Origin, i), lane(&r.Direction, i), r.Limit[i]}
}

func slab(r Ray, lo, hi [3]Float) (Float, bool) {
	near, far := Float(0), r.Limit
	for k, d := range r.Direction {
		a, b := lo[k]-r.Origin[k], hi[k]-r.Origin[k]
		if d == 0 {
			if a > 0 || b < 0 {
				return 0, false
			}
			continue
		}
		a, b = a/d, b/d
		near, far = max(near, min(a, b)), min(far, max(a, b))
	}
	return near, near <= far
}

func boxScalar(b *Boxes, r *Ray, near *[8]Float) (mask uint32) {
	return boxLanes(b, r, near, 8)
}

func boxLanes(b *Boxes, r *Ray, near *[8]Float, count int) (mask uint32) {
	for i := range count {
		if t, ok := slab(*r, lane(&b.Min, i), lane(&b.Max, i)); ok {
			near[i] = t
			mask |= 1 << i
		}
	}
	return
}

func packetBoxScalar(r *Rays, b *[2][3]Float, near *[8]Float) (mask uint32) {
	for i := range 8 {
		if t, ok := slab(r.lane(i), b[0], b[1]); ok {
			near[i] = t
			mask |= 1 << i
		}
	}
	return
}

// Match the non-fused arithmetic of the assembly paths, including on arm64.
func cross(a, b [3]Float) [3]Float {
	return [3]Float{
		Float(a[1]*b[2]) - Float(a[2]*b[1]),
		Float(a[2]*b[0]) - Float(a[0]*b[2]),
		Float(a[0]*b[1]) - Float(a[1]*b[0]),
	}
}

func dot(a, b [3]Float) Float {
	return Float(a[0]*b[0]) + Float(a[1]*b[1]) + Float(a[2]*b[2])
}

// Intersect uses the same two-sided Möller–Trumbore arithmetic for binary
// leaves and scalar packet lanes. Keep directions unnormalized after an
// inverse instance transform so the limit stays in the original ray units.
func Intersect(r Ray, a, e1, e2 [3]Float) (t, u, v, det Float, ok bool) {
	p := cross(r.Direction, e2)
	det = dot(e1, p)
	if det == 0 {
		return
	}
	delta := r.Origin
	for k := range 3 {
		delta[k] -= a[k]
	}
	q := cross(delta, e1)
	inv := 1 / det
	u, v = Float(dot(delta, p)*inv), Float(dot(r.Direction, q)*inv)
	if !(u >= 0 && v >= 0 && u+v <= 1) {
		return
	}
	t = Float(dot(e2, q) * inv)
	return t, u, v, det, t >= 0 && t < r.Limit
}

func intersect(r Ray, a, e1, e2 [3]Float, h *Hits, i int) bool {
	if t, u, v, det, ok := Intersect(r, a, e1, e2); ok {
		h.T[i], h.U[i], h.V[i], h.Det[i] = t, u, v, det
		return true
	}
	return false
}

func triangleScalar(tri *Tris, r *Ray, h *Hits) (mask uint32) {
	return triangleLanes(tri, r, h, 8)
}

func triangleLanes(tri *Tris, r *Ray, h *Hits, count int) (mask uint32) {
	for i := range count {
		if intersect(*r, lane(&tri.A, i), lane(&tri.E1, i), lane(&tri.E2, i), h, i) {
			mask |= 1 << i
		}
	}
	return
}

func packetTriangleScalar(r *Rays, tri *[3][3]Float, h *Hits) (mask uint32) {
	for i := range 8 {
		if intersect(r.lane(i), tri[0], tri[1], tri[2], h, i) {
			mask |= 1 << i
		}
	}
	return
}
