package physics2d

import (
	"errors"
	"fmt"
	"kaijuengine.com/matrix"
	"slices"
)

type vec = matrix.Vec2
type scalar = matrix.Float

func dot(a, b vec) scalar   { return a[0]*b[0] + a[1]*b[1] }
func cross(a, b vec) scalar { return a[0]*b[1] - a[1]*b[0] }
func perp(v vec) vec        { return vec{v[1], -v[0]} }

type box struct{ lo, hi vec }

func (b box) at(p vec) box { return box{b.lo.Add(p), b.hi.Add(p)} }
func (b box) overlaps(o box) bool {
	return b.hi[0] >= o.lo[0] && b.lo[0] <= o.hi[0] && b.hi[1] >= o.lo[1] && b.lo[1] <= o.hi[1]
}
func (b *box) include(p vec) {
	for i := range 2 {
		b.lo[i] = min(b.lo[i], p[i])
		b.hi[i] = max(b.hi[i], p[i])
	}
}

type shape struct {
	points, normals []vec
	bounds          box
	closed, convex  bool
}

func newShape(c Contour) (shape, error) {
	var s shape
	n := len(c.Points)
	if n < 2 || c.Closed && n < 3 {
		return s, errors.New("not enough vertices")
	}
	s.closed, s.convex = c.Closed, c.Closed
	s.points = slices.Clone(c.Points)
	s.bounds = box{s.points[0], s.points[0]}
	count := n
	if !s.closed {
		count--
	}
	s.normals = make([]vec, count)
	var area scalar
	for i, p := range s.points {
		if !valid(p) {
			return s, errors.New("non-finite vertex")
		}
		s.bounds.include(p)
		if i == count {
			break
		}
		next := s.points[(i+1)%n]
		d := next.Subtract(p)
		if d == (vec{}) {
			return s, errors.New("zero length edge")
		}
		s.normals[i] = perp(d).Normal()
		if c.Closed {
			area += cross(p.Subtract(s.points[0]), next.Subtract(s.points[0]))
			if cross(d, s.points[(i+2)%n].Subtract(next)) < 0 {
				s.convex = false
			}
		}
	}
	if s.closed && area == 0 {
		return s, errors.New("zero area contour")
	}
	return s, nil
}

// Replace atomically swaps geometry. Closed boundaries wind counterclockwise
// around solid regions and clockwise around holes.
func (b *Body) Replace(contours []Contour) error {
	if b.Kind == "dynamic" && len(contours) != 1 {
		return errors.New("dynamic 2D bodies require one convex polygon")
	}
	shapes := make([]shape, len(contours))
	var bounds box
	boundary := false
	for i, c := range contours {
		s, err := newShape(c)
		if err != nil {
			return fmt.Errorf("contour %d: %w", i, err)
		}
		if b.Kind == "dynamic" && !s.convex {
			return errors.New("dynamic 2D bodies require a convex closed shape")
		}
		if i == 0 {
			bounds = s.bounds
		} else {
			bounds.include(s.bounds.lo)
			bounds.include(s.bounds.hi)
		}
		boundary = boundary || !s.convex
		shapes[i] = s
	}
	b.shapes, b.bounds, b.boundary = shapes, bounds, boundary
	return nil
}
