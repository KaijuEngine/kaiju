// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"slices"

	"kaijuengine.com/matrix"
)

// A range stores the representatives of consecutive primitives before
// reduction across ranges. Their order controls both patch IDs and the
// sequence of ray directions. No radiance is retained here.
const rangeFaces = 64

type receiverRange struct {
	lo, hi matrix.Vec3
	end    int // exclusive index in the object's candidate arrays
}

func (r *receiverRange) include(points [3]matrix.Vec3, first bool) {
	if first {
		r.lo, r.hi = points[0], points[0]
	}
	for _, p := range points {
		r.lo = matrix.Vec3Min(r.lo, p)
		r.hi = matrix.Vec3Max(r.hi, p)
	}
}

type gridMove struct {
	from, to [6][3]int
	delta    [6]int
	levels   int
	step     matrix.Float
}

func movement(old, next Volume) gridMove {
	var m gridMove
	if old.Step != next.Step || old.Levels != next.Levels {
		return m
	}
	m.levels, m.step = next.Levels, next.Step
	step := next.Step
	for l := range next.Levels {
		a, b := old.lower(step), next.lower(step)
		m.from[l], m.to[l] = a, b
		m.delta[l] = orientations * (a[0] - b[0] + Side*(a[1]-b[1]+Side*(a[2]-b[2])))
		step *= 2
	}
	return m
}

// Compare the intersection with a cube in absolute cell coordinates.
// Empty intersections are equal even when clipped along different axes.
func sameCells(lo, hi, a, b [3]int, inset int) bool {
	emptyA, emptyB, same := false, false, true
	for k := range 3 {
		x, y := max(lo[k], a[k]+inset), min(hi[k], a[k]+Side-1-inset)
		u, v := max(lo[k], b[k]+inset), min(hi[k], b[k]+Side-1-inset)
		emptyA = emptyA || x > y
		emptyB = emptyB || u > v
		same = same && x == u && y == v
	}
	return same || emptyA && emptyB
}

func (m *gridMove) unchanged(r receiverRange) bool {
	if m.levels == 0 {
		return false
	}
	var lo, hi [3]int
	for k := range 3 {
		// Allow for interpolation and centroid rounding along the depth axis
		// of a clipped polygon. Conservatively rebuild near cell boundaries.
		pad := max(matrix.Abs(r.lo[k]), matrix.Abs(r.hi[k]), m.step) * 64 * matrix.FloatEpsilon
		lo[k] = int(matrix.Floor((r.lo[k] - pad) / m.step))
		hi[k] = int(matrix.Floor((r.hi[k] + pad) / m.step))
	}
	for l := range m.levels {
		a, b := m.from[l], m.to[l]
		if a != b && (!sameCells(lo, hi, a, b, 0) || l > 0 && !sameCells(lo, hi, a, b, Side/4+1)) {
			return false
		}
		// Pitch doubles at each level. Arithmetic shift rounds negative
		// coordinates down, matching Floor in Volume.collect.
		for k := range 3 {
			lo[k] >>= 1
			hi[k] >>= 1
		}
	}
	return true
}

func (obj *rigidObject) refresh(v Volume, move *gridMove, first, n int, get func(int) (Face, MappedFace), ids []uint32) error {
	var h History
	var order []uint32
	spans := slices.Clone(obj.spans)
	start := 0
	for i, r := range spans {
		if move != nil && move.unchanged(r) {
			for j := start; j < r.end; j++ {
				key := obj.sites[j]
				order = append(order, uint32(int(obj.indices[j])+move.delta[key.Level]))
				h.Sites = append(h.Sites, key)
			}
		} else {
			at := len(order)
			if err := v.collect(first+i*rangeFaces, first+min(n, (i+1)*rangeFaces), get, ids, &h, &order); err != nil {
				return err
			}
			for _, id := range order[at:] {
				ids[id] = 0
			}
		}
		start = r.end
		spans[i].end = len(order)
		// Dense overlapping geometry can yield many duplicate representatives.
		// Bound storage by falling back to one reduction for this placement.
		if len(order) > len(ids) {
			spans = nil
			break
		}
	}
	if len(spans) == 0 {
		h = History{}
		order = nil
		if err := v.collect(first, first+n, get, ids, &h, &order); err != nil {
			return err
		}
		for _, id := range order {
			ids[id] = 0
		}
	}
	obj.indices, obj.sites, obj.spans = order, h.Sites, spans
	return nil
}
