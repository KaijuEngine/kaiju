// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
)

// Cell identifies the lower left texel center of a 2x2 filter footprint.
// Integral offsets are atlas indices. The chart owns all four taps.
type Cell struct {
	Chart uint32
	X, Y  int
}

// Cut is a segment in local cell coordinates [0,1]^2. An outer chart
// boundary coincident with the clamp limit cannot cross the footprint.
type Cut struct{ A, B matrix.Vec2 }

func clipCell(a, b matrix.Vec2, x, y int) (Cut, bool) {
	lo, hi := 0., 1.
	var origin, delta [2]float64
	for k, v := range [2]int{x, y} {
		origin[k] = float64(a[k]) - float64(v) - .5
		delta[k] = float64(b[k]) - float64(a[k])
		if delta[k] == 0 {
			if origin[k] < 0 || origin[k] > 1 {
				return Cut{}, false
			}
			continue
		}
		u, v := -origin[k]/delta[k], (1-origin[k])/delta[k]
		lo = max(lo, min(u, v))
		hi = min(hi, max(u, v))
	}
	if lo >= hi {
		return Cut{}, false
	}
	var c Cut
	for k := range 2 {
		component := func(t float64) matrix.Float {
			// Preserve exact clipping planes. Reconstructing an endpoint
			// by division then multiplication can miss zero by one ulp.
			if delta[k] != 0 {
				if t == -origin[k]/delta[k] {
					return 0
				}
				if t == (1-origin[k])/delta[k] {
					return 1
				}
			}
			return matrix.Float(max(0., min(1., origin[k]+t*delta[k])))
		}
		c.A[k], c.B[k] = component(lo), component(hi)
	}
	return c, true
}

// Footprints bins physical contacts and chart boundary segments. This is a
// conservative candidate list, not a decision about visibility or occupancy.
// Include both neighbors of a cut along a shared row of texel centers.
func Footprints(layout Layout, lists ...[]Contact) (map[Cell][]Cut, error) {
	const maxEntries = 1 << 19
	budget := 1 << 23
	entries := 0
	cells := make(map[Cell][]Cut)
	for _, contacts := range lists {
		if len(contacts) > maxEntries {
			return nil, errors.New("charts: excess contact records")
		}
		for _, s := range contacts {
			if int64(s.Chart) >= int64(len(layout.Charts)) {
				return nil, errors.New("charts: missing contact chart")
			}
			c := layout.Charts[s.Chart]
			if !c.fits(maxPackAxis, maxPackAxis, 0) {
				return nil, errors.New("charts: invalid contact bounds")
			}
			a, b := c.Bounds()
			var start, end [2]int
			outer := false
			for j := range 2 {
				u, v := min(s.A[j], s.B[j]), max(s.A[j], s.B[j])
				if !(u >= a[j]-.002 && v <= b[j]+.002) {
					return nil, errors.New("charts: invalid cut")
				}
				if u == v && (u == a[j] || u == b[j]) {
					outer = true
				}
				start[j] = max(int(a[j]), int(math.Ceil(float64(u)-1.5)))
				end[j] = min(int(b[j])-1, int(math.Floor(float64(v)-.5)))
			}
			if s.A == s.B {
				return nil, errors.New("charts: unresolved point contact")
			}
			if outer {
				continue
			}
			budget -= (end[0] - start[0] + 1) * (end[1] - start[1] + 1)
			if budget < 0 {
				return nil, errors.New("charts: footprint visit cap exceeded")
			}
			for y := start[1]; y <= end[1]; y++ {
				for x := start[0]; x <= end[0]; x++ {
					piece, ok := clipCell(s.A, s.B, x, y)
					if !ok {
						continue
					}
					if piece.A == piece.B {
						return nil, errors.New("charts: insufficient cell precision")
					}
					entries++
					if entries > maxEntries {
						return nil, errors.New("charts: footprint record cap exceeded")
					}
					key := Cell{s.Chart, x, y}
					cells[key] = append(cells[key], piece)
				}
			}
		}
	}
	return cells, nil
}

// Band separates the two exterior regions of a cell. The intervening
// strip, if any, has no certified sample. Reject ties and unsupported gaps.
type Band struct {
	Normal    matrix.Vec2
	Low, High matrix.Float
}

// Support identifies the corners that are reachable within one half-plane.
// Callers still have to establish actual surface coverage and lit tap validity.
// Index bits are x + 2*y. Three usable corners do not form a rectangle.
func (b Band) Support() [2]uint8 {
	var sides [2]uint8
	for i := range 4 {
		if s, ok := b.Side(matrix.Vec2{matrix.Float(i & 1), matrix.Float(i >> 1)}); ok {
			sides[s] |= 1 << i
		}
	}
	return sides
}

// Redirect drops taps on the far side without changing atlas resolution.
// A single surviving row or column allows one linear lookup. Fail closed
// when the point is unresolved or any required tap has missing support.
func (b Band) Redirect(p matrix.Vec2, support [2]uint8, valid uint8) (matrix.Vec2, bool) {
	s, ok := b.Side(p)
	if !ok {
		return matrix.Vec2{}, false
	}
	mask := support[s]
	if valid&mask != mask {
		return matrix.Vec2{}, false
	}
	switch mask {
	case 1, 2, 4, 8:
		x, y := matrix.Float(0), matrix.Float(0)
		if mask&10 != 0 {
			x = 1
		}
		if mask&12 != 0 {
			y = 1
		}
		return matrix.Vec2{x, y}, true
	case 3:
		return matrix.Vec2{p[0], 0}, true
	case 12:
		return matrix.Vec2{p[0], 1}, true
	case 5:
		return matrix.Vec2{0, p[1]}, true
	case 10:
		return matrix.Vec2{1, p[1]}, true
	default:
		return matrix.Vec2{}, false
	}
}

func (b Band) Side(p matrix.Vec2) (int, bool) {
	if !(p[0] >= 0 && p[0] <= 1 && p[1] >= 0 && p[1] <= 1) {
		return 0, false
	}
	d := b.Normal[0]*p[0] + b.Normal[1]*p[1]
	if d < b.Low {
		return 0, true
	}
	if d > b.High {
		return 1, true
	}
	return 0, false
}

// Separate recognizes one or two parallel full chords. Reject corners,
// finite endpoints and interrupted lines. Compare exact FP32 endpoints
// so a positive opening cannot disappear into a welding tolerance.
func Separate(pieces []Cut) (Band, bool) {
	if len(pieces) == 0 || len(pieces) > 64 {
		return Band{}, false
	}
	delta := pieces[0].B.Subtract(pieces[0].A)
	axis := 0
	if matrix.Abs(delta[1]) > matrix.Abs(delta[0]) {
		axis = 1
	}
	if delta[axis] == 0 {
		return Band{}, false
	}
	var normal matrix.Vec2
	normal[axis] = -delta[1-axis] / delta[axis]
	normal[1-axis] = 1
	type interval struct{ lo, hi, offset matrix.Float }
	var storage [64]interval
	spans := storage[:len(pieces)]
	for i, p := range pieces {
		offset := func(v matrix.Vec2) matrix.Float { return normal[0]*v[0] + normal[1]*v[1] }
		r := interval{min(p.A[axis], p.B[axis]), max(p.A[axis], p.B[axis]), offset(p.A)}
		if !(r.lo >= 0 && r.lo < r.hi && r.hi <= 1 && r.offset == offset(p.B)) {
			return Band{}, false
		}
		spans[i] = r
	}
	// Require a complete chord, even when it intersects two adjacent sides.
	slices.SortFunc(spans, func(a, b interval) int {
		if a.offset < b.offset || a.offset == b.offset && a.lo < b.lo {
			return -1
		}
		if a.offset > b.offset || a.offset == b.offset && a.lo > b.lo {
			return 1
		}
		return 0
	})
	band := Band{normal, spans[0].offset, spans[len(spans)-1].offset}
	for len(spans) > 0 {
		r := spans[0]
		if r.offset != band.Low && r.offset != band.High {
			return Band{}, false
		}
		spans = spans[1:]
		for len(spans) > 0 && spans[0].offset == r.offset {
			if spans[0].lo > r.hi {
				return Band{}, false
			}
			r.hi = max(r.hi, spans[0].hi)
			spans = spans[1:]
		}
		edge := func(u matrix.Float) bool {
			v := r.offset - normal[axis]*u
			return v >= 0 && v <= 1 && (u == 0 || u == 1 || v == 0 || v == 1)
		}
		if !edge(r.lo) || !edge(r.hi) {
			return Band{}, false
		}
	}
	return band, true
}
