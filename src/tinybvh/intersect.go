package tinybvh

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh/internal/simd"
)

// Ray covers Origin+t*Direction for 0 <= t < Limit. Direction need not be
// normalized. A zero Mask accepts every instance.
type Ray struct {
	Origin, Direction matrix.Vec3
	Limit             matrix.Float
	Mask              uint64
	// Instance is set by traversal for custom callbacks. Input is ignored.
	// Direct bottom-level queries pass NoInstance.
	Instance uint32
}

const (
	NoInstance  uint32 = ^uint32(0) // direct bottom-level query
	NoPrimitive uint32 = ^uint32(0) // miss in a bundle
)

// Hit identifies the original primitive and, for a TLAS, the placement.
// For triangles the hit point is A + U*(B-A) + V*(C-A).
type Hit struct {
	T, U, V        matrix.Float
	Prim, Instance uint32
}

func (ray Ray) valid() bool {
	return ray.Limit > 0 && ray.Direction != (matrix.Vec3{}) && finitePoint(ray.Direction) && finitePoint(ray.Origin)
}

// Intersect finds the closest hit. A miss returns the zero Hit and false.
func (b *BVH) Intersect(ray Ray) (Hit, bool) {
	if !ray.valid() {
		return Hit{}, false
	}
	ray.Instance = NoInstance
	q := query{ray: ray}
	b.trace(&q)
	return q.hit, q.found
}

// IntersectFront finds the nearest front face of a triangle BLAS. Set
// mirrored when a world-to-local transform reverses the winding. Cull
// before shortening the ray so a back face cannot hide a farther hit.
func (b *BVH) IntersectFront(ray Ray, mirrored bool) (Hit, bool) {
	if b == nil || b.kind != kindTriangles || !ray.valid() {
		return Hit{}, false
	}
	q := query{ray: ray, frontOnly: true, mirrored: mirrored}
	b.trace(&q)
	return q.hit, q.found
}

// BoundsPair tests two inclusive boxes together for incremental object
// trees whose children aren't contiguous. Unlike triangle traversal the
// broad phase includes contact at Limit. Inputs must be finite, with
// ordered bounds and a nonnegative limit (or positive infinity).
func (r Ray) BoundsPair(a, b Bounds) (matrix.Float, bool, matrix.Float, bool) {
	nodes := [16]matrix.Float{
		a.Min[0], a.Min[1], a.Min[2], 0, a.Max[0], a.Max[1], a.Max[2], 0,
		b.Min[0], b.Min[1], b.Min[2], 0, b.Max[0], b.Max[1], b.Max[2], 0,
	}
	var near [2]matrix.Float
	ray := simd.Ray{Origin: r.Origin, Direction: r.Direction, Limit: r.Limit}
	mask := simd.Pair(&nodes, &ray, &near)
	return near[0], mask&1 != 0, near[1], mask&2 != 0
}

// IsOccluded stops at the first accepted hit.
func (b *BVH) IsOccluded(ray Ray) bool {
	if !ray.valid() {
		return false
	}
	ray.Instance = NoInstance
	return b.trace(&query{ray: ray, any: true})
}

type query struct {
	ray                 Ray
	hit                 Hit
	found, any          bool
	frontOnly, mirrored bool
}

func (q *query) record(h Hit) {
	q.ray.Limit = h.T
	q.hit = h
	q.found = true
}

type visit struct {
	id   uint32
	near matrix.Float
}

func entry(box Bounds, r Ray) (matrix.Float, bool) {
	lo, hi := matrix.Float(0), r.Limit
	for k, d := range r.Direction {
		a, c := box.Min[k]-r.Origin[k], box.Max[k]-r.Origin[k]
		if d == 0 {
			if a > 0 || c < 0 {
				return 0, false
			}
			continue
		}
		if d < 0 {
			a, c = c, a
		}
		lo = max(lo, a/d)
		hi = min(hi, c/d)
		if lo > hi {
			return 0, false
		}
	}
	return lo, lo < r.Limit
}

// Adjacent children occupy two groups of eight scalars on both SIMD
// architectures. The kernel skips the fourth lane of each bounds vector.
// F64 builds on 32-bit targets may use a different alignment for Node.
func (b *BVH) pair(first uint32, q *query) (matrix.Float, bool, matrix.Float, bool) {
	if unsafe.Sizeof(Node{}) != 8*unsafe.Sizeof(matrix.Float(0)) {
		a, x := entry(b.nodes[first].Bounds(), q.ray)
		c, y := entry(b.nodes[first+1].Bounds(), q.ray)
		return a, x, c, y
	}
	var near [2]matrix.Float
	ray := q.packed()
	pair := (*[2]Node)(b.nodes[first:])
	mask := simd.Pair((*[16]matrix.Float)(unsafe.Pointer(pair)), &ray, &near)
	return near[0], mask&1 != 0, near[1], mask&2 != 0
}

// TinyBVH tests bounds when descending from a parent. A root leaf has
// no parent, so a callback or instance there is dispatched directly.
func (b *BVH) dispatchRoot() bool {
	return b.nodes[0].Count != 0 && (b.kind == kindCustom || b.kind == kindInstances)
}

func (b *BVH) trace(q *query) bool {
	if b == nil || len(b.nodes) == 0 {
		return false
	}
	if b.dispatchRoot() {
		return b.leaf(0, q) || q.found
	}
	near, ok := entry(b.nodes[0].Bounds(), q.ray)
	if !ok {
		return false
	}
	var buf [128]visit
	stack := buf[:1]
	stack[0].near = near
	wide := b.opts.Layout != Binary
	if wide && len(b.wide) == 0 {
		stack[0].id = leafTag
	}
	for len(stack) != 0 {
		last := len(stack) - 1
		v := stack[last]
		stack = stack[:last]
		if v.near >= q.ray.Limit {
			continue
		}
		if wide {
			if v.id&leafTag != 0 {
				if b.wideLeaf(v.id&^leafTag, q) {
					return true
				}
			} else {
				stack = b.wideChildren(v.id, q, stack)
			}
			continue
		}
		n := &b.nodes[v.id]
		if n.Count != 0 {
			if b.leaf(v.id, q) {
				return true
			}
			continue
		}
		l, r := n.LeftFirst, n.LeftFirst+1
		tl, okL, tr, okR := b.pair(l, q)
		if okL && okR && tl > tr {
			tl, tr = tr, tl
			l, r = r, l
		}
		if okR {
			stack = append(stack, visit{r, tr})
		}
		if okL {
			stack = append(stack, visit{l, tl})
		}
	}
	return q.found
}

// IntersectTriangle repeats the scalar primitive test without traversing a
// tree. Callers reusing a prior winner must first validate scene identity.
func IntersectTriangle(r Ray, a, b, c matrix.Vec3) (t, u, v matrix.Float, ok bool) {
	return triangleHit(r, a, b, c)
}

func triangleHit(r Ray, a, b, c matrix.Vec3) (t, u, v matrix.Float, ok bool) {
	ray := simd.Ray{Origin: r.Origin, Direction: r.Direction, Limit: r.Limit}
	t, u, v, _, ok = simd.Intersect(ray, a, b.Subtract(a), c.Subtract(a))
	return
}

func (b *BVH) leaf(id uint32, q *query) bool {
	n := &b.nodes[id]
	for _, prim := range b.prim[n.LeftFirst : n.LeftFirst+n.Count] {
		h := Hit{Prim: prim, Instance: NoInstance}
		var ok bool
		switch b.kind {
		case kindTriangles:
			a, c, d := b.triangle(prim)
			var det matrix.Float
			h.T, h.U, h.V, det, ok = simd.Intersect(q.packed(), a, c.Subtract(a), d.Subtract(a))
			if q.frontOnly && (det < 0) != q.mirrored {
				continue
			}
		case kindBoxes:
			h.T, ok = entry(b.boxes[prim], q.ray)
		case kindCustom:
			if q.any && b.custom.IsOccluded != nil {
				if b.custom.IsOccluded(prim, q.ray) {
					return true
				}
				continue
			}
			h.T, h.U, h.V, ok = b.custom.Intersect(prim, q.ray)
			ok = ok && h.T >= 0 && h.T < q.ray.Limit
		case kindInstances:
			inst := &b.instances[prim]
			r := q.ray
			if r.Mask != 0 && inst.Mask != 0 && r.Mask&inst.Mask == 0 {
				continue
			}
			r.Origin = inst.inverse.TransformPoint(r.Origin)
			r.Direction = matrix.Mat4MultiplyVec4(inst.inverse, r.Direction.AsVec4WithW(0)).AsVec3()
			r.Instance = prim
			// Passing &local through recursive traversal allocates a query
			// for every visited placement. Borrow this ray's private query,
			// then restore the parent hit and limit before comparing hits.
			parent := *q
			*q = query{ray: r, any: parent.any}
			ok = inst.BLAS.trace(q)
			h = q.hit
			*q = parent
			h.Instance = prim
		}
		if ok {
			if q.any {
				return true
			}
			q.record(h)
		}
	}
	return false
}
