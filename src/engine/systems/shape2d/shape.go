// Package shape2d defines local geometry shared by Stage, gameplay queries
// and optional physics. All coordinates are in local units with positive Y up.
package shape2d

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/matrix"
)

type Shape struct {
	Kind   string        `json:"kind"`
	Center matrix.Vec2   `json:"center"`
	Size   matrix.Vec2   `json:"size,omitempty"`
	Radius matrix.Float  `json:"radius,omitempty"`
	Height matrix.Float  `json:"height,omitempty"`
	Points []matrix.Vec2 `json:"points,omitempty"`
}

const MaxPoints = 2048

func finite(x matrix.Float) bool          { return !matrix.IsNaN(x) && !matrix.IsInf(x, 0) }
func valid(p matrix.Vec2) bool            { return finite(p[0]) && finite(p[1]) }
func cross(a, b matrix.Vec2) matrix.Float { return a[0]*b[1] - a[1]*b[0] }
func dot(a, b matrix.Vec2) matrix.Float   { return a[0]*b[0] + a[1]*b[1] }
func area(points []matrix.Vec2) matrix.Float {
	var sum matrix.Float
	for i := 2; i < len(points); i++ {
		sum += cross(points[i-1].Subtract(points[0]), points[i].Subtract(points[0]))
	}
	return sum / 2
}
func nearest(p, a, b matrix.Vec2) matrix.Vec2 {
	ab := b.Subtract(a)
	if ab == (matrix.Vec2{}) {
		return a
	}
	return a.Add(ab.Scale(max(0, min(1, dot(p.Subtract(a), ab)/dot(ab, ab)))))
}

func (s Shape) Closed() bool { return s.Kind != "edge" && s.Kind != "chain" }

func (s Shape) Validate() error {
	if !valid(s.Center) || !valid(s.Size) || !finite(s.Radius) || !finite(s.Height) {
		return errors.New("shape dimensions and center must be finite")
	}
	n := len(s.Points)
	if n > MaxPoints {
		return fmt.Errorf("shape has more than %d points", MaxPoints)
	}
	switch s.Kind {
	case "rectangle":
		if s.Size[0] <= 0 || s.Size[1] <= 0 {
			return errors.New("rectangle needs positive width and height")
		}
	case "circle", "capsule":
		if s.Radius <= 0 {
			return errors.New("radius must be positive")
		}
		if s.Kind == "capsule" && s.Height < 2*s.Radius {
			return errors.New("capsule height must include both end caps")
		}
	case "polygon", "edge", "chain":
		if s.Kind == "edge" && n != 2 || s.Kind == "chain" && n < 2 || s.Kind == "polygon" && n < 3 {
			return errors.New("an edge needs two points, a chain at least two and a polygon at least three")
		}
		return s.validatePath()
	default:
		return fmt.Errorf("unknown 2D shape %q", s.Kind)
	}
	return nil
}

func (s Shape) validatePath() error {
	points := s.Points
	n := len(points)
	edges := n
	if !s.Closed() {
		edges--
	}
	for i, p := range points {
		if !valid(p) || !valid(s.Center.Add(p)) {
			return fmt.Errorf("shape point %d must be finite", i+1)
		}
		if i < edges && p == points[(i+1)%n] {
			return fmt.Errorf("zero-length edge at point %d", i+1)
		}
		if s.Closed() || i > 0 && i < edges {
			a, b := points[(i+n-1)%n].Subtract(p), points[(i+1)%n].Subtract(p)
			if cross(a, b) == 0 && dot(a, b) > 0 {
				return fmt.Errorf("overlapping edges at point %d", i+1)
			}
		}
	}
	for i := 0; i < edges; i++ {
		for j := i + 2; j < edges; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			if _, ok := segmentHit(points[i], points[(i+1)%n], points[j], points[(j+1)%n]); ok {
				return fmt.Errorf("shape edges %d and %d intersect", i+1, j+1)
			}
		}
	}
	if s.Closed() {
		if a := area(points); a == 0 || !finite(a) {
			return errors.New("polygon needs a finite nonzero area")
		}
	}
	return nil
}

// Outline returns an independent, counterclockwise contour without a
// duplicate endpoint. Edges and chains retain their authored direction.
func (s Shape) Outline(segments int) []matrix.Vec2 {
	var points []matrix.Vec2
	switch s.Kind {
	case "rectangle":
		x, y := s.Size[0]/2, s.Size[1]/2
		points = []matrix.Vec2{{-x, -y}, {x, -y}, {x, y}, {-x, y}}
	case "circle", "capsule":
		half := max(4, min(segments/2, 256))
		h := s.halfSpine()
		count := half
		if h > 0 {
			count++
		}
		points = make([]matrix.Vec2, 0, 2*count)
		for _, sign := range []matrix.Float{1, -1} {
			for i := 0; i < count; i++ {
				angle := matrix.Float(i) * math.Pi / matrix.Float(half)
				x, y := s.Radius*matrix.Cos(angle), s.Radius*matrix.Sin(angle)
				if i == half {
					x, y = -s.Radius, 0
				}
				points = append(points, matrix.Vec2{sign * x, sign * (y + h)})
			}
		}
	case "edge", "chain", "polygon":
		points = slices.Clone(s.Points)
		if s.Closed() && area(points) < 0 {
			slices.Reverse(points)
		}
	}
	for i := range points {
		points[i] = points[i].Add(s.Center)
	}
	return points
}

func (s Shape) halfSpine() matrix.Float {
	if s.Kind == "capsule" {
		return s.Height/2 - s.Radius
	}
	return 0
}

// Contains includes the boundary. Tolerance expands it in shape-local units.
func (s Shape) Contains(point matrix.Vec2, tolerance matrix.Float) bool {
	if !valid(point) || !finite(tolerance) || tolerance < 0 {
		return false
	}
	p := point.Subtract(s.Center)
	switch s.Kind {
	case "circle", "capsule":
		y := max(0, matrix.Abs(p[1])-s.halfSpine())
		r := s.Radius + tolerance
		return p[0]*p[0]+y*y <= r*r
	case "rectangle":
		dx, dy := max(0, matrix.Abs(p[0])-s.Size[0]/2), max(0, matrix.Abs(p[1])-s.Size[1]/2)
		return dx*dx+dy*dy <= tolerance*tolerance
	}
	inside := false
	for i, a := range s.Points {
		if i == 0 && !s.Closed() {
			continue
		}
		b := s.Points[(i+len(s.Points)-1)%len(s.Points)]
		if p.Distance(nearest(p, a, b)) <= tolerance {
			return true
		}
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	return inside && s.Closed()
}

// segmentHit returns the first parameter along [a,b] contacting [c,d].
// Collinear intervals include their endpoints and report the nearest overlap.
func segmentHit(a, b, c, d matrix.Vec2) (matrix.Float, bool) {
	r, s := b.Subtract(a), d.Subtract(c)
	q := c.Subtract(a)
	if det := cross(r, s); det != 0 {
		t, u := cross(q, s)/det, cross(q, r)/det
		return t, t >= 0 && t <= 1 && u >= 0 && u <= 1
	}
	if cross(q, r) != 0 {
		return 0, false
	}
	if r == (matrix.Vec2{}) {
		return 0, a == nearest(a, c, d)
	}
	t, u := dot(q, r)/dot(r, r), dot(d.Subtract(a), r)/dot(r, r)
	first := max(0, min(t, u))
	return first, first <= min(1, max(t, u))
}
