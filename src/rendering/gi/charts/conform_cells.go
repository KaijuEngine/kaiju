// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"errors"
	"math"
	"math/big"
	"slices"
)

// Cut along one integer coordinate, always evaluating an intersection
// from the same lower endpoint even if the next face reverses that edge.
// Keep the cut coordinate exact so adjacent cells meet on the same line.
func conformClip(p cachePoly, axis int, value float64, lower bool) (out cachePoly) {
	if p.n < 3 {
		return
	}
	add := func(q cacheUV) {
		if out.n == 0 || out.points[out.n-1] != q {
			out.points[out.n] = q
			out.n++
		}
	}
	a := p.points[p.n-1]
	for _, b := range p.points[:p.n] {
		u, v := a, b
		if u[axis] > v[axis] {
			u, v = v, u
		}
		if u[axis] < value && value < v[axis] {
			q := u.Add(v.Subtract(u).Scale((value - u[axis]) / (v[axis] - u[axis])))
			q[axis] = value
			add(q)
		}
		if b[axis] == value || (b[axis] < value) == lower {
			add(b)
		}
		a = b
	}
	if out.n > 1 && out.points[0] == out.points[out.n-1] {
		out.n--
	}
	return
}

// All convex polygon vertices must be collinear for zero area. On a
// cancellation, test the determinant of the stored FP64 values exactly.
// In particular, do not discard a merely small footprint.
func conformArea(p *cachePoly) bool {
	if p.n < 3 {
		return false
	}
	a, b := p.points[0], p.points[1]
	for _, q := range p.points[2:p.n] {
		u, v := b.Subtract(a), q.Subtract(a)
		x, y := u[0]*v[1], u[1]*v[0]
		if math.Abs(x-y) > 8*0x1p-52*(math.Abs(x)+math.Abs(y)) {
			return true
		}
		var d [4]big.Rat
		var o big.Rat
		for i, c := range [2]cacheUV{b, q} {
			for k := range 2 {
				v := &d[2*i+k]
				v.Sub(v.SetFloat64(c[k]), o.SetFloat64(a[k]))
			}
		}
		if d[0].Mul(&d[0], &d[3]).Cmp(d[1].Mul(&d[1], &d[2])) != 0 {
			return true
		}
	}
	return false
}

// conformCells visits the supported part of each ordinary lattice cell.
// Reconstruction uses the same FP32 branch path as the reader, clipping
// the original triangle in FP64. The private band constants have no cells.
func (a *PieceAtlas) conformCells(geo []contactFace, emit func(key int, x, y int, poly cachePoly) error) error {
	if a == nil || emit == nil || len(geo) != len(a.Axes) || len(a.Rects) != len(a.Regions.Faces) || len(a.Rects) != len(a.Regions.Anchors) || len(a.Regions.Roots) != len(geo) {
		return errors.New("charts: invalid conforming atlas")
	}
	for key, r := range a.Rects {
		if r.W < 2 || r.H < 2 {
			continue
		}
		id := a.Regions.Faces[key]
		if id >= uint32(len(geo)) {
			return errors.New("charts: missing conforming face")
		}
		frame, err := makeCacheFrame(a.Axes[id], geo[id])
		if err != nil {
			return err
		}
		p := frame.triangle
		if a.owner(id, a.Regions.Anchors[key], &p) != uint32(key) || p.n < 3 {
			return errors.New("charts: lost conforming piece")
		}
		for y := r.V; y < r.V+r.H-1; y++ {
			row := conformClip(p, 1, float64(y), false)
			row = conformClip(row, 1, float64(y+1), true)
			for x := r.U; x < r.U+r.W-1; x++ {
				q := conformClip(row, 0, float64(x), false)
				q = conformClip(q, 0, float64(x+1), true)
				if !conformArea(&q) {
					continue
				}
				if err := emit(key, x, y, q); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type conformPatch struct {
	key, x, y int
	vertices  []cacheUV
}

// Insert T junctions in traversal order. The epsilon accounts for the
// independent FP64 clips of a shared edge. Axis cuts are already exact.
// Strict interior order and exact deduplication retain distinct endpoints.
func conformRing(ring []cacheUV, candidates []cacheUV) []cacheUV {
	out := make([]cacheUV, 0, len(ring))
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		d := b.Subtract(a)
		k := 0
		if math.Abs(d[1]) > math.Abs(d[0]) {
			k = 1
		}
		out = append(out, a)
		start := len(out)
		scale := max(1, math.Abs(a[0]), math.Abs(a[1]), math.Abs(b[0]), math.Abs(b[1]))
		pad := 16 * 0x1p-52 * scale * (math.Abs(d[0]) + math.Abs(d[1]))
		for _, q := range candidates {
			if q[k] <= min(a[k], b[k]) || q[k] >= max(a[k], b[k]) {
				continue
			}
			v := q.Subtract(a)
			if d[1-k] == 0 && v[1-k] != 0 || math.Abs(d[0]*v[1]-d[1]*v[0]) > pad {
				continue
			}
			// A corner of an almost degenerate patch can also lie
			// within the roundoff bound of a different edge. Preserve
			// every original vertex in its original position.
			if slices.Contains(ring, q) || slices.Contains(out[:start], q) {
				continue
			}
			out = append(out, q)
		}
		if len(out) > start {
			slices.SortFunc(out[start:], func(p, q cacheUV) int {
				if d[k] < 0 {
					p, q = q, p
				}
				if p[k] < q[k] {
					return -1
				}
				if p[k] > q[k] {
					return 1
				}
				return slices.Compare(p[:], q[:])
			})
			out = out[:start+len(slices.Compact(out[start:]))]
		}
	}
	return out
}

// Compare the actual four quadrature source IDs, including the separated
// atlas aliases. Repair only shared cells that cannot use the same four
// sources. A missing source never certifies agreement.
func (a *PieceAtlas) conformPatches(geo []contactFace) ([]conformPatch, error) {
	if a == nil || a.Width < 1 || a.Width > 1024 || a.Height < 1 || a.Height > 512 {
		return nil, errors.New("charts: invalid conforming atlas size")
	}
	taps := make([]uint32, a.Width*a.Height)
	for i, v := range a.Taps {
		if int(v) >= len(taps) || taps[v] != 0 {
			return nil, errors.New("charts: invalid conforming tap")
		}
		taps[v] = uint32(i + 1)
		if i < len(a.shared) && a.shared[i] != 0 {
			if int(a.shared[i]) > len(a.Taps) {
				return nil, errors.New("charts: invalid conforming alias")
			}
			taps[v] = a.shared[i]
		}
	}
	type cell struct{ grid, x, y int }
	type occupancy struct {
		ids                [4]uint32
		multiple, mismatch bool
	}
	grid := make([]int, len(a.Axes))
	ids := make(map[CacheAxes]int)
	for i, g := range a.Axes {
		g.Cols, g.Rows = 0, 0
		if ids[g] == 0 {
			ids[g] = i + 1
		}
		grid[i] = ids[g]
	}
	cells := make(map[cell]occupancy)
	err := a.conformCells(geo, func(key, x, y int, p cachePoly) error {
		r := a.Rects[key]
		start := r.X + x - r.U + (r.Y+y-r.V)*a.Width
		if start < 0 || start+a.Width+1 >= len(taps) {
			return errors.New("charts: conforming footprint outside atlas")
		}
		q := [4]uint32{taps[start], taps[start+1], taps[start+a.Width], taps[start+a.Width+1]}
		k := cell{grid[a.Regions.Faces[key]], x, y}
		c, seen := cells[k]
		if !seen && len(cells) >= 65536 {
			return errors.New("charts: conforming cell limit")
		}
		c.multiple = seen
		c.mismatch = c.mismatch || slices.Contains(q[:], 0) || seen && c.ids != q
		c.ids = q
		cells[k] = c
		return nil
	})
	if err != nil {
		return nil, err
	}
	var patches []conformPatch
	vertices := 0
	points := make(map[cell][]cacheUV)
	err = a.conformCells(geo, func(key, x, y int, p cachePoly) error {
		k := cell{grid[a.Regions.Faces[key]], x, y}
		if c := cells[k]; c.multiple && c.mismatch {
			vertices += p.n
			if vertices > 80000 || len(patches) >= 16384 {
				return errors.New("charts: conforming polygon capacity")
			}
			ring := slices.Clone(p.points[:p.n])
			patches = append(patches, conformPatch{key, x, y, ring})
			points[k] = append(points[k], ring...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Both passes walk in key,y,x order. Only the same cell and its
	// immediate neighbors can contribute T junctions to a clipped patch.
	var candidates []cacheUV
	work := 0
	for i, p := range patches {
		candidates = candidates[:0]
		for y := p.y - 1; y <= p.y+1; y++ {
			for x := p.x - 1; x <= p.x+1; x++ {
				candidates = append(candidates, points[cell{grid[a.Regions.Faces[p.key]], x, y}]...)
			}
		}
		work += len(p.vertices) * len(candidates)
		if len(candidates) > 4096 || work > 1<<25 {
			return nil, errors.New("charts: conforming junction work limit")
		}
		ring := conformRing(p.vertices, candidates)
		vertices += len(ring) - len(p.vertices)
		if len(ring) > 128 || vertices > 80000 {
			return nil, errors.New("charts: conforming edge capacity")
		}
		patches[i].vertices = ring
	}
	return patches, nil
}
