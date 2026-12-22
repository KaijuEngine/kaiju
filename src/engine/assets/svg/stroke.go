package svg

import (
	"errors"
	"math"

	"kaijuengine.com/matrix"
)

type strokeStyle struct {
	width, miterLimit float64
	lineCap, lineJoin string
	dash              []float64
	dashOffset        float64
}

func (r *scanConverter) stroke(s subpath, style *strokeStyle) {
	if len(s.points) < 2 || style.width <= 0 {
		return
	}
	if len(style.dash) == 0 {
		r.solidStroke(s, style)
		return
	}
	// Every subpath restarts the pattern, including the initial offset.
	// A long pattern repeated across short subpaths is work as well.
	r.budget.points += int64(len(style.dash))
	if r.budget.points > maxPathPoints {
		r.err = errRasterBudget
		return
	}
	var cycle float64
	for _, n := range style.dash {
		if n < 0 {
			r.err = errors.New("negative SVG dash length")
			return
		}
		cycle += n
	}
	if cycle == 0 {
		r.solidStroke(s, style)
		return
	}
	if len(style.dash)%2 != 0 {
		cycle *= 2
	}
	offset := math.Mod(style.dashOffset, cycle)
	if offset < 0 {
		offset += cycle
	}
	idx := 0
	next := func() float64 {
		idx++
		return style.dash[idx%len(style.dash)]
	}
	remaining := style.dash[0]
	for offset > 0 && offset >= remaining && idx < len(style.dash)*2 {
		offset -= remaining
		remaining = next()
	}
	remaining -= offset
	var dash, first []pathPoint
	for i := 1; i < len(s.points) || s.closed && i == len(s.points); i++ {
		a, b := s.points[i-1], s.points[i%len(s.points)]
		delta := b.Subtract(a)
		length := delta.Length()
		for d := 0.; d < length; {
			r.budget.points++
			if r.budget.points > maxPathPoints || remaining > 0 && d+remaining == d {
				r.err = errRasterBudget
				return
			}
			end := min(length, d+remaining)
			if idx%2 == 0 {
				if len(dash) == 0 {
					dash = append(dash, a.Add(delta.Scale(d/length)))
				}
				dash = append(dash, a.Add(delta.Scale(end/length)))
			}
			if d+remaining <= length {
				if len(dash) > 0 {
					if s.closed && dash[0] == s.points[0] && first == nil {
						first = dash
					} else {
						r.solidStroke(subpath{points: dash}, style)
						if r.err != nil {
							return
						}
					}
					dash = nil
				}
				remaining = next()
			} else {
				remaining -= length - d
			}
			d = end
		}
	}
	if len(first) > 0 {
		if len(dash) > 0 {
			dash = append(dash, first[1:]...)
		} else {
			dash = first
		}
	}
	if len(dash) > 1 {
		r.solidStroke(subpath{dash, s.closed && dash[0] == dash[len(dash)-1]}, style)
	}
}

func (r *scanConverter) solidStroke(s subpath, style *strokeStyle) {
	radius := style.width / 2
	var first, prev pathPoint
	started := false
	for i := 1; i < len(s.points) || s.closed && i == len(s.points); i++ {
		a, b := s.points[i-1], s.points[i%len(s.points)]
		d := b.Subtract(a)
		length := d.Length()
		if length <= radius*1e-13 {
			continue
		}
		dir := d.Shrink(length)
		n := pathPoint{-dir.Y() * radius, dir.X() * radius}
		if started {
			r.join(a, prev, n, style)
		} else {
			first = n
			started = true
		}
		r.polygon(a.Add(n), a.Subtract(n), b.Subtract(n), b.Add(n))
		if r.err != nil {
			return
		}
		prev = n
	}
	a, b := s.points[0], s.points[len(s.points)-1]
	if !started {
		switch style.lineCap {
		case "round":
			r.disk(a, radius)
		case "square":
			r.polygon(a.Add(pathPoint{-radius, -radius}), a.Add(pathPoint{radius, -radius}), a.Add(pathPoint{radius, radius}), a.Add(pathPoint{-radius, radius}))
		}
	} else if s.closed {
		r.join(a, prev, first, style)
	} else {
		switch style.lineCap {
		case "round":
			r.disk(a, radius)
			r.disk(b, radius)
		case "square":
			r.squareCap(a, first.Negative())
			r.squareCap(b, prev)
		}
	}
}

func (r *scanConverter) disk(p pathPoint, radius float64) {
	g := geometry{budget: r.budget, tolerance: r.tolerance}
	g.ellipse(p, radius, radius)
	if g.err != nil {
		r.err = g.err
		return
	}
	r.polygon(g.paths[0].points...)
}

func (r *scanConverter) squareCap(p, n pathPoint) {
	d := pathPoint{n.Y(), -n.X()}
	a, b := p.Add(n), p.Subtract(n)
	r.polygon(a, b, b.Add(d), a.Add(d))
}

// Join only the outer corner. Orient every piece consistently so overlapping
// curves and wide strokes form a union under the nonzero winding rule.
func (r *scanConverter) join(p, a, b pathPoint, style *strokeStyle) {
	cross := a[0]*b[1] - a[1]*b[0]
	if cross > 0 {
		a, b = a.Negative(), b.Negative()
	} else if cross < 0 {
		a, b = b, a
	} else {
		if style.lineJoin == "round" && matrix.Vec2Dot(a, b) < 0 {
			r.disk(p, style.width/2)
		}
		return
	}
	start, end := p.Add(a), p.Add(b)
	switch style.lineJoin {
	case "round":
		g := geometry{budget: r.budget, tolerance: r.tolerance}
		g.begin(p)
		g.line(start)
		g.arc(p, style.width/2, style.width/2, 0, math.Atan2(a[1], a[0]), math.Atan2(math.Abs(cross), matrix.Vec2Dot(a, b)))
		if g.err != nil {
			r.err = g.err
			return
		}
		r.polygon(g.paths[0].points...)
		return
	case "", "miter":
		sum := a.Add(b)
		l2 := matrix.Vec2Dot(sum, sum)
		// Ratio squared = 1 / cos²(turn/2).
		if l2 > 0 && l2*style.miterLimit*style.miterLimit >= style.width*style.width {
			tip := p.Add(sum.Scale(style.width * style.width / (2 * l2)))
			r.polygon(p, start, tip, end)
			return
		}
	}
	r.polygon(p, start, end)
}
