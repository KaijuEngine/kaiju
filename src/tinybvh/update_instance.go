package tinybvh

import "errors"

// The binary hierarchy and the SIMD layout share a topology, but a
// collapsed wide node skips some binary levels. Record the lane exposing
// each binary subtree as collapse chooses it. Leaf-only trees need no map.
type instancePaths struct {
	leaves []uint32
	steps  []instanceStep
}

type instanceStep struct {
	parent uint32
	wide   uint32
	lane   uint8 // one-based, zero if this subtree has no explicit wide lane
}

func (p *instancePaths) rebuild(b *BVH) {
	p.leaves = resized(p.leaves, len(b.instances))
	p.steps = resized(p.steps, len(b.nodes))
	clear(p.steps)
	for i, n := range b.nodes {
		if n.Count == 0 {
			p.steps[n.LeftFirst].parent = uint32(i)
			p.steps[n.LeftFirst+1].parent = uint32(i)
		} else {
			for _, id := range b.prim[n.LeftFirst : n.LeftFirst+n.Count] {
				p.leaves[id] = uint32(i)
			}
		}
	}
}

// UpdateInstance replaces one placement in input order, returning its new
// world bounds. The first update of a multi-node tree builds a reverse
// index. Later updates refit only one leaf and its ancestors, retaining
// the wide topology. Call UpdateInstances if several placements reference
// a BLAS whose bounds changed. Refitting requires exclusive access.
func (b *BVH) UpdateInstance(index uint32, v Instance) (Bounds, error) {
	if b == nil || b.kind != kindInstances || b.spatial || index >= uint32(len(b.instances)) {
		return Bounds{}, errors.New("tinybvh: instance update requires a valid index in a refittable TLAS")
	}
	data, box, err := prepareInstance(v)
	if err != nil {
		return Bounds{}, err
	}
	if b.paths == nil && len(b.nodes) > 1 {
		b.paths = new(instancePaths)
		b.repack()
	}
	b.instances[index], b.boxes[index] = data, box
	var id uint32
	if b.paths != nil {
		id = b.paths.leaves[index]
	}
	for {
		n := &b.nodes[id]
		prev := n.Bounds()
		b.refitNode(int(id))
		if id == 0 || n.Bounds() == prev {
			break
		}
		step := b.paths.steps[id]
		if step.lane != 0 {
			w := &b.wide[step.wide]
			putLane(&w.boxes.Min, int(step.lane)-1, n.Min)
			putLane(&w.boxes.Max, int(step.lane)-1, n.Max)
		}
		id = step.parent
	}
	return box, nil
}
