package visibility

import (
	"cmp"
	"slices"

	"kaijuengine.com/matrix"
)

// Segment is a two-sided line segment. A zero mask belongs to every layer.
type Segment struct {
	A, B matrix.Vec2
	Mask uint64
}

// Edge2D is opaque segment storage for Scene2D.BuildInto.
type Edge2D struct {
	segment Segment
	source  int
}

// Node2D is opaque acceleration structure storage for Scene2D.BuildInto.
// In preorder layout an internal node's first child immediately follows it,
// and skip points past its subtree. A leaf has skip == its own index + 1.
type Node2D struct {
	lo, hi matrix.Vec2
	mask   uint64
	skip   int32
	first  int32
	count  int32
}

// Scene2D is a native planar acceleration structure. The zero value and
// nil scene pointers are empty in queries. Concurrent readers may share a scene
// between Build/Refit calls.
// Do not copy a scene after its first use.
type Scene2D struct {
	edges []Edge2D
	nodes []Node2D
}

// NewScene2D builds a scene from a snapshot of the supplied geometry.
func NewScene2D(segments []Segment) *Scene2D {
	s := new(Scene2D)
	s.Build(segments)
	return s
}

func (e *Edge2D) set(seg Segment, index int) {
	if seg.Mask == 0 {
		seg.Mask = ^uint64(0)
	}
	e.segment, e.source = seg, index
}

// Build replaces the geometry, reusing storage where possible. Pass finite
// coordinates. Call Build after large movements to restore spatial locality.
func (s *Scene2D) Build(segments []Segment) {
	if len(segments) > 1<<30 {
		panic("visibility: too many occluders")
	}
	n := len(segments)
	nodes := slices.Grow(s.nodes[:0], n)
	edges := slices.Grow(s.edges[:0], n)
	s.BuildInto(segments, nodes[:cap(nodes)], edges[:cap(edges)])
}

// BuildInto uses caller storage without allocation. Both slices must have
// length at least len(segments). Each leaf has at least two edges unless
// the root is the only node, so at most len(segments) nodes are needed.
// The scene retains exclusive use of the two buffers, but copies segments.
// Insufficient space or more than 1<<30 segments returns false without writes.
func (s *Scene2D) BuildInto(segments []Segment, nodes []Node2D, edges []Edge2D) bool {
	if len(segments) > len(nodes) || len(segments) > len(edges) || len(segments) > 1<<30 {
		return false
	}
	s.nodes = nodes[:0:len(nodes)]
	s.edges = edges[:len(segments):len(edges)]
	if len(segments) == 0 {
		return true
	}
	for i, seg := range segments {
		s.edges[i].set(seg, i)
	}
	s.build(0, len(segments))
	return true
}

func (n *Node2D) enclose(edges []Edge2D) {
	lo, hi, mask := edges[0].segment.A, edges[0].segment.A, uint64(0)
	for i := range edges {
		e := &edges[i]
		lo = matrix.Vec2Min(lo, matrix.Vec2Min(e.segment.A, e.segment.B))
		hi = matrix.Vec2Max(hi, matrix.Vec2Max(e.segment.A, e.segment.B))
		mask |= e.segment.Mask
	}
	n.lo, n.hi, n.mask = lo, hi, mask
}

func (s *Scene2D) build(first, end int) {
	idx := len(s.nodes)
	edges := s.edges[first:end]
	var n Node2D
	n.enclose(edges)
	s.nodes = s.nodes[:idx+1]
	if len(edges) <= 4 {
		n.first, n.count = int32(first), int32(len(edges))
	} else {
		axis := 0
		if n.hi[1]-n.lo[1] > n.hi[0]-n.lo[0] {
			axis = 1
		}
		slices.SortFunc(edges, func(a, b Edge2D) int {
			return cmp.Compare(a.segment.A[axis]+a.segment.B[axis], b.segment.A[axis]+b.segment.B[axis])
		})
		mid := first + len(edges)/2
		s.build(first, mid)
		s.build(mid, end)
	}
	n.skip = int32(len(s.nodes))
	s.nodes[idx] = n
}

// Refit updates masks and bounds in place, without sorting or allocating.
// Supply segments in Build order. A changed count leaves the scene untouched
// and returns false.
func (s *Scene2D) Refit(segments []Segment) bool {
	if len(s.edges) != len(segments) {
		return false
	}
	for i := range s.edges {
		index := s.edges[i].source
		s.edges[i].set(segments[index], index)
	}
	for i := len(s.nodes) - 1; i >= 0; i-- {
		n := &s.nodes[i]
		if n.count != 0 {
			n.enclose(s.edges[n.first : n.first+n.count])
			continue
		}
		left := &s.nodes[i+1]
		right := &s.nodes[left.skip]
		n.lo = matrix.Vec2Min(left.lo, right.lo)
		n.hi = matrix.Vec2Max(left.hi, right.hi)
		n.mask = left.mask | right.mask
	}
	return true
}

func inverse2D(x matrix.Float) matrix.Float {
	if x == 0 {
		return 0
	}
	v := 1 / x
	if v > matrix.FloatMax {
		return matrix.FloatMax
	}
	if v < -matrix.FloatMax {
		return -matrix.FloatMax
	}
	return v
}

func (n *Node2D) overlaps(origin, inv matrix.Vec2, limit matrix.Float) bool {
	near := matrix.Float(0)
	for axis := range 2 {
		lo, hi := n.lo[axis]-origin[axis], n.hi[axis]-origin[axis]
		if inv[axis] == 0 {
			if lo > 0 || hi < 0 {
				return false
			}
			continue
		}
		if inv[axis] < 0 {
			lo, hi = hi, lo
		}
		if x := lo * inv[axis]; x > near {
			near = x
		}
		if x := hi * inv[axis]; x < limit {
			limit = x
		}
		if near > limit {
			return false
		}
	}
	return true
}

func cross2D(a, b matrix.Vec2) matrix.Float {
	// Round both products equally so cross(v, v) stays zero on FMA targets.
	return matrix.Float(a[0]*b[1]) - matrix.Float(a[1]*b[0])
}

// Use the short edge vector directly. Subtracting cross products of two
// distant endpoints loses precision when the ray nearly parallels the edge.
// Check the segment parameter u/den in [0,1] before dividing for distance.
func clip2D(u, den, area, limit matrix.Float) matrix.Float {
	if den == 0 || (den > 0 && (u < 0 || u > den)) || (den < 0 && (u > 0 || u < den)) {
		return limit
	}
	t := area / den
	if t > 0 && t < limit {
		return t
	}
	return limit
}

// Cast returns the first blocking t on origin + t*direction for 0<t<limit,
// or limit when clear. Direction need not be normalized. Zero mask selects
// every layer. Segments collinear with the ray are ignored.
func (s *Scene2D) Cast(origin, direction matrix.Vec2, limit matrix.Float, mask uint64) matrix.Float {
	return s.trace(origin, direction, limit, mask, false)
}

func (s *Scene2D) trace(origin, direction matrix.Vec2, limit matrix.Float, mask uint64, anyHit bool) matrix.Float {
	if s == nil || len(s.nodes) == 0 {
		return limit
	}
	if mask == 0 {
		mask = ^uint64(0)
	}
	inv := matrix.Vec2{inverse2D(direction[0]), inverse2D(direction[1])}
	for i := 0; i < len(s.nodes); {
		n := &s.nodes[i]
		if n.mask&mask == 0 || !n.overlaps(origin, inv, limit) {
			i = int(n.skip)
			continue
		}
		i++
		for j := n.first; j < n.first+n.count; j++ {
			e := &s.edges[j]
			if e.segment.Mask&mask == 0 {
				continue
			}
			a, edge := e.segment.A.Subtract(origin), e.segment.B.Subtract(e.segment.A)
			t := clip2D(cross2D(a, direction), cross2D(direction, edge), cross2D(a, edge), limit)
			if anyHit && t < limit {
				return t
			}
			limit = t
		}
	}
	return limit
}
