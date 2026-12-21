// Derived from TinyBVH, Jacco Bikker / Breda University of Applied Sciences (MIT).
package tinybvh

import "kaijuengine.com/matrix"

// clipTriangle uses the original triangle on every cut. Intersect each
// result with the previous fragment to keep repeated splits conservative.
// Only its three edges can add extrema on the cutting plane.
func (t *builder) clipTriangle(f fragment, axis int, pos matrix.Float) (fragment, fragment) {
	geometry := BVH{verts: t.verts, indices: t.indices}
	a, b, c := geometry.triangle(f.ID)
	pts := [3]matrix.Vec3{a, b, c}
	var l, r binBox
	for i, p := range pts {
		q := pts[(i+1)%3]
		if p[axis] <= pos {
			l.add(Bounds{p, p}, 1)
		}
		if p[axis] >= pos {
			r.add(Bounds{p, p}, 1)
		}
		if (p[axis] < pos && q[axis] > pos) || (p[axis] > pos && q[axis] < pos) {
			x := p.Add(q.Subtract(p).Scale((pos - p[axis]) / (q[axis] - p[axis])))
			x[axis] = pos
			l.add(Bounds{x, x}, 1)
			r.add(Bounds{x, x}, 1)
		}
	}
	left, right := f, f
	left.Max[axis], right.Min[axis] = pos, pos
	tighten := func(f *fragment, part binBox) {
		if part.count == 0 {
			return
		}
		// Allow outward rounding in the two axes that were interpolated.
		for k := range 3 {
			if k == axis {
				continue
			}
			pad := matrix.Float(8) * matrix.FloatEpsilon * max(matrix.Abs(a[k]), matrix.Abs(b[k]), matrix.Abs(c[k]))
			lo, hi := max(f.Min[k], part.Min[k]-pad), min(f.Max[k], part.Max[k]+pad)
			if lo <= hi {
				f.Min[k], f.Max[k] = lo, hi
			}
		}
	}
	tighten(&left, l)
	tighten(&right, r)
	return left, right
}

// Accumulate the prefix and suffix bounds of every candidate split. A
// fragment spanning several bins contributes a clipped box at each cut,
// and an unclipped one starting at its last (first for suffixes) bin.
func (t *builder) spatialSplit(s buildRange, box Bounds, best splitPlane) splitPlane {
	bins := t.opts.Bins
	for axis := range 3 {
		step := (box.Max[axis] - box.Min[axis]) / matrix.Float(bins)
		if !(step > 0 && step < matrix.FloatMax) {
			continue
		}
		var starts, ends, left, right [64]binBox
		var planes [64]matrix.Float
		for j := 0; j < bins-1; j++ {
			planes[j] = box.Min[axis] + matrix.Float(j+1)*step
		}
		for _, f := range t.fragments[s.first : s.first+s.count] {
			// At an exact plane a zero-width fragment goes left.
			first, last := 0, bins-1
			for first < bins-1 && f.Min[axis] >= planes[first] && f.Max[axis] > planes[first] {
				first++
			}
			for last > first && f.Max[axis] <= planes[last-1] {
				last--
			}
			starts[first].add(fragBox(f), 1)
			ends[last].add(fragBox(f), 1)
			for j := first; j < last; j++ {
				a, b := t.clipTriangle(f, axis, planes[j])
				left[j].add(fragBox(a), 1)
				right[j].add(fragBox(b), 1)
			}
		}
		var prefix, suffix binBox
		for j := 0; j < bins-1; j++ {
			prefix.add(ends[j].Bounds, ends[j].count)
			suffix.add(starts[bins-1-j].Bounds, starts[bins-1-j].count)
			left[j].add(prefix.Bounds, prefix.count)
			right[bins-2-j].add(suffix.Bounds, suffix.count)
		}
		for j := 0; j < bins-1; j++ {
			a, b := left[j], right[j]
			if a.count == 0 || b.count == 0 || a.count+b.count > s.capacity {
				continue
			}
			cost := halfArea(a.Bounds)*matrix.Float(a.count) + halfArea(b.Bounds)*matrix.Float(b.count)
			if cost < best.cost {
				best = splitPlane{cost: cost, axis: axis, position: planes[j], spatial: true}
			}
		}
	}
	return best
}

// Unsplitting saves fragment budget when a whole triangle can be assigned
// to one side without increasing the estimated intersection cost.
func (t *builder) partitionSpatial(s buildRange, sp splitPlane) (buildRange, buildRange) {
	fs := t.fragments[s.first : s.first+s.count]
	dst := t.scratch[s.first : s.first+s.capacity]
	var l, r binBox
	putLeft := func(f fragment) { dst[l.count] = f; l.add(fragBox(f), 1) }
	putRight := func(f fragment) { dst[s.capacity-1-r.count] = f; r.add(fragBox(f), 1) }
	for _, f := range fs {
		if f.Max[sp.axis] <= sp.position {
			putLeft(f)
		} else if f.Min[sp.axis] >= sp.position {
			putRight(f)
		}
	}
	for _, f := range fs {
		if f.Min[sp.axis] >= sp.position || f.Max[sp.axis] <= sp.position {
			continue
		}
		a, b := t.clipTriangle(f, sp.axis, sp.position)
		if l.count > 0 && r.count > 0 {
			cost := func(bin binBox, g fragment) matrix.Float {
				return matrix.Float(bin.count+1)*halfArea(mergeBoxes(bin.Bounds, fragBox(g))) - matrix.Float(bin.count)*halfArea(bin.Bounds)
			}
			split, cl, cr := cost(l, a)+cost(r, b), cost(l, f), cost(r, f)
			if cl <= split && cl <= cr {
				putLeft(f)
				continue
			}
			if cr <= split {
				putRight(f)
				continue
			}
		}
		putLeft(a)
		putRight(b)
	}
	left, right := s.children(l.count, r.count)
	copy(t.fragments[left.first:], dst[:l.count])
	copy(t.fragments[right.first:], dst[s.capacity-r.count:])
	return left, right
}
