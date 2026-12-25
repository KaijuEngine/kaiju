// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
)

// The sweep starts at one end of a diameter. Each station gives the lower
// and upper intersections in the orthonormal frame of that diameter. Between
// successive stations both boundaries are linear.
type ruledStation struct{ x, lo, hi float64 }

type ruledGrid struct {
	width, height int
	origin, axis  cacheUV
	center        cacheUV
	stations      []ruledStation
}

func (g ruledGrid) transverse() cacheUV { return cacheUV{-g.axis[1], g.axis[0]} }

// Use the same UV units as the contact tree (one unit = 25 cm).
func newRuledGrid(p cachePoly) (ruledGrid, error) {
	var g ruledGrid
	if p.n < 3 || p.n > len(p.points) {
		return g, errors.New("charts: invalid ruled polygon")
	}
	points := p.points[:p.n]
	var longest, area float64
	for i, q := range points {
		if !(math.Abs(q[0]) <= 2e7 && math.Abs(q[1]) <= 2e7) {
			return g, errors.New("charts: invalid ruled coordinate")
		}
		g.center = g.center.Add(q)
		for _, a := range points[:i] {
			d := q.Subtract(a)
			if m := matrix.Vec2Dot(d, d); m > longest {
				longest = m
				g.origin, g.axis = a, d
			}
		}
	}
	length := math.Sqrt(longest)
	// Check every supporting edge, including non-adjacent vertices. Do
	// not fill a concavity of an invalid contact polygon.
	eps := 1e-12 * max(1, length)
	a := points[p.n-1]
	for _, b := range points {
		e := b.Subtract(a)
		d := points[0].Subtract(a)
		area += e[0]*d[1] - e[1]*d[0]
		for _, q := range points {
			v := q.Subtract(a)
			if e[0]*v[1]-e[1]*v[0] < -eps*(math.Abs(e[0])+math.Abs(e[1])) {
				return ruledGrid{}, errors.New("charts: nonconvex ruled polygon")
			}
		}
		a = b
	}
	if !(area > 0 && length > 0) {
		return ruledGrid{}, errors.New("charts: empty ruled polygon")
	}
	g.axis = g.axis.Scale(1 / length)
	g.center = g.center.Scale(1 / float64(p.n))
	g.width, g.height = 1, 1
	if length <= .4 {
		return g, nil
	} // at most 10 cm across
	g.width = 1 + int(math.Ceil(length))
	var cuts [len(p.points)]float64
	for i, q := range points {
		d := q.Subtract(g.origin)
		x := max(0, min(length, matrix.Vec2Dot(d, g.axis)))
		cuts[i] = x
		points[i] = cacheUV{x, matrix.Vec2Dot(d, g.transverse())}
	}
	slices.Sort(cuts[:p.n])
	g.stations = make([]ruledStation, 1, p.n)
	var breadth float64
	for _, x := range cuts[:p.n] {
		if x <= g.stations[len(g.stations)-1].x+eps || x >= length-eps {
			continue
		}
		// The diameter itself is inside this convex polygon.
		s := ruledStation{x: x}
		a := points[p.n-1]
		for _, b := range points {
			if x >= min(a[0], b[0]) && x <= max(a[0], b[0]) && a[0] != b[0] {
				t := (x - a[0]) / (b[0] - a[0])
				y := a[1] + t*(b[1]-a[1])
				s.lo, s.hi = min(s.lo, y), max(s.hi, y)
			}
			a = b
		}
		breadth = max(breadth, s.hi-s.lo)
		g.stations = append(g.stations, s)
	}
	g.stations = append(g.stations, ruledStation{x: length})
	if breadth <= .5 {
		// Thin strips use the diameter chord. No boundary records
		// are needed by the shader in this case.
		g.stations = g.stations[:2]
		g.stations[1] = ruledStation{x: length}
		return g, nil
	}
	g.height = 1 + int(math.Ceil(breadth))
	// A collinear vertex does not introduce a change on either side.
	dst := g.stations[:1]
	for i := 1; i < len(g.stations)-1; i++ {
		a, b, c := dst[len(dst)-1], g.stations[i], g.stations[i+1]
		t := (b.x - a.x) / (c.x - a.x)
		if math.Abs(b.lo-(a.lo+t*(c.lo-a.lo))) > eps || math.Abs(b.hi-(a.hi+t*(c.hi-a.hi))) > eps {
			dst = append(dst, b)
		}
	}
	g.stations = append(dst, ruledStation{x: length})
	return g, nil
}

func (g ruledGrid) extent(x float64) (float64, float64) {
	a := g.stations[0]
	for _, b := range g.stations[1:] {
		if x <= b.x {
			t := (x - a.x) / (b.x - a.x)
			return a.lo + t*(b.lo-a.lo), a.hi + t*(b.hi-a.hi)
		}
		a = b
	}
	return 0, 0
}

func (g ruledGrid) mapPoint(q cacheUV) cacheUV {
	if g.width == 1 {
		return cacheUV{}
	}
	length := g.stations[len(g.stations)-1].x
	d := q.Subtract(g.origin)
	x := max(0, min(length, matrix.Vec2Dot(d, g.axis)))
	uv := cacheUV{x / length * float64(g.width-1), 0}
	if g.height > 1 {
		lo, hi := g.extent(x)
		if hi > lo {
			y := matrix.Vec2Dot(d, g.transverse())
			uv[1] = max(0, min(1, (y-lo)/(hi-lo))) * float64(g.height-1)
		}
	}
	return uv
}

func (g ruledGrid) sample(x, y int) cacheUV {
	if g.width == 1 {
		return g.center
	}
	u := float64(x) / float64(g.width-1) * g.stations[len(g.stations)-1].x
	q := g.origin.Add(g.axis.Scale(u))
	if g.height > 1 {
		lo, hi := g.extent(u)
		q = q.Add(g.transverse().Scale(lo + (hi-lo)*float64(y)/float64(g.height-1)))
	}
	// Convex interpolation with a strict interior point keeps every tip
	// and edge tap in this piece. Recheck ownership after FP32 conversion.
	return q.Add(g.center.Subtract(q).Scale(.001))
}
