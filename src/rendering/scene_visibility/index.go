// Package scene_visibility groups static placements by prototype and culls
// their world-space bounds. One immutable index can serve multiple views.
package scene_visibility

import (
	"fmt"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Placement describes one world-space AABB. Its input offset is its stable
// placement ID. Disabled entries keep their ID but never enter the hierarchy.
type Placement struct {
	Center, Extent matrix.Vec3
	Prototype      uint32
	Disabled       bool
}

// Each prototype has its own spatial tree. A node covers the same contiguous
// half-open range in boxes and IDs. Its left child immediately follows it.
type Index struct {
	ids        []uint32
	boxes      []bounds
	nodes      []node
	radii      []radiusRange // internal nodes in preorder, then leaves in placement order
	prototypes []prototype
	maxRanges  int
}

type prototype struct{ id, root uint32 }
type bounds [2]matrix.Vec3
type node struct {
	box               bounds
	first, end, right uint32
}

const leafSize = 32

func Build(src []Placement) (*Index, error) {
	return BuildFrom(len(src), func(i int) Placement { return src[i] })
}

func (p Placement) bounds() (bounds, bool) {
	a, b := p.Center.Subtract(p.Extent), p.Center.Add(p.Extent)
	if p.Extent[0] < 0 || p.Extent[1] < 0 || p.Extent[2] < 0 || a.IsNaN() || a.IsInf(0) || b.IsNaN() || b.IsInf(0) {
		return bounds{}, false
	}
	return bounds{a, b}, true
}

// BuildSpatiallyOrdered preserves the order of one spatially grouped,
// all-enabled prototype. Each placement is read exactly once in ID order.
// Use BuildFrom for unsorted data, disabled entries or multiple prototypes.
func BuildSpatiallyOrdered(count int, at func(int) Placement) (*Index, error) {
	if count < 0 || uint64(count) > 1<<32-1 || (count > 0 && at == nil) {
		return nil, fmt.Errorf("invalid visibility source of size %d", count)
	}
	if count == 0 {
		return &Index{}, nil
	}
	leaves := 1 + (count-1)/leafSize
	idx := &Index{
		ids: make([]uint32, count), boxes: make([]bounds, count),
		nodes: make([]node, 2*leaves-1), prototypes: make([]prototype, 1),
		radii:     make([]radiusRange, 2*leaves-1),
		maxRanges: count/2 + count%2,
	}
	for i := range count {
		p := at(i)
		if i == 0 {
			idx.prototypes[0].id = p.Prototype
		}
		if p.Disabled || p.Prototype != idx.prototypes[0].id {
			return nil, fmt.Errorf("expected one enabled prototype at placement %d", i)
		}
		box, ok := p.bounds()
		if !ok {
			return nil, fmt.Errorf("invalid bounds at placement %d", i)
		}
		idx.ids[i], idx.boxes[i] = uint32(i), box
	}
	idx.buildOrdered(0, 0, count, leaves)
	return idx, nil
}

// Each subtree of L consecutive leaves occupies 2L-1 preorder slots.
// Merge child bounds bottom up, never rescanning or partitioning a range.
func (idx *Index) buildOrdered(id, first, end, leaves int) bounds {
	n := &idx.nodes[id]
	n.first, n.end = uint32(first), uint32(end)
	if leaves == 1 {
		n.box = idx.boxes[first]
		r2 := radiusSquared(n.box)
		r := radiusRange{r2, r2}
		for _, b := range idx.boxes[first+1 : end] {
			n.box[0] = matrix.Vec3Min(n.box[0], b[0])
			n.box[1] = matrix.Vec3Max(n.box[1], b[1])
			r2 = radiusSquared(b)
			r.low, r.high = min(r.low, r2), max(r.high, r2)
		}
		idx.radii[idx.leafRadius(n.first)] = r
	} else {
		left := leaves / 2
		mid := first + left*leafSize
		n.right = uint32(id + 2*left)
		a := idx.buildOrdered(id+1, first, mid, left)
		b := idx.buildOrdered(int(n.right), mid, end, leaves-left)
		x, y := idx.nodeRadius(uint32(id+1)), idx.nodeRadius(n.right)
		idx.radii[id-first/leafSize] = radiusRange{min(x.low, y.low), max(x.high, y.high)}
		n.box = bounds{matrix.Vec3Min(a[0], b[0]), matrix.Vec3Max(a[1], b[1])}
	}
	return n.box
}

// MaxRadiusSquared bounds every placement in a spatially ordered field.
func (idx *Index) MaxRadiusSquared() matrix.Float {
	if len(idx.radii) == 0 {
		return matrix.FloatMax
	}
	return idx.nodeRadius(0).high
}

// Internal nodes precede their children, so exactly first/leafSize leaves
// precede this node. Separating the two ranges gives the page-delta path
// direct access by placement offset without another lookup table.
func (idx *Index) nodeRadius(id uint32) radiusRange {
	n := &idx.nodes[id]
	if n.right == 0 {
		return idx.radii[idx.leafRadius(n.first)]
	}
	return idx.radii[id-n.first/leafSize]
}

func (idx *Index) leafRadius(first uint32) int {
	return len(idx.radii)/2 + int(first/leafSize)
}

// BuildFrom avoids a temporary placement array for existing scene stores.
// The source must be stable during the two consecutive scans. The index
// retains neither the callback nor a reference to the input.
func BuildFrom(count int, at func(int) Placement) (*Index, error) {
	if count < 0 || uint64(count) > 1<<32-1 || (count > 0 && at == nil) {
		return nil, fmt.Errorf("invalid visibility source of size %d", count)
	}
	var ids []uint32
	cursor := make(map[uint32]int)
	for i := range count {
		p := at(i)
		if p.Disabled {
			continue
		}
		if cursor[p.Prototype] == 0 {
			ids = append(ids, p.Prototype)
		}
		cursor[p.Prototype]++
	}
	slices.Sort(ids)
	idx := &Index{prototypes: make([]prototype, 0, len(ids))}
	total := 0
	for _, id := range ids {
		size := cursor[id]
		cursor[id] = total
		total += size
		// Alternating visible and hidden entries maximize disjoint ranges.
		idx.maxRanges += size/2 + size%2
	}
	idx.ids = make([]uint32, total)
	idx.boxes = make([]bounds, total)
	for i := range count {
		p := at(i)
		if p.Disabled {
			continue
		}
		box, ok := p.bounds()
		if !ok {
			return nil, fmt.Errorf("invalid bounds at placement %d", i)
		}
		next := cursor[p.Prototype]
		idx.ids[next] = uint32(i)
		idx.boxes[next] = box
		cursor[p.Prototype] = next + 1
	}
	idx.nodes = make([]node, 0, total/(leafSize/3)+len(ids))
	first := 0
	for _, id := range ids {
		end := cursor[id]
		idx.prototypes = append(idx.prototypes, prototype{id, idx.build(first, end)})
		first = end
	}
	return idx, nil
}

// PlacementIDs is a persistent, read-only remap. Upload this once and resolve
// each visible range as ids[r.First:r.First+r.Count].
func (idx *Index) PlacementIDs() []uint32 { return idx.ids }

// StorageBytes counts the retained backing arrays, excluding allocator overhead.
func (idx *Index) StorageBytes() uint64 {
	return uint64(cap(idx.ids))*4 + uint64(cap(idx.boxes))*uint64(unsafe.Sizeof(bounds{})) +
		uint64(cap(idx.nodes))*uint64(unsafe.Sizeof(node{})) + uint64(cap(idx.radii))*uint64(unsafe.Sizeof(radiusRange{})) +
		uint64(cap(idx.prototypes))*uint64(unsafe.Sizeof(prototype{}))
}

func (idx *Index) build(first, end int) uint32 {
	id := uint32(len(idx.nodes))
	box := idx.boxes[first]
	for _, b := range idx.boxes[first+1 : end] {
		box[0] = matrix.Vec3Min(box[0], b[0])
		box[1] = matrix.Vec3Max(box[1], b[1])
	}
	idx.nodes = append(idx.nodes, node{box: box, first: uint32(first), end: uint32(end)})
	if end-first > leafSize {
		span := box[1].Subtract(box[0])
		axis := 0
		for j := 1; j < 3; j++ {
			if span[j] > span[axis] {
				axis = j
			}
		}
		split := box[0][axis]*.5 + box[1][axis]*.5
		mid := first
		for i := first; i < end; i++ {
			b := idx.boxes[i]
			if b[0][axis]*.5+b[1][axis]*.5 < split {
				idx.boxes[i], idx.boxes[mid] = idx.boxes[mid], idx.boxes[i]
				idx.ids[i], idx.ids[mid] = idx.ids[mid], idx.ids[i]
				mid++
			}
		}
		// Keep depth bounded for outliers and coincident centers.
		if min(mid-first, end-mid) < (end-first)/16 {
			mid = first + (end-first)/2
		}
		idx.build(first, mid)
		right := idx.build(mid, end)
		idx.nodes[id].right = right
	}
	return id
}
