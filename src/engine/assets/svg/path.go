package svg

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"kaijuengine.com/matrix"
)

// Arc flags are single digits. Parsing them in context allows compact
// sequences such as "A5 5 0 0110 20" with no whitespace after either flag.
type pathScanner struct {
	rest     string
	canComma bool
	err      error
}

func (s *pathScanner) consume(size int) {
	s.rest = strings.TrimLeft(s.rest[size:], " \t\r\n")
}

func (s *pathScanner) separator() {
	if s.canComma && strings.HasPrefix(s.rest, ",") {
		s.consume(1)
	}
	s.canComma = true
}

func (s *pathScanner) value() float64 {
	if s.err != nil {
		return 0
	}
	s.separator()
	token := decimal.FindString(s.rest)
	if token == "" {
		s.err = errors.New("expected SVG coordinate")
		return 0
	}
	n, err := strconv.ParseFloat(token, 64)
	if err != nil {
		s.err = err
		return 0
	}
	s.consume(len(token))
	return n
}

func (s *pathScanner) flag() bool {
	if s.err != nil {
		return false
	}
	s.separator()
	if s.rest == "" || (s.rest[0] != '0' && s.rest[0] != '1') {
		s.err = errors.New("expected 0 or 1 for arc flag")
		return false
	}
	flag := s.rest[0] == '1'
	s.consume(1)
	return flag
}

func (g *geometry) pathData(data string) {
	if data == "" || data == "none" {
		return
	}
	s := pathScanner{rest: data}
	var cmd, previous byte
	var p, control pathPoint
	for s.rest != "" && g.err == nil {
		ch := s.rest[0]
		if ('a' <= ch && ch <= 'z') || ('A' <= ch && ch <= 'Z') {
			cmd = ch
			s.consume(1)
			s.canComma = false
		}
		const lowerCase = 'a' - 'A'
		upper := cmd &^ lowerCase
		if len(g.paths) == 0 && upper != 'M' {
			g.err = errors.New("SVG path must begin with moveto")
			return
		}
		if previous == 'Z' && upper != 'M' && upper != 'Z' {
			g.begin(p)
		}
		var base pathPoint
		if cmd >= 'a' {
			base = p
		}
		point := func() pathPoint { return base.Add(pathPoint{s.value(), s.value()}) }
		switch upper {
		case 'M':
			p = point()
			g.begin(p)
			// Additional pairs after moveto are absolute or relative lines.
			cmd = 'L' | (cmd & lowerCase)
		case 'L':
			p = point()
			g.line(p)
		case 'H':
			p[0] = base[0] + s.value()
			g.line(p)
		case 'V':
			p[1] = base[1] + s.value()
			g.line(p)
		case 'C', 'S':
			first := p
			if upper == 'C' {
				first = point()
			} else if previous == 'C' || previous == 'S' {
				first = p.Scale(2).Subtract(control)
			}
			control = point()
			to := point()
			g.cubic(p, first, control, to, 0)
			p = to
		case 'Q', 'T':
			if upper == 'Q' {
				control = point()
			} else if previous == 'Q' || previous == 'T' {
				control = p.Scale(2).Subtract(control)
			} else {
				control = p
			}
			to := point()
			g.cubic(p, mixThird(control, p), mixThird(control, to), to, 0)
			p = to
		case 'A':
			rx, ry, angle := s.value(), s.value(), s.value()
			large, sweep := s.flag(), s.flag()
			to := point()
			g.endpointArc(p, to, rx, ry, angle, large, sweep)
			p = to
		case 'Z':
			g.closePath()
			p = g.paths[len(g.paths)-1].points[0]
			cmd = 0
		default:
			g.err = fmt.Errorf("unexpected SVG command %q", ch)
			return
		}
		if s.err != nil {
			g.err = fmt.Errorf("path %c: %w", upper, s.err)
		}
		previous = upper
	}
}

// Degree elevation turns quadratic segments into exact cubics.
func mixThird(control, end pathPoint) pathPoint {
	return control.Scale(2).Add(end).Shrink(3)
}

func distanceToChordSquared(v, delta pathPoint) float64 {
	length2 := matrix.Vec2Dot(delta, delta)
	if length2 != 0 {
		t := min(1., max(0., matrix.Vec2Dot(v, delta)/length2))
		v = v.Subtract(delta.Scale(t))
	}
	return matrix.Vec2Dot(v, v)
}

// The curve stays inside its control polygon. Measure to the finite chord
// to retain collinear loops and reversals as well as ordinary curvature.
func (g *geometry) cubic(a, b, c, d pathPoint, depth int) {
	if g.err != nil {
		return
	}
	delta := d.Subtract(a)
	if distanceToChordSquared(b.Subtract(a), delta) <= g.tolerance*g.tolerance &&
		distanceToChordSquared(c.Subtract(a), delta) <= g.tolerance*g.tolerance {
		g.line(d)
		return
	}
	if depth >= 20 {
		g.err = errRasterBudget
		return
	}
	ab, bc, cd := a.Add(b).Scale(.5), b.Add(c).Scale(.5), c.Add(d).Scale(.5)
	l, r := ab.Add(bc).Scale(.5), bc.Add(cd).Scale(.5)
	mid := l.Add(r).Scale(.5)
	g.cubic(a, ab, l, mid, depth+1)
	g.cubic(mid, r, cd, d, depth+1)
}
