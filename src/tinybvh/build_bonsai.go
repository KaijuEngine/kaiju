// Derived from TinyBVH, Jacco Bikker / Breda University of Applied Sciences (MIT).
package tinybvh

import (
	"sync"
	"sync/atomic"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh/internal/buildsimd"
)

// Bonsai (Ganestam et al.): count-sort centroids into nearly cubic
// cells targeting one grid cell per 256 input primitives.
func (t *builder) grid(s buildRange) []buildRange {
	box := buildsimd.Bounds(t.fragments)
	ext := box.Max.Subtract(box.Min)
	longest := max(ext[0], ext[1], ext[2])
	dims := [3]int{1, 1, 1}
	cells := 1
	if longest > 0 && longest <= matrix.FloatMax {
		for res := 2; res <= 1024 && cells < s.count/256; res++ {
			for k := range 3 {
				dims[k] = max(1, int(ext[k]/longest*matrix.Float(res)+0.5))
			}
			cells = dims[0] * dims[1] * dims[2]
		}
	}
	if cells == 1 {
		return append(t.cells[:0], s)
	}
	var scale matrix.Vec3
	for k := range 3 {
		if ext[k] > 0 {
			scale[k] = matrix.Float(dims[k]) / ext[k]
		}
	}
	buildsimd.Classify(t.fragments, box.Min, scale, max(dims[0], dims[1], dims[2]), t.ids)
	t.hist = resized(t.hist, cells)
	hist := t.hist
	clear(hist)
	for i, id := range t.ids {
		x, y, z := min(int(id[0]), dims[0]-1), min(int(id[1]), dims[1]-1), min(int(id[2]), dims[2]-1)
		j := x + dims[0]*(y+dims[1]*z)
		hist[j]++
		t.ids[i][0] = uint32(j)
	}
	spans := t.cells[:0]
	off := 0
	for i, n := range hist {
		if n > 0 {
			spans = append(spans, buildRange{first: off, count: n, capacity: n, node: 2 * off})
		}
		hist[i] = off
		off += n
	}
	for i, f := range t.fragments {
		j := t.ids[i][0]
		t.scratch[hist[j]] = f
		hist[j]++
	}
	copy(t.fragments, t.scratch)
	return spans
}

// Bonsai HQ recursively chooses between centroid and clipped spatial
// partitions. Reuse the SBVH candidate evaluator and per-task split budget.
func (t *builder) hqCells(s buildRange) []buildRange {
	threshold := max(1024, 512+int(7680*matrix.Clamp((matrix.Float(s.count)-100000)/3900000, 0, 1)))
	cells := t.cells[:0]
	var visit func(buildRange, int)
	visit = func(r buildRange, depth int) {
		if r.count <= threshold || depth >= 32 {
			cells = append(cells, r)
			return
		}
		box := fragBox(buildsimd.Bounds(t.fragments[r.first : r.first+r.count]))
		split := t.objectSplit(r, box)
		if r.capacity > r.count {
			split = t.spatialSplit(r, box, split)
		}
		left, right := t.partition(r, split)
		visit(left, depth+1)
		visit(right, depth+1)
	}
	visit(s, 0)
	return cells
}

func (t *builder) parallelCells(cells []buildRange) {
	var next atomic.Uint32
	var wg sync.WaitGroup
	for range min(t.opts.Workers, len(cells)) {
		wg.Go(func() {
			for {
				i := int(next.Add(1) - 1)
				if i >= len(cells) {
					return
				}
				t.subdivide(cells[i], 48, 1)
			}
		})
	}
	wg.Wait()
}

func (t *builder) bonsai(s buildRange) uint32 {
	var cells []buildRange
	if t.opts.Builder == BonsaiHQ {
		cells = t.hqCells(s)
	} else {
		cells = t.grid(s)
	}
	if cap(cells) > cap(t.cells) {
		t.cells = cells
	}
	if len(cells) == 1 {
		t.subdivide(s, 0, t.opts.Workers)
		return 0
	}

	// The mini trees can be constructed in any order; each range has
	// independent reservations. Reserve half the depth for the top tree.
	if t.opts.Workers > 1 {
		t.parallelCells(cells)
	} else {
		for _, cell := range cells {
			t.subdivide(cell, 48, 1)
		}
	}
	var area matrix.Float
	for _, cell := range cells {
		area += halfArea(t.nodes[cell.node].Bounds)
	}
	threshold := area * 0.1 / matrix.Float(len(cells))

	// Each cut frees a branch. Along with the unused slots between cells,
	// these exactly cover the internal nodes required for the top tree.
	free := t.free[:0]
	promoted := t.promoted[:0]
	var prune func(uint32)
	prune = func(i uint32) {
		n := t.nodes[i]
		if n.count > 0 || halfArea(n.Bounds) <= threshold {
			promoted = append(promoted, fragment{Min: n.Min, Max: n.Max, ID: i})
		} else {
			free = append(free, i)
			prune(n.left)
			prune(n.right)
		}
	}
	// Both partitioners produce disjoint ranges in node order. Reclaim
	// their gaps (including the HQ partition's former internal nodes).
	firstFree := 0
	for _, cell := range cells {
		prune(uint32(cell.node))
		for i := firstFree; i < cell.node; i++ {
			free = append(free, uint32(i))
		}
		firstFree = cell.node + 2*cell.capacity - 1
	}
	// A top leaf must refer to exactly one promoted root. Even when no
	// plane separates their centroids, partition() halves the range.
	t.free, t.promoted = free, promoted
	top := builder{opts: t.opts, fragments: promoted, ids: t.ids, scratch: t.scratch}
	top.opts.Builder = SAH
	var connect func(buildRange, int) uint32
	connect = func(r buildRange, depth int) uint32 {
		if r.count == 1 {
			return promoted[r.first].ID
		}
		i := free[len(free)-1]
		free = free[:len(free)-1]
		box := fragBox(buildsimd.Bounds(promoted[r.first : r.first+r.count]))
		split := splitPlane{axis: -1}
		// Leave enough depth for balanced fallback even on highly skewed input.
		if uint64(1)<<uint(47-depth) >= uint64(r.count) {
			split = top.objectSplit(r, box)
		}
		left, right := top.partition(r, split)
		t.nodes[i] = buildNode{Bounds: box, left: connect(left, depth+1), right: connect(right, depth+1)}
		return i
	}
	return connect(buildRange{count: len(promoted), capacity: len(promoted)}, 0)
}
