// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"kaijuengine.com/matrix"
	"math"
	"testing"
)

// Diagnostic only. Clip actual receiver support to the reconstruction grid,
// including triangles without a single covered texel center. Each cell is
// priced only if some exterior area remains. No camera or lighting inputs.
type patchPoint = matrix.Vec2T[float64]
type patch []patchPoint

func (p patch) area() float64 {
	a := 0.
	for i := 2; i < len(p); i++ {
		u, v := p[i-1].Subtract(p[0]), p[i].Subtract(p[0])
		a += u[0]*v[1] - u[1]*v[0]
	}
	return math.Abs(a) * .5
}
func (p patch) clip(c patchPoint, d float64) patch {
	if len(p) == 0 {
		return nil
	}
	var out patch
	a := p[len(p)-1]
	x := a[0]*c[0] + a[1]*c[1] - d
	for _, b := range p {
		y := b[0]*c[0] + b[1]*c[1] - d
		if x*y < 0 {
			out = append(out, a.Add(b.Subtract(a).Scale(x/(x-y))))
		}
		if y >= 0 {
			out = append(out, b)
		}
		a, x = b, y
	}
	return out
}
func cellPatches(t *testing.T, l Layout, e Exterior) map[Cell][]patch {
	pieces := map[Cell][]patch{}
	budget := 1 << 24
	for i, f := range e.Faces {
		id := l.FaceChart[f]
		c := l.Charts[id]
		x0, y0, x1, y1 := c.Width, c.Height, 0, 0
		var input patch
		for _, v := range e.Corners[e.Offsets[i]:e.Offsets[i+1]] {
			var pos patchPoint
			for k := range 2 {
				pos[k] = (v[(c.axis+k+1)%3] - float64(c.Origin[k])) * float64(c.Scale[k])
			}
			x0 = min(x0, int(math.Floor(pos[0])))
			x1 = max(x1, int(math.Ceil(pos[0])))
			y0 = min(y0, int(math.Floor(pos[1])))
			y1 = max(y1, int(math.Ceil(pos[1])))
			input = append(input, pos)
		}
		for y := max(y0, 0); y < min(y1, c.Height-1); y++ {
			row := input.clip(patchPoint{0, 1}, float64(y)).clip(patchPoint{0, -1}, -float64(y+1))
			for x := max(x0, 0); x < min(x1, c.Width-1); x++ {
				budget -= 1 + len(row)
				if budget < 0 {
					t.Fatal("cell projection work cap")
				}
				q := row.clip(patchPoint{1, 0}, float64(x)).clip(patchPoint{-1, 0}, -float64(x+1))
				if q.area() == 0 {
					continue
				}
				for j := range q {
					q[j] = q[j].Subtract(patchPoint{float64(x), float64(y)})
				}
				cell := Cell{id, x + c.X, y + c.Y}
				pieces[cell] = append(pieces[cell], q)
			}
		}
	}
	return pieces
}

// Price each occupied polygon of the arrangement of supporting lines.
// Extending a finite edge can split a connected patch, but cannot join
// disconnected sides. Never use this optimistic count to certify a join.
func checkFootprints(t *testing.T, l Layout, parts []Placement, e Exterior, name string) {
	r, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Boundaries(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	cuts, err := Footprints(l, r.Segments, b)
	if err != nil {
		t.Fatal(err)
	}
	if name == "nocturne" {
		observedFootprints(t, parts, l, cuts)
		finiteDemand(t, parts, l, cuts)
		maskDemand(t, parts, l, cuts)
	}
	byCell := cellPatches(t, l, e)
	finiteGeometry(t, byCell, cuts)
	type endpoint struct {
		id         uint32
		point      patchPoint
		side, axis int
	}
	ends := map[endpoint]bool{}
	original := map[[2]int]bool{}
	regular, strips, complexCells, regions, worst, unresolved, small := 0, 0, 0, 0, 0, 0, 0
	budget := 1 << 26
	for c, ps := range byCell {
		var area float64
		for _, p := range ps {
			area += p.area()
		}
		chords := cuts[c]
		s, isStrip := NewStrip(chords)
		if area < 1e-12 {
			small++
		}
		if len(chords) == 0 && area >= 1-1e-7 || isStrip {
			for k := range 4 {
				original[[2]int{c.X + k%2, c.Y + k/2}] = true
			}
			if !isStrip {
				regular++
				continue
			}
			strips++
			for side := range 2 {
				for k := range 2 {
					v := s.Point(side, matrix.Vec2{matrix.Float(k), 1})
					pt := patchPoint{float64(c.X) + float64(v[0]), float64(c.Y) + float64(v[1])}
					ends[endpoint{c.Chart, pt, side, s.Axis}] = true
				}
			}
			continue
		}
		complexCells++
		if len(chords) > 64 {
			unresolved++
			continue
		}
		// An occupied sign pattern is one convex domain. Count even very
		// small pieces, and account separately for roundoff near a line.
		type region struct {
			p   patch
			key uint64
		}
		var pieces []region
		for _, p := range ps {
			pieces = append(pieces, region{p, 0})
		}
		for j, ch := range chords {
			n := patchPoint{float64(ch.B[1]) - float64(ch.A[1]), float64(ch.A[0]) - float64(ch.B[0])}
			d := n[0]*float64(ch.A[0]) + n[1]*float64(ch.A[1])
			var next []region
			for _, a := range pieces {
				budget -= len(a.p)
				if budget < 0 || len(next) > 16384 {
					t.Fatal("footprint arrangement budget")
				}
				if left := a.p.clip(n, d); left.area() > 0 {
					next = append(next, region{left, a.key})
				}
				if right := a.p.clip(n.Scale(-1), -d); right.area() > 0 {
					next = append(next, region{right, a.key | 1<<j})
				}
			}
			pieces = next
		}
		found := map[uint64]bool{}
		for _, a := range pieces {
			found[a.key] = true
		}
		regions += len(found)
		worst = max(worst, len(found))
	}
	t.Logf("footprints: %d occupied (%d subprecision), %d regular, %d strips, %d grid and %d limiting values, %d complex with %d domains (max %d), %d unresolved. At 3 per domain: %d", len(byCell), small, regular, strips, len(original), len(ends), complexCells, regions, worst, unresolved, len(original)+len(ends)+regions*3)
}
