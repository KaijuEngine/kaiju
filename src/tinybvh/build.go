// Derived from TinyBVH, Jacco Bikker / Breda University of Applied Sciences (MIT).
package tinybvh

import (
	"cmp"
	"errors"
	"slices"
	"sync"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh/internal/buildsimd"
)

type fragment = buildsimd.Fragment

type buildNode struct {
	Bounds
	left, right uint32 // left is a fragment offset in a leaf
	count       uint32
}

// BuildScratch retains reusable, pointer-free working arrays for repeat
// builds. The zero value is ready. Do not use one scratch concurrently
// or copy it after first use. Built trees never borrow its storage.
type BuildScratch struct {
	bounds []Bounds
	worker builder
}

type builder struct {
	nodes              []buildNode
	fragments, scratch []fragment
	ids                [][3]uint32
	suffix             []Bounds
	priority           []matrix.Float
	// H-PLOC Morton order and active clusters.
	codes, delta []uint64
	clusters     []uint32
	parent, size []int
	// Bonsai cell assignments, pruned roots and free branches.
	hist     []int
	cells    []buildRange
	promoted []fragment
	free     []uint32
	verts    []matrix.Vec3
	indices  []uint32
	opts     Options
	rootArea matrix.Float
}

func halfArea(b Bounds) matrix.Float {
	d := b.Max.Subtract(b.Min)
	return d[0]*d[1] + d[1]*d[2] + d[2]*d[0]
}

func mergeBoxes(a, b Bounds) Bounds {
	for k := range 3 {
		a.Min[k] = min(a.Min[k], b.Min[k])
		a.Max[k] = max(a.Max[k], b.Max[k])
	}
	return a
}

func fragBox(f fragment) Bounds { return Bounds{Min: f.Min, Max: f.Max} }

func resized[T any](old []T, n int) []T {
	if cap(old) < n {
		return make([]T, n)
	}
	return old[:n]
}

func buildTree(b *BVH, bounds []Bounds, opts Options, scratch *BuildScratch) error {
	size := len(bounds)
	if size == 0 {
		b.nodes = nil
		b.prim = nil
		b.spatial = false
		return nil
	}
	if opts.Builder == Presplit {
		size += int(uint64(size) * 3 / 10)
	} else if b.spatial {
		size += size / 2
	}
	if size <= 0 || uint64(size)*2 > 1<<32 || size > int(^uint(0)>>1)/2 {
		return errors.New("tinybvh: build exceeds node index range")
	}
	var t *builder
	if scratch == nil {
		t = new(builder)
	} else {
		t = &scratch.worker
	}
	t.opts, t.verts, t.indices = opts, b.verts, b.indices
	t.nodes = resized(t.nodes, 2*size-1)
	t.fragments = resized(t.fragments, size)
	for i, box := range bounds {
		t.fragments[i] = fragment{Min: box.Min, Max: box.Max, ID: uint32(i)}
	}
	rootBox := fragBox(buildsimd.Bounds(t.fragments[:len(bounds)]))
	t.rootArea = halfArea(rootBox)
	var root uint32
	if opts.Builder == HPLOC {
		root = t.hploc()
	} else if opts.Builder == Quick {
		t.quick(buildRange{count: size, capacity: size}, rootBox, 0)
	} else {
		t.scratch = resized(t.scratch, size)
		t.ids = resized(t.ids, size)
		if opts.Builder == FullSweep {
			t.suffix = resized(t.suffix, size)
		}
		span := buildRange{count: len(bounds), capacity: size}
		if opts.Builder == Presplit {
			span.count = t.presplit(len(bounds), rootBox)
			span.capacity = span.count
		}
		if opts.Builder == Bonsai || opts.Builder == BonsaiHQ {
			root = t.bonsai(span)
		} else {
			t.subdivide(span, 0, opts.Workers)
		}
	}
	t.verts, t.indices = nil, nil
	t.emit(b, root)
	return nil
}

// BuildQuick partitions in place with no bin or sorting scratch. As in
// TinyBVH, equal longest extents fall back to X and an empty side ends
// subdivision. A leaf can therefore exceed the SAH builder's target.
func (t *builder) quick(s buildRange, box Bounds, depth int) {
	n := &t.nodes[s.node]
	*n = buildNode{Bounds: box, left: uint32(s.first), count: uint32(s.count)}
	if s.count <= 1 || depth >= 95 {
		return
	}
	d := box.Max.Subtract(box.Min)
	axis := 0
	if d[1] > d[0] && d[1] > d[2] {
		axis = 1
	}
	if d[2] > d[0] && d[2] > d[1] {
		axis = 2
	}
	mid := box.Min[axis]*.5 + box.Max[axis]*.5
	items := t.fragments[s.first : s.first+s.count]
	i, j := 0, len(items)
	for i < j {
		if items[i].Min[axis]*.5+items[i].Max[axis]*.5 < mid {
			i++
		} else {
			j--
			items[i], items[j] = items[j], items[i]
		}
	}
	if i == 0 || i == len(items) {
		return
	}
	l, r := s.children(i, len(items)-i)
	n.left, n.right, n.count = uint32(l.node), uint32(r.node), 0
	t.quick(l, fragBox(buildsimd.Bounds(items[:i])), depth+1)
	t.quick(r, fragBox(buildsimd.Bounds(items[i:])), depth+1)
}

// Emit the binary sibling-pair layout, and linearize each subtree's
// primitive references in traversal order. Discard unused split budget.
func (t *builder) emit(b *BVH, root uint32) {
	var leaves, prims int
	var count func(uint32)
	count = func(i uint32) {
		n := &t.nodes[i]
		if n.count == 0 {
			count(n.left)
			count(n.right)
			return
		}
		leaves++
		prims += int(n.count)
	}
	count(root)
	b.nodes = resized(b.nodes, 2*leaves-1)[:1]
	b.prim = resized(b.prim, prims)[:0]
	var visit func(uint32, uint32)
	visit = func(i, j uint32) {
		n := &t.nodes[i]
		dst := Node{Min: n.Min, Max: n.Max, Count: n.count}
		if n.count > 0 {
			dst.LeftFirst = uint32(len(b.prim))
			for _, f := range t.fragments[n.left : n.left+n.count] {
				b.prim = append(b.prim, f.ID)
			}
		} else {
			dst.LeftFirst = uint32(len(b.nodes))
			b.nodes = b.nodes[:len(b.nodes)+2]
			visit(n.left, dst.LeftFirst)
			visit(n.right, dst.LeftFirst+1)
		}
		b.nodes[j] = dst
	}
	visit(root, 0)
}

// A subtree with capacity n owns 2*n-1 temporary nodes, plus n slots in
// each scratch array. Splitting its reservation in two lets the children run
// concurrently without locks or scheduling-dependent node numbers.
type buildRange struct{ first, count, capacity, node int }

func (s buildRange) children(nl, nr int) (buildRange, buildRange) {
	// Reserve remaining split budget in proportion to child sizes.
	lc := int(uint64(s.capacity) * uint64(nl) / uint64(nl+nr))
	return buildRange{s.first, nl, lc, s.node + 1}, buildRange{s.first + lc, nr, s.capacity - lc, s.node + 2*lc}
}

func (t *builder) subdivide(s buildRange, depth, workers int) {
	items := t.fragments[s.first : s.first+s.count]
	box := fragBox(buildsimd.Bounds(items))
	n := &t.nodes[s.node]
	*n = buildNode{Bounds: box, left: uint32(s.first), count: uint32(s.count)}
	if s.count <= 1 {
		return
	}
	if depth >= 95 {
		if t.opts.Builder == Presplit {
			n.deduplicate(items)
		}
		return
	}
	split := t.objectSplit(s, box)
	if s.capacity > s.count && split.overlap > t.rootArea*1e-5 {
		split = t.spatialSplit(s, box, split)
	}
	// LeafSize bounds leaf cardinality, except at the depth guard.
	// A cost comparison may split small leaves too.
	if s.count <= t.opts.LeafSize && (split.axis < 0 || split.cost*t.opts.IntersectionCost >= halfArea(box)*(matrix.Float(s.count)*t.opts.IntersectionCost-t.opts.TraversalCost)) {
		if t.opts.Builder == Presplit {
			n.deduplicate(items)
		}
		return
	}
	l, r := t.partition(s, split)
	n.left, n.right, n.count = uint32(l.node), uint32(r.node), 0
	if workers > 1 && s.count >= 2048 {
		lw := max(1, min(workers-1, int(uint64(workers)*uint64(l.count)/uint64(l.count+r.count))))
		var wg sync.WaitGroup
		wg.Go(func() { t.subdivide(l, depth+1, lw) })
		t.subdivide(r, depth+1, workers-lw)
		wg.Wait()
	} else {
		t.subdivide(l, depth+1, 1)
		t.subdivide(r, depth+1, 1)
	}
}

type splitPlane struct {
	axis, bin     int
	cost, overlap matrix.Float
	spatial       bool
	position      matrix.Float
}

func (sp *splitPlane) consider(l, r Bounds, nl, nr, axis, bin int) {
	cost := matrix.Float(nl)*halfArea(l) + matrix.Float(nr)*halfArea(r)
	if cost >= sp.cost || matrix.IsNaN(cost) {
		return
	}
	*sp = splitPlane{axis: axis, bin: bin, cost: cost}
	o := Bounds{Min: matrix.Vec3Max(l.Min, r.Min), Max: matrix.Vec3Min(l.Max, r.Max)}
	if o.Min[0] <= o.Max[0] && o.Min[1] <= o.Max[1] && o.Min[2] <= o.Max[2] {
		sp.overlap = halfArea(o)
	}
}

type binBox struct {
	Bounds
	count int
}

func (b *binBox) add(box Bounds, count int) {
	if count == 0 {
		return
	}
	if b.count == 0 {
		b.Bounds = box
	} else {
		b.Bounds = mergeBoxes(b.Bounds, box)
	}
	b.count += count
}

func (t *builder) objectSplit(s buildRange, box Bounds) splitPlane {
	if t.opts.Builder == FullSweep {
		return t.sweep(s)
	}
	sp := splitPlane{axis: -1, cost: matrix.FloatMax}
	count := t.opts.Bins
	fs := t.fragments[s.first : s.first+s.count]
	ids := t.ids[s.first : s.first+s.count]
	var scale matrix.Vec3
	for a := range 3 {
		if d := box.Max[a] - box.Min[a]; d > 0 {
			scale[a] = matrix.Float(count) / d
		}
	}
	var bins [3][64]fragment
	buildsimd.Histogram(fs, box.Min, scale, count, ids, &bins)
	for axis := range 3 {
		if scale[axis] == 0 {
			continue
		}
		var left binBox
		var right [64]binBox
		for k := count - 1; k > 0; k-- {
			if k < count-1 {
				right[k] = right[k+1]
			}
			v := bins[axis][k]
			right[k].add(fragBox(v), int(v.ID))
		}
		for k := 0; k < count-1; k++ {
			v := bins[axis][k]
			left.add(fragBox(v), int(v.ID))
			r := right[k+1]
			if left.count > 0 && r.count > 0 {
				sp.consider(left.Bounds, r.Bounds, left.count, r.count, axis, k)
			}
		}
	}
	return sp
}

func sortByCenter(fs []fragment, axis int) {
	slices.SortFunc(fs, func(a, b fragment) int {
		if c := cmp.Compare(a.Min[axis]*0.5+a.Max[axis]*0.5, b.Min[axis]*0.5+b.Max[axis]*0.5); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
}

// Full sweep considers every cut between consecutive sorted centroids.
func (t *builder) sweep(s buildRange) splitPlane {
	sp := splitPlane{axis: -1, cost: matrix.FloatMax}
	fs := t.fragments[s.first : s.first+s.count]
	suffix := t.suffix[s.first : s.first+s.count]
	for axis := range 3 {
		sortByCenter(fs, axis)
		suffix[len(fs)-1] = fragBox(fs[len(fs)-1])
		for i := len(fs) - 2; i > 0; i-- {
			suffix[i] = mergeBoxes(fragBox(fs[i]), suffix[i+1])
		}
		l := fragBox(fs[0])
		for i := 1; i < len(fs); i++ {
			sp.consider(l, suffix[i], i, len(fs)-i, axis, i-1)
			l = mergeBoxes(l, fragBox(fs[i]))
		}
	}
	return sp
}

func (t *builder) partition(s buildRange, sp splitPlane) (buildRange, buildRange) {
	if sp.spatial {
		return t.partitionSpatial(s, sp)
	}
	fs := t.fragments[s.first : s.first+s.count]
	nl := s.count / 2
	if sp.axis >= 0 {
		if t.opts.Builder == FullSweep {
			sortByCenter(fs, sp.axis)
			nl = sp.bin + 1
		} else {
			nl = buildsimd.Partition(fs, t.ids[s.first:s.first+s.count], sp.axis, uint32(sp.bin), t.scratch[s.first:s.first+s.count])
		}
	}
	l, r := s.children(nl, s.count-nl)
	if r.first != s.first+nl {
		copy(t.fragments[r.first:], fs[nl:])
	}
	return l, r
}
