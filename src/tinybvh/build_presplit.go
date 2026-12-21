// Derived from TinyBVH, Jacco Bikker / Breda University of Applied Sciences (MIT).
package tinybvh

import "kaijuengine.com/matrix"

func longestExtent(f fragment) (int, matrix.Float) {
	d := f.Max.Subtract(f.Min)
	a := 0
	if d[1] > d[a] {
		a = 1
	}
	if d[2] > d[a] {
		a = 2
	}
	return a, d[a]
}

// Karras and Aila (2013), section 5. Distribute the default 30% extra
// reference budget by extent and empty area, then recursively cut each
// triangle on the dyadic grid of its largest axis.
func (t *builder) presplit(count int, root Bounds) int {
	remaining := len(t.fragments) - count
	if remaining == 0 {
		return count
	}
	t.priority = resized(t.priority, count)
	geometry := BVH{verts: t.verts, indices: t.indices}
	var sum float64
	for i, f := range t.fragments[:count] {
		_, extent := longestExtent(f)
		a, b, c := geometry.triangle(f.ID)
		empty := halfArea(fragBox(f)) - b.Subtract(a).Cross(c.Subtract(a)).Length()*0.5
		priority := matrix.Pow(extent*extent*max(0, empty), matrix.Float(1.0/3))
		t.priority[i] = priority
		sum += float64(priority)
	}
	if !(sum > 0) {
		return count
	}
	scale := matrix.Float(float64(count) * 0.3 / sum)
	for i, p := range t.priority {
		share := p * scale
		extra := 0
		if share > 0 {
			extra = min(int(share), remaining)
		}
		t.fragments[i].Spare = uint32(1 + extra)
		remaining -= extra
	}
	for i := 0; i < count; i++ {
		for t.fragments[i].Spare > 1 {
			f := t.fragments[i]
			axis, width := longestExtent(f)
			if width <= 0 {
				break
			}
			full := root.Max[axis] - root.Min[axis]
			size := matrix.Pow(matrix.Float(2), matrix.Floor(matrix.Log2(width/full))) * full
			if size <= 0 {
				size = width * 0.5
			}
			mid := f.Min[axis]*0.5 + f.Max[axis]*0.5
			pos := root.Min[axis] + matrix.Round((mid-root.Min[axis])/size)*size
			if !(pos > f.Min[axis] && pos < f.Max[axis]) {
				break
			}
			l, r := t.clipTriangle(f, axis, pos)
			_, dl := longestExtent(l)
			_, dr := longestExtent(r)
			share := matrix.Float(f.Spare) * dl / (dl + dr)
			l.Spare = max(1, min(f.Spare-1, uint32(share)))
			r.Spare = f.Spare - l.Spare
			t.fragments[i], t.fragments[count] = l, r
			count++
		}
	}
	return count
}

// Different pieces in the same leaf share a single intersection test.
func (n *buildNode) deduplicate(fs []fragment) {
	if len(fs) > 64 {
		return
	}
	distinct := 0
outer:
	for _, f := range fs {
		for _, p := range fs[:distinct] {
			if p.ID == f.ID {
				continue outer
			}
		}
		fs[distinct] = f
		distinct++
	}
	n.count = uint32(distinct)
}
