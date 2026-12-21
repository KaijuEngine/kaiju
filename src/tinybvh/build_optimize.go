// Derived from TinyBVH, Jacco Bikker / Breda University of Applied Sciences (MIT).
package tinybvh

import (
	"cmp"
	"slices"
	"sync"

	"kaijuengine.com/matrix"
)

// Depth is the longest path from the root to a leaf in edges.
func (b *BVH) Depth() int {
	if b == nil || len(b.nodes) == 0 {
		return 0
	}
	var depth func(uint32) int
	depth = func(i uint32) int {
		n := b.nodes[i]
		if n.Count > 0 {
			return 0
		}
		return 1 + max(depth(n.LeftFirst), depth(n.LeftFirst+1))
	}
	return depth(0)
}

// SAHCost gives the expected traversal and intersection cost, normalized
// by the root's area. The empty and zero-area trees return zero.
func (b *BVH) SAHCost() matrix.Float {
	root, ok := b.Bounds()
	if !ok || halfArea(root) == 0 {
		return 0
	}
	var cost float64
	for _, n := range b.nodes {
		weight := float64(b.opts.TraversalCost)
		if n.Count > 0 {
			weight = float64(n.Count) * float64(b.opts.IntersectionCost)
		}
		cost += weight * float64(halfArea(n.Bounds()))
	}
	return matrix.Float(cost / float64(halfArea(root)))
}

const noParent = ^uint32(0)

type editTree struct {
	builder
	parent []uint32
	root   uint32
}

func (b *BVH) editableTree() *editTree {
	e := &editTree{parent: make([]uint32, len(b.nodes))}
	e.nodes = make([]buildNode, len(b.nodes))
	e.fragments = make([]fragment, len(b.prim))
	e.parent[0] = noParent
	for i, n := range b.nodes {
		node := buildNode{Bounds: n.Bounds(), left: n.LeftFirst, count: n.Count}
		if n.Count == 0 {
			node.right = n.LeftFirst + 1
			e.parent[node.left], e.parent[node.right] = uint32(i), uint32(i)
		}
		e.nodes[i] = node
	}
	for i, id := range b.prim {
		e.fragments[i].ID = id
	}
	return e
}

// Compact repacks sibling pairs and leaf references in depth-first
// order and releases excess node and index capacity.
func (b *BVH) Compact() {
	if b == nil || len(b.nodes) == 0 {
		return
	}
	e := b.editableTree()
	b.nodes, b.prim = nil, nil
	e.emit(b, 0)
	b.repack()
}

func (e *editTree) replace(old, next uint32) {
	p := e.parent[old]
	if p == noParent {
		e.root = next
	} else if e.nodes[p].left == old {
		e.nodes[p].left = next
	} else {
		e.nodes[p].right = next
	}
	e.parent[next] = p
}

// Return the area saved on this ancestor chain. Cost of each leaf is
// unchanged by reinsertion, so only the inner nodes matter.
func (e *editTree) repair(i uint32) matrix.Float {
	var gain matrix.Float
	for ; i != noParent; i = e.parent[i] {
		n := &e.nodes[i]
		box := mergeBoxes(e.nodes[n.left].Bounds, e.nodes[n.right].Bounds)
		if box == n.Bounds {
			break
		}
		gain += halfArea(n.Bounds) - halfArea(box)
		n.Bounds = box
	}
	return gain
}

type proposal struct {
	input, target uint32
	gain          matrix.Float
}

func (e *editTree) sibling(i uint32) uint32 {
	n := e.nodes[e.parent[i]]
	if n.left == i {
		return n.right
	}
	return n.left
}

// Meister & Bittner's reinsertion search. Ascend from the input and
// visit each sibling subtree in turn. Every ancestor that shrinks
// contributes to the available saving; descending into a sibling costs
// the amount it must expand to contain the input.
func (e *editTree) search(i uint32, minGain matrix.Float) proposal {
	p := e.parent[i]
	if p == noParent || p == e.root {
		return proposal{}
	}
	best := proposal{input: i, target: noParent, gain: minGain}
	box := e.nodes[i].Bounds
	area := halfArea(box)
	var visit func(uint32, matrix.Float)
	visit = func(j uint32, saving matrix.Float) {
		n := e.nodes[j]
		combined := halfArea(mergeBoxes(n.Bounds, box))
		if gain := saving - combined; gain > best.gain {
			best.gain, best.target = gain, j
		}
		saving -= combined - halfArea(n.Bounds)
		if n.count == 0 && saving-area > best.gain {
			visit(n.left, saving)
			visit(n.right, saving)
		}
	}
	saving := halfArea(e.nodes[p].Bounds)
	retained := e.nodes[e.sibling(i)].Bounds
	for child := i; child != e.root; child = e.parent[child] {
		other := e.sibling(child)
		visit(other, saving)
		pivot := e.parent[child]
		if pivot != p {
			retained = mergeBoxes(retained, e.nodes[other].Bounds)
			if gain := saving - halfArea(mergeBoxes(retained, box)); pivot != e.root && gain > best.gain {
				best.gain, best.target = gain, pivot
			}
			saving += halfArea(e.nodes[pivot].Bounds) - halfArea(retained)
		}
	}
	if best.target == noParent {
		return proposal{}
	}
	return best
}

// Earlier moves in this batch may have changed the tree. Check for
// cycles and reprice each proposal before committing it.
func (e *editTree) reinsert(move proposal, minGain matrix.Float) {
	i, target := move.input, move.target
	p := e.parent[i]
	if p == noParent || p == e.root || target == p || target == e.root {
		return
	}
	for j := target; j != noParent; j = e.parent[j] {
		if j == i {
			return
		}
	}
	branch := e.nodes[p]
	sibling := e.sibling(i)
	if sibling == target {
		return
	}
	e.replace(p, sibling)
	saving := halfArea(branch.Bounds) + e.repair(e.parent[sibling])
	box := e.nodes[i].Bounds
	saving -= halfArea(mergeBoxes(box, e.nodes[target].Bounds))
	for j := e.parent[target]; j != noParent && saving > minGain; j = e.parent[j] {
		n := e.nodes[j]
		grown := mergeBoxes(box, n.Bounds)
		if grown == n.Bounds {
			break
		}
		saving -= halfArea(grown) - halfArea(n.Bounds)
	}
	if !(saving > minGain) {
		target = sibling
	}
	e.replace(target, p)
	if target != sibling {
		branch.left, branch.right = i, target
	}
	branch.Bounds = mergeBoxes(box, e.nodes[target].Bounds)
	e.nodes[p] = branch
	e.parent[target] = p
	e.repair(e.parent[p])
}

// Optimize applies deterministic rounds of subtree reinsertion. Sample
// every eighth node per round as in TinyBVH; commit each move serially
// against current bounds so ancestry changes never invalidate a later move.
// Only a cheaper tree within the traversal depth budget is published.
func (b *BVH) Optimize(iterations int) {
	if b == nil || iterations <= 0 || len(b.nodes) < 5 {
		return
	}
	e := b.editableTree()
	minGain := halfArea(e.nodes[0].Bounds) * 1e-6
	stride := 8
	if len(e.nodes) < 64 {
		stride = 1
	}
	batch := make([]proposal, (len(e.nodes)+stride-1)/stride)
	workers := max(1, min(b.opts.Workers, len(batch)/128))
	for round := range iterations {
		start := round % stride
		moves := batch[:(len(e.nodes)-start+stride-1)/stride]
		var wg sync.WaitGroup
		for worker := range workers {
			search := func() {
				for j := worker; j < len(moves); j += workers {
					moves[j] = e.search(uint32(start+j*stride), minGain)
				}
			}
			if worker+1 == workers {
				search()
			} else {
				wg.Go(search)
			}
		}
		wg.Wait()
		slices.SortFunc(moves, func(a, b proposal) int {
			if c := cmp.Compare(b.gain, a.gain); c != 0 {
				return c
			}
			return cmp.Compare(a.input, b.input)
		})
		for _, move := range moves {
			if move.gain <= minGain {
				break
			}
			e.reinsert(move, minGain)
		}
	}
	candidate := BVH{opts: b.opts}
	e.emit(&candidate, e.root)
	if candidate.SAHCost() < b.SAHCost() && candidate.Depth() <= 95 {
		b.nodes, b.prim = candidate.nodes, candidate.prim
		b.repack()
	}
}
