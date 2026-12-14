package scene_visibility

import (
	"math/bits"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// Range indexes the persistent placement ID table. All offsets and counts
// are in elements, not bytes.
type Range struct{ First, Count uint32 }

// Batch refers to consecutive ranges for one prototype. Count is the number
// of visible placements across those ranges. Only nonempty batches are emitted.
type Batch struct{ Prototype, FirstRange, RangeCount, Count uint32 }

// Result holds read-only slices valid until the next Cull on the same View.
type Result struct {
	Batches []Batch
	Ranges  []Range
}

// View owns the reusable scratch for one frustum query. Use independent views
// for concurrent cameras or frame slots that still consume previous results.
type View struct {
	index   *Index
	batches []Batch
	ranges  []Range
	planes  [6]plane
}

func (idx *Index) NewView() *View {
	return &View{index: idx, batches: make([]Batch, 0, len(idx.prototypes)), ranges: make([]Range, 0, idx.maxRanges)}
}

// StorageBytes counts the reserved backing arrays of this view.
func (v *View) StorageBytes() uint64 {
	return uint64(cap(v.batches))*uint64(unsafe.Sizeof(Batch{})) + uint64(cap(v.ranges))*uint64(unsafe.Sizeof(Range{}))
}

// Cull returns exact AABB/frustum survivors in ascending prototype order.
// Even an unchanged frustum is re-evaluated. No per-placement stream is copied.
func (v *View) Cull(f geometry.Frustum) Result {
	v.batches = v.batches[:0]
	v.ranges = v.ranges[:0]
	v.setPlanes(f)
	for _, p := range v.index.prototypes {
		b := Batch{Prototype: p.id, FirstRange: uint32(len(v.ranges))}
		v.visit(p.root, 0x3f, &b)
		if b.Count != 0 {
			b.RangeCount = uint32(len(v.ranges)) - b.FirstRange
			v.batches = append(v.batches, b)
		}
	}
	return Result{v.batches, v.ranges}
}

// IntersectsCells conservatively tests whether any GPU leaf could contribute.
// Stop at the first intersecting leaf without visiting individual placements,
// generating ranges or changing the state of any existing view.
func (idx *Index) IntersectsCells(f geometry.Frustum) bool {
	v := View{index: idx}
	v.setPlanes(f)
	for _, p := range idx.prototypes {
		if v.intersectsCells(p.root, 0x3f) {
			return true
		}
	}
	return false
}

func (v *View) intersectsCells(id uint32, mask uint8) bool {
	n := &v.index.nodes[id]
	mask, inside := v.clipNode(n, mask)
	if !inside {
		return false
	}
	return mask == 0 || n.right == 0 ||
		v.intersectsCells(id+1, mask) || v.intersectsCells(n.right, mask)
}

// VisitCasterBounds visits the bounds of each fully contained subtree or
// intersecting leaf. The boxes conservatively cover every potential caster
// without reading individual placements. Each node tested costs one budget
// unit, including rejected nodes. A false result means the query stopped
// early and the caller cannot assume complete coverage.
func (idx *Index) VisitCasterBounds(f geometry.Frustum, budget *int, visit func(geometry.AABB) bool) bool {
	return idx.casterBounds(f, budget, false, visit)
}

// VisitCasterBlocks refines partially clipped leaves down to individual
// boxes. Each box covers a block of triangles in a virtual mesh. As with
// VisitCasterBounds, the budget is in tree nodes, including leaves.
func (idx *Index) VisitCasterBlocks(f geometry.Frustum, budget *int, visit func(geometry.AABB) bool) bool {
	return idx.casterBounds(f, budget, true, visit)
}

func (idx *Index) casterBounds(f geometry.Frustum, budget *int, refine bool, visit func(geometry.AABB) bool) bool {
	v := View{index: idx}
	v.setPlanes(f)
	for _, p := range idx.prototypes {
		if !v.visitCasterBounds(p.root, 0x3f, budget, refine, visit) {
			return false
		}
	}
	return true
}

func (v *View) visitCasterBounds(id uint32, mask uint8, budget *int, refine bool, visit func(geometry.AABB) bool) bool {
	if *budget <= 0 {
		return false
	}
	*budget--
	n := &v.index.nodes[id]
	mask, inside := v.clipNode(n, mask)
	if !inside {
		return true
	}
	if mask == 0 || n.right == 0 && !refine {
		return visit(n.box.casterBox())
	}
	if n.right != 0 {
		return v.visitCasterBounds(id+1, mask, budget, refine, visit) &&
			v.visitCasterBounds(n.right, mask, budget, refine, visit)
	}
	for _, b := range v.index.boxes[n.first:n.end] {
		if _, inside := v.clipNode(&node{box: b}, mask); inside && !visit(b.casterBox()) {
			return false
		}
	}
	return true
}

func (box bounds) casterBox() geometry.AABB {
	// At large world offsets rounding the midpoint can shrink one side.
	// Expand only when converting back would miss an original endpoint.
	lo, hi := box[0], box[1]
	b := geometry.AABBFromMinMax(lo, hi)
	for i, c := range b.Center {
		r := b.Extent[i]
		if c-r > lo[i] || c+r < hi[i] {
			b.Extent[i] = max(c-lo[i], hi[i]-c) * (1 + matrix.FloatEpsilon)
		}
	}
	return b
}

func (v *View) setPlanes(f geometry.Frustum) {
	for i, p := range f.Planes {
		v.planes[i] = plane{normal: p.Normal, dot: p.Dot}
		for axis, n := range p.Normal {
			if n > 0 {
				v.planes[i].far[axis] = 1
			}
		}
	}
}

// Match geometry.AABB.IntersectsFrustum exactly, including evaluation order on
// boundary cases. The opposite corner determines which planes can be skipped
// for all descendants of a fully contained node.
type plane struct {
	normal matrix.Vec3
	dot    matrix.Float
	far    [3]uint8
}

func (p *plane) distance(b *bounds, opposite uint8) matrix.Float {
	return p.normal[0]*b[p.far[0]^opposite][0] +
		p.normal[1]*b[p.far[1]^opposite][1] +
		p.normal[2]*b[p.far[2]^opposite][2] + p.dot
}

func (v *View) clipNode(n *node, mask uint8) (uint8, bool) {
	for todo := mask; todo != 0; todo &= todo - 1 {
		i := bits.TrailingZeros8(todo)
		p := &v.planes[i]
		if p.distance(&n.box, 0) < 0 {
			return 0, false
		}
		if p.distance(&n.box, 1) >= 0 {
			mask &^= 1 << i
		}
	}
	return mask, true
}

func (v *View) visit(id uint32, mask uint8, batch *Batch) {
	n := &v.index.nodes[id]
	mask, inside := v.clipNode(n, mask)
	if !inside {
		return
	}
	if mask == 0 {
		v.emit(n.first, n.end-n.first, batch)
	} else if n.right != 0 {
		v.visit(id+1, mask, batch)
		v.visit(n.right, mask, batch)
	} else {
	placements:
		for i := n.first; i < n.end; i++ {
			for todo := mask; todo != 0; todo &= todo - 1 {
				p := &v.planes[bits.TrailingZeros8(todo)]
				if p.distance(&v.index.boxes[i], 0) < 0 {
					continue placements
				}
			}
			v.emit(i, 1, batch)
		}
	}
}

func (v *View) emit(first, count uint32, b *Batch) {
	b.Count += count
	if uint32(len(v.ranges)) > b.FirstRange {
		last := &v.ranges[len(v.ranges)-1]
		if last.First+last.Count == first {
			last.Count += count
			return
		}
	}
	v.ranges = append(v.ranges, Range{first, count})
}
