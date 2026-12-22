package motion

import (
	"cmp"
	"errors"
	"slices"

	"kaijuengine.com/matrix"
)

// PathVertex carries the edge coverage to multiply into the paint's opacity.
type PathVertex struct {
	Position matrix.Vec2
	Coverage matrix.Float
}

type pathEmit = func(a, b, c PathVertex)

func pathNormal(a, b matrix.Vec2) matrix.Vec2 {
	d := b.Subtract(a)
	if length := d.Length(); length > 0 {
		return matrix.Vec2{-d[1], d[0]}.Shrink(length)
	}
	return matrix.Vec2{}
}

// Offset the meeting point of two edges by one unit. Limit the excursion
// at acute corners and reversals so a thin stroke cannot develop a long spike.
func pathMiter(a, b matrix.Vec2) matrix.Vec2 {
	n := a.Add(b)
	return n.Scale(2 / max(.125, matrix.Vec2Dot(n, n)))
}

func pathQuad(a, b, c, d PathVertex, emit pathEmit) {
	emit(a, b, c)
	emit(c, d, a)
}

// contours yields the distinct vertices of each subpath in drawing order.
func (p *Path) contours(yield func([]pathPoint, bool) bool) {
	for pts := p.points; len(pts) > 0; {
		n := 1
		for n < len(pts) && !pts[n].move {
			n++
		}
		contour := pts[:n]
		closed := contour[n-1].close
		if closed {
			contour = contour[:n-1]
		}
		if !yield(contour, closed) {
			return
		}
		pts = pts[n:]
	}
}

type fillRing struct {
	points []pathPoint
	side   matrix.Float // sign of the inward normal, reversed for holes
}

type fillEdge struct {
	a, b    matrix.Vec2 // ascending Y
	ring    int
	forward bool
	x       matrix.Float // midpoint X in the current band
}

func (e *fillEdge) at(y matrix.Float) matrix.Vec2 {
	if y == e.b[1] {
		return e.b
	}
	t := (y - e.a[1]) / (e.b[1] - e.a[1])
	return matrix.Vec2{matrix.Lerp(e.a[0], e.b[0], t), y}
}

// FillMesh closes and fills simple, non-intersecting contours using even-odd
// parity (either winding can form a hole). Fringe is the local width of the
// coverage transition, typically one display pixel. Use zero for hard edges.
// Discard the emitted triangles if the path exceeds the tessellation budget.
func (p *Path) FillMesh(fringe matrix.Float, emit func(a, b, c PathVertex)) error {
	if p.truncated {
		return errors.New("motion: truncated path")
	}
	if p.Len() < 3 || emit == nil || matrix.IsNaN(fringe) || matrix.IsInf(fringe, 0) {
		return nil
	}
	var local [4]fillRing
	rings := local[:0]
	for pts := range p.contours {
		if pts[0].at == pts[len(pts)-1].at {
			pts = pts[:len(pts)-1]
		}
		if len(pts) >= 3 {
			rings = append(rings, fillRing{points: pts})
		}
	}
	if len(rings) == 0 {
		return nil
	}

	// Keep common shapes on the stack, reusing the same space for both passes.
	var edges [128]fillEdge
	var levels [128]matrix.Float
	var points [128]matrix.Vec2
	inner := points[:0]
	for _, ring := range rings {
		for _, pt := range ring.points {
			inner = append(inner, pt.at)
		}
	}
	if fringe > 0 {
		// Find which side of each contour needs insetting. One contour
		// only needs its winding. A compound path needs nesting parity.
		if len(rings) == 1 {
			a := inner[0]
			var area matrix.Float
			for i := 2; i < len(inner); i++ {
				b, c := inner[i-1].Subtract(a), inner[i].Subtract(a)
				area += b[0]*c[1] - b[1]*c[0]
			}
			if area == 0 {
				return nil
			}
			rings[0].side = 1
			if area < 0 {
				rings[0].side = -1
			}
		} else if err := fillBands(rings, inner, edges[:0], levels[:0], nil); err != nil {
			return err
		}
		offset := 0
		for _, r := range rings {
			r.fringe(inner[offset:offset+len(r.points)], fringe, emit)
			offset += len(r.points)
		}
	}
	return fillBands(rings, inner, edges[:0], levels[:0], emit)
}

func (r fillRing) fringe(inner []matrix.Vec2, fringe matrix.Float, emit pathEmit) {
	pts := r.points
	inset := r.side * fringe / 2
	last := pts[len(pts)-1].at
	prev := pathNormal(last, pts[0].at)
	for j, v := range pts {
		next := pathNormal(v.at, pts[(j+1)%len(pts)].at)
		inner[j] = v.at.Add(pathMiter(prev, next).Scale(inset))
		prev = next
	}
	lastInner := inner[len(pts)-1]
	for j, v := range pts {
		at := inner[j]
		pathQuad(PathVertex{lastInner, 1}, PathVertex{at, 1}, PathVertex{v.at.Scale(2).Subtract(at), 0}, PathVertex{last.Scale(2).Subtract(lastInner), 0}, emit)
		last, lastInner = v.at, at
	}
}

// Sort the edges crossing each horizontal band. Even/odd pairs bound
// trapezoids. With no emitter, record each contour's interior side instead.
func fillBands(rings []fillRing, inner []matrix.Vec2, edges []fillEdge, levels []matrix.Float, emit pathEmit) error {
	offset := 0
	for i, ring := range rings {
		pts := inner[offset : offset+len(ring.points)]
		offset += len(ring.points)
		a := pts[len(pts)-1]
		for _, b := range pts {
			levels = append(levels, b[1])
			if a[1] < b[1] {
				edges = append(edges, fillEdge{a, b, i, true, 0})
			} else if a[1] > b[1] {
				edges = append(edges, fillEdge{b, a, i, false, 0})
			}
			a = b
		}
	}
	slices.Sort(levels)
	levels = slices.Compact(levels)
	slices.SortFunc(edges, func(a, b fillEdge) int { return cmp.Compare(a.a[1], b.a[1]) })
	var local [8]fillEdge
	active := local[:0]
	// A comb-shaped input can otherwise cause quadratic work. Cap both
	// sorting effort and output size independently of coordinate range.
	budget := 4 * pathLimit
	next := 0
	for i := 1; i < len(levels); i++ {
		y0, y1 := levels[i-1], levels[i]
		for next < len(edges) && edges[next].a[1] <= y0 {
			active = append(active, edges[next])
			next++
		}
		live := active[:0]
		for _, e := range active {
			if e.b[1] > y0 {
				e.x = e.at((y0 + y1) / 2)[0]
				live = append(live, e)
			}
		}
		active = live
		budget -= len(active)
		if budget < 0 {
			return errors.New("motion: path fill exceeds tessellation budget")
		}
		slices.SortFunc(active, func(a, b fillEdge) int { return cmp.Compare(a.x, b.x) })
		if emit == nil {
			for j, e := range active {
				if e.forward == (j%2 == 1) {
					rings[e.ring].side = 1
				} else {
					rings[e.ring].side = -1
				}
			}
			continue
		}
		for j := 1; j < len(active); j += 2 {
			l, r := active[j-1], active[j]
			a, b, c, d := l.at(y0), r.at(y0), r.at(y1), l.at(y1)
			if a != b {
				emit(PathVertex{a, 1}, PathVertex{b, 1}, PathVertex{c, 1})
			}
			if c != d {
				emit(PathVertex{c, 1}, PathVertex{d, 1}, PathVertex{a, 1})
			}
		}
	}
	return nil
}
