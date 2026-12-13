package jungle

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// Tree is a second CPU benchmark. Reorder a private copy of the bounds once,
// keeping the on-disk placement IDs. A fully contained subtree contributes
// a contiguous range without inspecting its individual objects.
type Tree struct {
	objects []object
	nodes   []node
}

type node struct {
	low, high        matrix.Vec3
	first, end, skip int
	triangles        int64
}

func (idx *Index) Tree(s *Scene) *Tree {
	t := &Tree{objects: make([]object, 0, len(idx.objects)), nodes: make([]node, 0, len(idx.objects)/16)}
	for _, o := range idx.objects {
		if s.Meshes[o.mesh].Triangles != 0 {
			t.objects = append(t.objects, o)
		}
	}
	if len(t.objects) > 0 {
		t.build(s, 0, len(t.objects))
	}
	return t
}

func (t *Tree) build(s *Scene, first, end int) int64 {
	objects := t.objects[first:end]
	low, high := objects[0].center, objects[0].center
	centerLow, centerHigh := low, high
	for _, o := range objects {
		low = matrix.Vec3Min(low, o.center.Subtract(o.extent))
		high = matrix.Vec3Max(high, o.center.Add(o.extent))
		centerLow = matrix.Vec3Min(centerLow, o.center)
		centerHigh = matrix.Vec3Max(centerHigh, o.center)
	}
	id := len(t.nodes)
	t.nodes = append(t.nodes, node{low: low, high: high, first: first, end: end})
	var total int64
	if len(objects) <= 32 {
		for _, o := range objects {
			total += int64(s.Meshes[o.mesh].Triangles)
		}
	} else {
		span := centerHigh.Subtract(centerLow)
		axis := 0
		for i := 1; i < 3; i++ {
			if span[i] > span[axis] {
				axis = i
			}
		}
		pivot := centerLow[axis] + span[axis]*.5
		mid := first
		for i := first; i < end; i++ {
			if t.objects[i].center[axis] < pivot {
				t.objects[i], t.objects[mid] = t.objects[mid], t.objects[i]
				mid++
			}
		}
		// Bound recursion for coincident instances and outliers.
		if mid-first < len(objects)/16 || end-mid < len(objects)/16 {
			mid = (first + end) / 2
		}
		total = t.build(s, first, mid) + t.build(s, mid, end)
	}
	t.nodes[id].skip = len(t.nodes)
	t.nodes[id].triangles = total
	return total
}

// Classify using the same plane equation and operand order as IntersectsFrustum.
func (n *node) classify(f *geometry.Frustum) (outside, inside bool) {
	inside = true
	for i := range f.Planes {
		p := &f.Planes[i]
		near, far := n.low, n.high
		for j := range 3 {
			if p.Normal[j] <= 0 {
				near[j], far[j] = far[j], near[j]
			}
		}
		if p.Normal.Dot(far)+p.Dot < 0 {
			return true, false
		}
		if p.Normal.Dot(near)+p.Dot < 0 {
			inside = false
		}
	}
	return false, inside
}

func (t *Tree) Count(s *Scene, f geometry.Frustum) (visible int, triangles int64) {
	for i := 0; i < len(t.nodes); {
		n := &t.nodes[i]
		outside, inside := n.classify(&f)
		switch {
		case outside:
		case inside:
			visible += n.end - n.first
			triangles += n.triangles
		case n.skip > i+1:
			i++
			continue
		default:
			for _, o := range t.objects[n.first:n.end] {
				box := geometry.NewAABB(o.center, o.extent)
				if box.IntersectsFrustum(f) {
					visible++
					triangles += int64(s.Meshes[o.mesh].Triangles)
				}
			}
		}
		i = n.skip
	}
	return
}
