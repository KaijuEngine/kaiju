// Copyright (c) 2015-present Brent Farris. MIT License.

package chartref

import (
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Geometry borrows the unmodified faces and the tree built from them in
// original order. Paired offline estimators can use the same intersection
// convention while independently evaluating a sequence of paths.
type Geometry struct {
	Faces []incident.Triangle
	Tree  *tinybvh.BVH
}

// Use the binary tree for grouping only. Both the slab and triangle tests
// operate in double precision, including the initial vertex translation.
// A rounded edge vector can erase a nearby exit from a closed surface.
type referenceRay struct {
	o, inv  [3]float64
	i, j, k int
	sx, sy  float64
}

// Hit retains double precision until reconstructing the world position.
type Hit struct {
	T    float64
	U, V matrix.Float
	Prim uint32
}

func (r *referenceRay) box(n tinybvh.Node, limit float64) (float64, bool) {
	lo, hi := 0., limit
	for k, o := range r.o {
		if r.inv[k] == 0 {
			if o < float64(n.Min[k]) || o > float64(n.Max[k]) {
				return 0, false
			}
			continue
		}
		a, b := (float64(n.Min[k])-o)*r.inv[k], (float64(n.Max[k])-o)*r.inv[k]
		if a > b {
			a, b = b, a
		}
		lo, hi = max(lo, a), min(hi, b)
	}
	// Round out just the broad phase (subtraction, reciprocal and product).
	return lo, lo <= hi*(1+0x1p-49)
}

func (r *referenceRay) project(p matrix.Vec3) (x, y, z float64) {
	z = float64(p[r.k]) - r.o[r.k]
	x = float64(p[r.i]) - r.o[r.i] - r.sx*z
	y = float64(p[r.j]) - r.o[r.j] - r.sy*z
	return
}

// Shear along the dominant axis to put the ray through (0,0). Shared
// edges use identical endpoints. Round each product before subtraction so
// swapping the edge vertices negates its determinant even on FMA targets.
func (r *referenceRay) triangle(p [3]matrix.Vec3) (Hit, bool) {
	ax, ay, az := r.project(p[0])
	bx, by, bz := r.project(p[1])
	cx, cy, cz := r.project(p[2])
	a := float64(bx*cy) - float64(by*cx)
	b := float64(cx*ay) - float64(cy*ax)
	c := float64(ax*by) - float64(ay*bx)
	if min(a, b, c) < 0 && max(a, b, c) > 0 {
		return Hit{}, false
	}
	det := a + b + c
	if det == 0 {
		return Hit{}, false
	}
	t := ((a*az + b*bz + c*cz) / det) * r.inv[r.k]
	return Hit{T: t, U: matrix.Float(b / det), V: matrix.Float(c / det)}, t >= 0
}

// Intersect returns the nearest hit from either side on [0,Limit), or
// any hit for a shadow ray. Exact distance ties favor the lower original
// face index independently of traversal order for nearest hits.
func (s Geometry) Intersect(ray tinybvh.Ray, shadow bool) (h Hit, found bool) {
	var r referenceRay
	d := ray.Direction
	for k, v := range d {
		r.o[k] = float64(ray.Origin[k])
		if v != 0 {
			r.inv[k] = 1 / float64(v)
		}
		if math.Abs(float64(v)) > math.Abs(float64(d[r.k])) {
			r.k = k
		}
	}
	if d[r.k] == 0 {
		return h, false
	}
	r.i, r.j = (r.k+1)%3, (r.k+2)%3
	r.sx, r.sy = float64(d[r.i])/float64(d[r.k]), float64(d[r.j])/float64(d[r.k])
	h.T = float64(ray.Limit)
	stack := make([]uint32, 1, 64)
	for len(stack) > 0 {
		n := s.Tree.NodeAt(stack[len(stack)-1])
		stack = stack[:len(stack)-1]
		if n.Count == 0 {
			l, rgt := n.LeftFirst, n.LeftFirst+1
			lt, lok := r.box(s.Tree.NodeAt(l), h.T)
			rt, rok := r.box(s.Tree.NodeAt(rgt), h.T)
			if lok && rok && rt < lt {
				l, rgt = rgt, l
			}
			if rok {
				stack = append(stack, rgt)
			}
			if lok {
				stack = append(stack, l)
			}
			continue
		}
		for j := range n.Count {
			id := s.Tree.PrimitiveAt(n.LeftFirst + j)
			v, ok := r.triangle(s.Faces[id].P)
			if ok && (v.T < h.T || (found && v.T == h.T && id < h.Prim)) {
				v.Prim = id
				if shadow {
					return v, true
				}
				h, found = v, true
			}
		}
	}
	return
}
