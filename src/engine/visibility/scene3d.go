package visibility

import (
	"math/bits"
	"slices"

	"kaijuengine.com/engine/visibility/internal/packet"
	"kaijuengine.com/matrix"
)

// Triangle is a two-sided, opaque triangle in world space. Mask zero matches
// every query. Degenerate triangles and rays parallel to the plane are ignored.
type Triangle struct {
	A, B, C matrix.Vec3
	Mask    uint64
}

// Box3D is a solid, axis-aligned occluder, including its boundary. Min and
// Max must be ordered component-wise. Mask zero matches every query.
type Box3D struct {
	Min, Max matrix.Vec3
	Mask     uint64
}

// TriangleData3D is opaque storage for one triangle's precomputed edges.
type TriangleData3D struct {
	a, u, v matrix.Vec3 // first vertex and two edge vectors
}

// Node3D is storage for one tree node. Treat its fields as opaque.
// Children follow their parent in preorder. The first is adjacent, the
// second is at right. A leaf stores its original primitive index in slot.
type Node3D struct {
	Box3D
	right, slot int32 // slot is the split axis for internal nodes
}

// Scene3D owns a snapshot of world-space occluders. Its zero value contains
// no obstacles. Queries may run concurrently with independent output slices.
// Build and Refit require exclusive access.
type Scene3D struct {
	nodes     []Node3D
	triangles []TriangleData3D
}

// NewScene3D builds a scene from a snapshot of triangles and solid boxes.
func NewScene3D(triangles []Triangle, boxes []Box3D) *Scene3D {
	s := new(Scene3D)
	s.Build(triangles, boxes)
	return s
}

func mask3D(mask uint64) uint64 {
	if mask == 0 {
		return ^uint64(0)
	}
	return mask
}

func (s *Scene3D) leaf(i int, triangles []Triangle, boxes []Box3D) Node3D {
	n := Node3D{slot: int32(i)}
	if i < len(triangles) {
		t := &triangles[i]
		s.triangles[i] = TriangleData3D{t.A, t.B.Subtract(t.A), t.C.Subtract(t.A)}
		n.Box3D = Box3D{matrix.Vec3Min(t.A, t.B, t.C), matrix.Vec3Max(t.A, t.B, t.C), t.Mask}
	} else {
		n.Box3D = boxes[i-len(triangles)]
	}
	n.Mask = mask3D(n.Mask)
	return n
}

// Build replaces the scene with a median-split BVH. Input slices can be
// reused immediately after the call. Geometry coordinates must be finite.
func (s *Scene3D) Build(triangles []Triangle, boxes []Box3D) {
	count := len(triangles) + len(boxes)
	if count == 0 {
		s.nodes = s.nodes[:0]
		s.triangles = s.triangles[:0]
		return
	}
	if count > 1<<30 {
		panic("visibility: too many occluders")
	}
	size := 2*count - 1
	nodes := slices.Grow(s.nodes[:0], size)[:size]
	data := slices.Grow(s.triangles[:0], len(triangles))[:len(triangles)]
	s.BuildInto(triangles, boxes, nodes, data)
}

// BuildInto initializes the scene in caller-owned storage, including the first
// build. For n occluders, pass max(0, 2*n-1) nodes and len(triangles) data
// entries. The scene retains both buffers. Short buffers return false without
// modifying the scene. No additional scratch storage is required.
func (s *Scene3D) BuildInto(triangles []Triangle, boxes []Box3D, nodes []Node3D, data []TriangleData3D) bool {
	count := len(triangles) + len(boxes)
	if count > 1<<30 || len(nodes) < 2*count-1 || len(data) < len(triangles) {
		return false
	}
	s.nodes = nodes[:max(0, 2*count-1)]
	s.triangles = data[:len(triangles)]
	if count == 0 {
		return true
	}
	// The last n slots are temporary unsorted leaves. Preorder writes
	// consume at most n-1 internal slots before the last leaf is read.
	leaves := s.nodes[count-1:]
	for i := range leaves {
		leaves[i] = s.leaf(i, triangles, boxes)
	}
	s.build(0, leaves)
	return true
}

func (s *Scene3D) build(root int, leaves []Node3D) {
	if len(leaves) == 1 {
		s.nodes[root] = leaves[0]
		return
	}
	lo, hi := leaves[0].Min, leaves[0].Max
	var mask uint64
	for i := range leaves {
		n := &leaves[i]
		lo = matrix.Vec3Min(lo, n.Min)
		hi = matrix.Vec3Max(hi, n.Max)
		mask |= n.Mask
	}
	extent := hi.Subtract(lo)
	axis := 0
	if extent[1] > extent[axis] {
		axis = 1
	}
	if extent[2] > extent[axis] {
		axis = 2
	}
	slices.SortFunc(leaves, func(a, b Node3D) int {
		x, y := a.Min[axis]+a.Max[axis], b.Min[axis]+b.Max[axis]
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
		return 0
	})
	mid := len(leaves) / 2
	right := root + 2*mid
	s.nodes[root] = Node3D{Box3D{lo, hi, mask}, int32(right), int32(axis)}
	s.build(root+1, leaves[:mid])
	s.build(right, leaves[mid:])
}

// Refit updates positions and masks in the original input order without
// reallocating. It leaves the scene unchanged and returns false if the counts
// differ. Rebuild after large rearrangements to restore traversal efficiency.
func (s *Scene3D) Refit(triangles []Triangle, boxes []Box3D) bool {
	if len(triangles) != len(s.triangles) || len(triangles)+len(boxes) != (len(s.nodes)+1)/2 {
		return false
	}
	for i := len(s.nodes) - 1; i >= 0; i-- {
		n := &s.nodes[i]
		if n.right == 0 {
			*n = s.leaf(int(n.slot), triangles, boxes)
			continue
		}
		a, b := &s.nodes[i+1], &s.nodes[n.right]
		n.Min = matrix.Vec3Min(a.Min, b.Min)
		n.Max = matrix.Vec3Max(a.Max, b.Max)
		n.Mask = a.Mask | b.Mask
	}
	return true
}

// Zero inverse encodes parallel for both traversal paths. Avoid infinity
// on subnormal directions, since a coincident slab would produce 0 * Inf.
func inverse3D(d matrix.Float) matrix.Float {
	if d == 0 {
		return 0
	}
	const largest = matrix.FloatMax
	v := 1 / d
	if v > largest {
		return largest
	}
	if v < -largest {
		return -largest
	}
	return v
}

// entry returns the nonnegative slab entry parameter, or -1 on a miss.
func (b *Box3D) entry(origin matrix.Vec3, inv [3]matrix.Float, limit matrix.Float) matrix.Float {
	lo := matrix.Float(0)
	for i, v := range inv {
		a, b := b.Min[i]-origin[i], b.Max[i]-origin[i]
		if v == 0 {
			if a > 0 || b < 0 {
				return -1
			}
			continue
		}
		if v < 0 {
			a, b = b, a
		}
		if near := a * v; near > lo {
			lo = near
		}
		if far := b * v; far < limit {
			limit = far
		}
		if lo > limit {
			return -1
		}
	}
	return lo
}

// Two-sided Möller-Trumbore. Delay division until after barycentric tests.
func (t *TriangleData3D) hit(origin, dir matrix.Vec3, limit matrix.Float) matrix.Float {
	p := dir.Cross(t.v)
	det := t.u.Dot(p)
	if det == 0 {
		return limit
	}
	d := origin.Subtract(t.a)
	u := d.Dot(p)
	q := d.Cross(t.u)
	v := dir.Dot(q)
	if det > 0 {
		if u < 0 || v < 0 || u+v > det {
			return limit
		}
	} else if u > 0 || v > 0 || u+v < det {
		return limit
	}
	if f := t.v.Dot(q) / det; f >= 0 && f < limit {
		return f
	}
	return limit
}

// Cast returns the smallest t in [0, limit] at which origin+t*direction
// hits a matching occluder, or limit when clear. Direction need not be unit.
// Mask zero includes all occluders. Starting inside a solid box returns 0.
func (s *Scene3D) Cast(origin, direction matrix.Vec3, limit matrix.Float, mask uint64) matrix.Float {
	return s.cast(origin, direction, limit, mask3D(mask), false)
}

func (s *Scene3D) cast(origin, dir matrix.Vec3, limit matrix.Float, mask uint64, anyHit bool) matrix.Float {
	if s == nil || len(s.nodes) == 0 {
		return limit
	}
	inv := [3]matrix.Float{inverse3D(dir[0]), inverse3D(dir[1]), inverse3D(dir[2])}
	// One deferred sibling per depth. Median splits cap depth at 30.
	var stack [32]int32
	var at int32
	depth := 0
	for {
		n := &s.nodes[at]
		if n.Mask&mask != 0 {
			if t := n.entry(origin, inv, limit); t >= 0 && t < limit {
				if n.right != 0 {
					near, far := at+1, n.right
					if dir[n.slot] < 0 {
						near, far = far, near
					}
					stack[depth] = far
					depth++
					at = near
					continue
				}
				if int(n.slot) < len(s.triangles) {
					t = s.triangles[n.slot].hit(origin, dir, limit)
				} else if anyHit && t >= 1-matrix.FloatEpsilon {
					// A closed segment ending on a near face can have entry
					// just below 1 after reciprocal multiplication (e.g. 41).
					// Compare the original deltas rather than shortening all
					// test rays, which would hide very thin obstructions.
					for axis, delta := range dir {
						if (delta > 0 && n.Min[axis]-origin[axis] == delta) || (delta < 0 && n.Max[axis]-origin[axis] == delta) {
							t = 1
							break
						}
					}
				}
				if anyHit && t < limit {
					return t
				}
				limit = t
			}
		}
		if depth == 0 {
			return limit
		}
		depth--
		at = stack[depth]
	}
}

// trace8 walks the tree once for a coherent packet. Each lane has an
// independent cutoff. Inactive trailing lanes start with a negative limit.
func (s *Scene3D) trace8(p *packet.Rays3, origin matrix.Vec3, dirs []matrix.Vec3, mask uint64) {
	var stack [32]int32
	var at int32
	depth := 0
	for {
		n := &s.nodes[at]
		if n.Mask&mask != 0 {
			lo, hi := n.Min.Subtract(origin), n.Max.Subtract(origin)
			hits := packet.Mask3(p, float32(lo[0]), float32(lo[1]), float32(lo[2]), float32(hi[0]), float32(hi[1]), float32(hi[2]))
			if hits != 0 {
				if n.right != 0 {
					near, far := at+1, n.right
					if dirs[0][n.slot] < 0 {
						near, far = far, near
					}
					stack[depth] = far
					depth++
					at = near
					continue
				}
				if int(n.slot) < len(s.triangles) {
					tri := &s.triangles[n.slot]
					for ; hits != 0; hits &= hits - 1 {
						j := bits.TrailingZeros8(hits)
						p.Limit[j] = float32(tri.hit(origin, dirs[j], matrix.Float(p.Limit[j])))
					}
				} else {
					for ; hits != 0; hits &= hits - 1 {
						j := bits.TrailingZeros8(hits)
						p.Limit[j] = p.Near[j]
					}
				}
			}
		}
		if depth == 0 {
			return
		}
		depth--
		at = stack[depth]
	}
}
