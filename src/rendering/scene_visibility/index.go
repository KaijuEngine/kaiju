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
		a, b := p.Center.Subtract(p.Extent), p.Center.Add(p.Extent)
		if p.Extent[0] < 0 || p.Extent[1] < 0 || p.Extent[2] < 0 || a.IsNaN() || a.IsInf(0) || b.IsNaN() || b.IsInf(0) {
			return nil, fmt.Errorf("invalid bounds at placement %d", i)
		}
		next := cursor[p.Prototype]
		idx.ids[next] = uint32(i)
		idx.boxes[next] = bounds{a, b}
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
		uint64(cap(idx.nodes))*uint64(unsafe.Sizeof(node{})) + uint64(cap(idx.prototypes))*uint64(unsafe.Sizeof(prototype{}))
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
