package motion

import (
	"slices"
	"sort"

	"kaijuengine.com/matrix"
)

const (
	pathTolerance = 0.125 // logical units
	pathLimit     = 65536
)

// Path stores flattened contours. Drawing, trimming and sampling share the
// same segments, so a marker and a stroke reveal agree even on tight curves.
// The zero value is ready for use. Finish construction before sharing a path.
type Path struct {
	points             []pathPoint
	start              int
	truncated          bool
	trimmed            bool
	trimStart, trimEnd matrix.Float
}

type pathPoint struct {
	at          matrix.Vec2
	distance    matrix.Float
	move, close bool
}

// NewPath reserves room for the expected number of flattened vertices.
// The capacity hint never changes the path's vertex limit.
func NewPath(capacity int) *Path {
	return &Path{points: make([]pathPoint, 0, min(pathLimit, max(0, capacity)))}
}

// Len counts flattened vertices, including moves and closing endpoints.
func (p *Path) Len() int { return len(p.points) }

// Truncated reports whether construction exceeded the 65,536 vertex limit.
func (p *Path) Truncated() bool { return p.truncated }

// Length excludes jumps between contours.
func (p *Path) Length() matrix.Float {
	if p.Len() == 0 {
		return 0
	}
	return p.points[p.Len()-1].distance
}

// Bounds returns the componentwise extrema of the flattened path.
func (p *Path) Bounds() (lo, hi matrix.Vec2) {
	if p.Len() > 0 {
		lo, hi = p.points[0].at, p.points[0].at
		for _, v := range p.points[1:] {
			lo, hi = matrix.Vec2Min(lo, v.at), matrix.Vec2Max(hi, v.at)
		}
	}
	return
}

func validPathPoint(v matrix.Vec2) bool {
	return !v.IsNaN() && !v.IsInf(0)
}

func (p *Path) appendPoint(pt pathPoint) {
	if p.Len() == pathLimit {
		p.truncated = true
		return
	}
	if pt.move {
		p.start = p.Len()
	}
	p.points = append(p.points, pt)
}

// MoveTo starts a disconnected contour.
func (p *Path) MoveTo(x, y matrix.Float) *Path {
	at := matrix.Vec2{x, y}
	if validPathPoint(at) {
		p.appendPoint(pathPoint{at: at, distance: p.Length(), move: true})
	}
	return p
}

// LineTo draws from the current point, or starts the path if empty.
func (p *Path) LineTo(x, y matrix.Float) *Path {
	if p.Len() == 0 {
		return p.MoveTo(x, y)
	}
	prev := p.points[p.Len()-1]
	at := matrix.Vec2{x, y}
	dist := prev.distance + at.Distance(prev.at)
	if dist > prev.distance && !matrix.IsInf(dist, 0) {
		if prev.close {
			p.MoveTo(prev.at.XY())
		}
		p.appendPoint(pathPoint{at: at, distance: dist})
	}
	return p
}

// Close connects the current contour back to its first point.
func (p *Path) Close() *Path {
	if p.Len() > p.start+1 && !p.points[p.Len()-1].close {
		at := p.points[p.start].at
		p.LineTo(at.XY())
		last := &p.points[p.Len()-1]
		last.close = last.at == at
	}
	return p
}

// QuadTo adds a quadratic Bézier with one control point.
func (p *Path) QuadTo(cx, cy, x, y matrix.Float) *Path {
	if p.Len() == 0 {
		p.MoveTo(cx, cy)
	}
	if p.Len() > 0 {
		a, b, c := p.points[p.Len()-1].at, matrix.Vec2{cx, cy}, matrix.Vec2{x, y}
		p.cubic(a, matrix.Vec2Lerp(a, b, 2.0/3), matrix.Vec2Lerp(c, b, 2.0/3), c, 0)
	}
	return p
}

// CubicTo adds a cubic Bézier with two control points.
func (p *Path) CubicTo(x1, y1, x2, y2, x, y matrix.Float) *Path {
	if p.Len() == 0 {
		p.MoveTo(x1, y1)
	}
	if p.Len() > 0 {
		p.cubic(p.points[p.Len()-1].at, matrix.Vec2{x1, y1}, matrix.Vec2{x2, y2}, matrix.Vec2{x, y}, 0)
	}
	return p
}

func (p *Path) cubic(a, b, c, d matrix.Vec2, depth int) {
	if p.truncated || !validPathPoint(b) || !validPathPoint(c) || !validPathPoint(d) {
		return
	}
	// Test distance to the finite chord, so collinear overshoots still split.
	chord := d.Subtract(a)
	denom := matrix.Vec2Dot(chord, chord)
	flat := func(v matrix.Vec2) bool {
		delta := v.Subtract(a)
		if denom > 0 {
			t := matrix.Clamp(matrix.Vec2Dot(delta, chord)/denom, 0, 1)
			delta = delta.Subtract(chord.Scale(t))
		}
		return matrix.Vec2Dot(delta, delta) <= pathTolerance*pathTolerance
	}
	if depth == 12 || (flat(b) && flat(c)) {
		p.LineTo(d.XY())
		return
	}
	ab, bc, cd := a.Add(b).Scale(.5), b.Add(c).Scale(.5), c.Add(d).Scale(.5)
	left, right := ab.Add(bc).Scale(.5), bc.Add(cd).Scale(.5)
	mid := left.Add(right).Scale(.5)
	p.cubic(a, ab, left, mid, depth+1)
	p.cubic(mid, right, cd, d, depth+1)
}

func (p *Path) sample(t matrix.Float) (point, tangent matrix.Vec2) {
	if p.Len() == 0 {
		return
	}
	if p.Length() == 0 || matrix.IsNaN(t) {
		return p.points[0].at, tangent
	}
	d := matrix.Clamp(t, 0, 1) * p.Length()
	i := sort.Search(p.Len(), func(i int) bool {
		return p.points[i].distance >= d && p.points[i].distance > 0
	})
	a, b := p.points[i-1], p.points[i]
	return matrix.Vec2Lerp(a.at, b.at, (d-a.distance)/(b.distance-a.distance)), b.at.Subtract(a.at).Normal()
}

// PointAt samples a fraction of total arc length, clamped to [0,1].
func (p *Path) PointAt(t matrix.Float) matrix.Vec2 {
	at, _ := p.sample(t)
	return at
}

// TangentAt returns the unit direction at a length fraction, or zero for
// a path without segments. At corners it returns the incoming direction.
func (p *Path) TangentAt(t matrix.Float) matrix.Vec2 {
	_, dir := p.sample(t)
	return dir
}

// Retain the composed interval for inspection when a reveal animates
// a path that already has an authored trim.
func (p *Path) trimRange() (matrix.Float, matrix.Float) {
	if p.trimmed {
		return p.trimStart, p.trimEnd
	}
	return 0, 1
}

// Trim returns an independent path between two length fractions. An empty
// or backwards interval draws nothing. Whole contours retain their closure.
func (p *Path) Trim(from, to matrix.Float) *Path {
	out := p.trim(from, to)
	lo, hi := p.trimRange()
	out.trimmed = true
	out.trimStart = lo + (hi-lo)*matrix.Clamp(from, 0, 1)
	out.trimEnd = lo + (hi-lo)*matrix.Clamp(to, 0, 1)
	return out
}

func (p *Path) trim(from, to matrix.Float) *Path {
	start, end := max(0, from)*p.Length(), min(1, to)*p.Length()
	if !(end > start) {
		return &Path{}
	}
	if start == 0 && end == p.Length() {
		return &Path{points: slices.Clone(p.points), start: p.start, truncated: p.truncated}
	}
	first := sort.Search(p.Len(), func(i int) bool { return p.points[i].distance > start })
	last := sort.Search(p.Len(), func(i int) bool { return p.points[i].distance >= end })
	out := NewPath(last - first + 2)
	var contourStart matrix.Float
	for i, b := range p.points {
		if b.move {
			contourStart = b.distance
			continue
		}
		if b.distance <= start {
			continue
		}
		a := p.points[i-1]
		if out.Len() == 0 || a.move {
			at := a.at
			if start > a.distance {
				at = matrix.Vec2Lerp(a.at, b.at, (start-a.distance)/(b.distance-a.distance))
			}
			out.MoveTo(at.XY())
		}
		if b.distance > end {
			out.LineTo(matrix.Vec2Lerp(a.at, b.at, (end-a.distance)/(b.distance-a.distance)).XY())
			break
		}
		out.LineTo(b.at.XY())
		if b.close && start <= contourStart {
			out.Close()
		}
		if b.distance == end {
			break
		}
	}
	return out
}

// RectPath creates a closed rectangle with an optional corner radius.
func RectPath(x, y, w, h, r matrix.Float) *Path {
	p := &Path{}
	if !(w > 0 && h > 0) {
		return p
	}
	r = min(r, w/2, h/2)
	if !(r > 0) {
		return p.MoveTo(x, y).LineTo(x+w, y).LineTo(x+w, y+h).LineTo(x, y+h).Close()
	}
	p.arc(x+w-r, y+r, r, r, -90, 90)
	p.arc(x+w-r, y+h-r, r, r, 0, 90)
	p.arc(x+r, y+h-r, r, r, 90, 90)
	p.arc(x+r, y+r, r, r, 180, 90)
	return p.Close()
}

// EllipsePath creates a closed ellipse given its center and radii.
func EllipsePath(cx, cy, rx, ry matrix.Float) *Path {
	p := &Path{}
	p.arc(cx, cy, rx, ry, 0, 360)
	return p.Close()
}

// ArcPath sweeps clockwise on screen in degrees from positive X. Negative
// sweeps reverse direction. A full turn creates a closed circle.
func ArcPath(cx, cy, r, start, sweep matrix.Float) *Path {
	p := &Path{}
	sweep = matrix.Clamp(sweep, -360, 360)
	p.arc(cx, cy, r, r, start, sweep)
	if matrix.Abs(sweep) == 360 {
		p.Close()
	}
	return p
}

func arcSegments(r, radians matrix.Float) int {
	// The sagitta of each chord bounds the deviation from the true arc.
	angle := 2 * matrix.Acos(max(0, 1-pathTolerance/r))
	return int(matrix.Clamp(matrix.Ceil(matrix.Abs(radians)/angle), 1, 1024))
}

func (p *Path) arc(cx, cy, rx, ry, start, sweep matrix.Float) {
	if !(rx > 0 && ry > 0 && matrix.Abs(sweep) > 0) || matrix.IsInf(max(rx, ry), 0) {
		return
	}
	n := arcSegments(max(rx, ry), matrix.Deg2Rad(sweep))
	if matrix.Abs(sweep) == 360 {
		n = (n + 3) / 4 * 4 // include all four extrema
	}
	for i := 0; i <= n; i++ {
		if i == n && matrix.Abs(sweep) == 360 {
			break // Close uses the exact first vertex
		}
		angle := matrix.Deg2Rad(start + sweep*matrix.Float(i)/matrix.Float(n))
		p.LineTo(cx+rx*matrix.Cos(angle), cy+ry*matrix.Sin(angle))
	}
}
