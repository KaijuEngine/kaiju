// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import "kaijuengine.com/matrix"

// A Strip maps a filter footprint crossed by a complete chord to two
// trapezoids. Each side needs its original outer row and two independent
// limiting values at the contact. Tangential interpolation is unchanged.
// The mapping is valid only after geometry confirms both receiving regions.
// A second chord does not prove that the space between chords is solid.
type Strip struct {
	Axis int            // local coordinate along the two outer rows
	Edge [2]matrix.Vec2 // inward extent at each end, measured from each outer row
}

// NewStrip requires the contacts to span opposite edges. Partial cuts,
// corner triangles and intersecting chords need another representation.
func NewStrip(pieces []Cut) (Strip, bool) {
	b, ok := Separate(pieces)
	if !ok {
		return Strip{}, false
	}
	k := 0
	if b.Normal[1] != 1 {
		k = 1
	}
	s := Strip{Axis: k}
	for x := range 2 {
		v := matrix.Float(x) * b.Normal[k]
		s.Edge[0][x] = b.Low - v
		s.Edge[1][x] = 1 - (b.High - v)
		if !(s.Edge[0][x] >= 0 && s.Edge[1][x] >= 0 && s.Edge[0][x]+s.Edge[1][x] <= 1) {
			return Strip{}, false
		}
	}
	if s.Edge[0] == (matrix.Vec2{}) || s.Edge[1] == (matrix.Vec2{}) {
		return Strip{}, false
	}
	return s, true
}

// Point maps local interpolation coordinates back onto the support. A
// solver must offset a limiting query into the specified side before tracing.
func (s Strip) Point(side int, uv matrix.Vec2) matrix.Vec2 {
	p := matrix.Vec2{}
	x := uv[0]
	p[s.Axis] = x
	y := uv[1] * ((1-x)*s.Edge[side][0] + x*s.Edge[side][1])
	if side == 1 {
		y = 1 - y
	}
	p[1-s.Axis] = y
	return p
}

// Locate performs a fixed amount of arithmetic, with no candidate search.
// Exclude points on the cut, including ties within interpolation roundoff.
func (s Strip) Locate(p matrix.Vec2) (side int, uv matrix.Vec2, ok bool) {
	x, y := p[s.Axis], p[1-s.Axis]
	if !(x >= 0 && x <= 1 && y >= 0 && y <= 1) {
		return
	}
	limit := (1-x)*s.Edge[0][0] + x*s.Edge[0][1]
	const eps = 2e-7
	if y >= limit-eps {
		side = 1
		y = 1 - y
		limit = (1-x)*s.Edge[1][0] + x*s.Edge[1][1]
		if y >= limit-eps {
			return
		}
	}
	return side, matrix.Vec2{x, y / limit}, true
}
