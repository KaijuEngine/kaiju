package physics2d

import "kaijuengine.com/matrix"

type RayHit struct {
	ID       string       `json:"id"`
	Point    matrix.Vec2  `json:"point"`
	Normal   matrix.Vec2  `json:"normal"`
	Fraction matrix.Float `json:"fraction"`
	Trigger  bool         `json:"trigger"`
}

func (b *Body) contains(p vec) bool {
	winding := 0
	for i := range b.shapes {
		s := &b.shapes[i]
		if !s.closed {
			continue
		}
		for j, a := range s.points {
			end := s.points[(j+1)%len(s.points)]
			c := cross(end.Subtract(a), p.Subtract(a))
			if c == 0 && dot(p.Subtract(a), p.Subtract(end)) <= 0 {
				return true
			}
			if a[1] <= p[1] && end[1] > p[1] && c > 0 {
				winding++
			}
			if a[1] > p[1] && end[1] <= p[1] && c < 0 {
				winding--
			}
		}
	}
	return winding != 0
}

// Point returns all enabled closed bodies containing p, ordered by stable ID.
func (w *World) Point(p matrix.Vec2, mask uint32) []string {
	var results []string
	for _, body := range w.bodies {
		if body.Enabled && body.Layer&mask != 0 && body.bounds.at(body.Position).overlaps(box{p, p}) && body.contains(p.Subtract(body.Position)) {
			results = append(results, body.ID)
		}
	}
	return results
}

// Raycast returns the nearest boundary along the finite segment. A ray
// starting inside a solid reports its first exit. Triggers participate.
func (w *World) Raycast(from, to matrix.Vec2, mask uint32) (RayHit, bool) {
	var best RayHit
	if !valid(from) || !valid(to) || from == to {
		return best, false
	}
	line := box{from, from}
	line.include(to)
	v := to.Subtract(from)
	for _, b := range w.bodies {
		if !b.Enabled || b.Layer&mask == 0 || !line.overlaps(b.bounds.at(b.Position)) {
			continue
		}
		for i := range b.shapes {
			s := &b.shapes[i]
			if !line.overlaps(s.bounds.at(b.Position)) {
				continue
			}
			for j, n := range s.normals {
				a := s.points[j]
				edge := s.points[(j+1)%len(s.points)].Subtract(a)
				det := cross(v, edge)
				if det == 0 {
					continue
				}
				offset := a.Add(b.Position).Subtract(from)
				t, u := cross(offset, edge)/det, cross(offset, v)/det
				if t < 0 || t > 1 || u < 0 || u > 1 || best.ID != "" && t >= best.Fraction {
					continue
				}
				if !s.closed && dot(n, v) > 0 {
					n = n.Scale(-1)
				}
				best = RayHit{ID: b.ID, Point: from.Add(v.Scale(t)), Normal: n, Fraction: t, Trigger: b.Trigger}
			}
		}
	}
	return best, best.ID != ""
}
