package shape2d

import (
	"cmp"
	"slices"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// Instance pairs validated local geometry with an entity's complete transform.
type Instance struct {
	ID       string
	Shape    Shape
	World    matrix.Mat4
	Priority int32
}

type Hit struct {
	ID       string       `json:"id"`
	Priority int32        `json:"priority"`
	Point    matrix.Vec2  `json:"point"`
	Local    matrix.Vec2  `json:"local"`
	Distance matrix.Float `json:"distance"`
}

func (i Instance) hit(local matrix.Vec2, distance matrix.Float) Hit {
	p := i.World.TransformPoint(matrix.Vec3{local[0], local[1], 0})
	return Hit{ID: i.ID, Priority: i.Priority, Point: matrix.Vec2{p[0], p[1]}, Local: local, Distance: distance}
}

func sorted(hits []Hit) []Hit {
	slices.SortFunc(hits, func(a, b Hit) int {
		if a.Priority != b.Priority {
			return cmp.Compare(b.Priority, a.Priority)
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return hits
}

// LocalPoint maps a world XY point into the projected plane of a shape.
func LocalPoint(world matrix.Mat4, p matrix.Vec2) (matrix.Vec2, bool) {
	origin := world.TransformPoint(matrix.Vec3{})
	u := matrix.Mat4MultiplyVec4(world, matrix.Vec4{1, 0, 0, 0})
	v := matrix.Mat4MultiplyVec4(world, matrix.Vec4{0, 1, 0, 0})
	x, y := matrix.Vec2{u[0], u[1]}, matrix.Vec2{v[0], v[1]}
	d := p.Subtract(matrix.Vec2{origin[0], origin[1]})
	det := cross(x, y)
	if det == 0 {
		return matrix.Vec2{}, false
	}
	local := matrix.Vec2{cross(d, y) / det, cross(x, d) / det}
	return local, valid(local)
}

// LocalRay intersects a camera ray with the entity's actual plane, including
// tilted, mirrored or non-uniformly scaled parents. Distance is in world units.
func LocalRay(world matrix.Mat4, ray geometry.Ray) (matrix.Vec2, matrix.Float, bool) {
	origin := world.TransformPoint(matrix.Vec3{})
	u := matrix.Mat4MultiplyVec4(world, matrix.Vec4{1, 0, 0, 0}).AsVec3()
	v := matrix.Mat4MultiplyVec4(world, matrix.Vec4{0, 1, 0, 0}).AsVec3()
	n := u.Cross(v)
	denom := n.Dot(ray.Direction)
	if denom == 0 {
		return matrix.Vec2{}, 0, false
	}
	offset := ray.Origin.Subtract(origin)
	t := -n.Dot(offset) / denom
	if t < 0 || !finite(t) {
		return matrix.Vec2{}, 0, false
	}
	d := offset.Add(ray.Direction.Scale(t))
	local := matrix.Vec2{d.Cross(v).Dot(n), u.Cross(d).Dot(n)}.Scale(1 / n.Dot(n))
	return local, t * ray.Direction.Length(), valid(local)
}

func Pointer(instances []Instance, ray geometry.Ray, tolerance matrix.Float) []Hit {
	hits := []Hit{}
	for _, i := range instances {
		if p, d, ok := LocalRay(i.World, ray); ok && i.Shape.Contains(p, tolerance) {
			hits = append(hits, i.hit(p, d))
		}
	}
	return sorted(hits)
}

func Point(instances []Instance, point matrix.Vec2, tolerance matrix.Float) []Hit {
	hits := []Hit{}
	for _, i := range instances {
		if p, ok := LocalPoint(i.World, point); ok && i.Shape.Contains(p, tolerance) {
			hits = append(hits, i.hit(p, 0))
		}
	}
	return sorted(hits)
}

// Cast returns the first contact on a finite local segment. Starting inside
// a closed shape counts as an immediate hit. Curves use analytic intersections.
func (s Shape) Cast(from, to matrix.Vec2) (matrix.Float, bool) {
	if s.Contains(from, 0) {
		return 0, true
	}
	if from == to || !valid(from) || !valid(to) {
		return 0, false
	}
	first := matrix.Float(2)
	edge := func(a, b matrix.Vec2) {
		if t, ok := segmentHit(from, to, a, b); ok {
			first = min(first, t)
		}
	}
	if s.Kind == "circle" || s.Kind == "capsule" {
		r, h := s.Radius, s.halfSpine()
		delta := to.Subtract(from)
		a := dot(delta, delta)
		for _, sign := range []matrix.Float{-1, 1} {
			center := s.Center.Add(matrix.Vec2{0, h * sign})
			f := from.Subtract(center)
			b, c := dot(f, delta), dot(f, f)-r*r
			if disc := b*b - a*c; disc >= 0 {
				t := (-b - matrix.Sqrt(disc)) / a
				if t >= 0 && t <= 1 {
					first = min(first, t)
				}
			}
			if h == 0 {
				break
			}
			edge(s.Center.Add(matrix.Vec2{sign * r, -h}), s.Center.Add(matrix.Vec2{sign * r, h}))
		}
	} else {
		points := s.Outline(0)
		for i, p := range points {
			if i == 0 && !s.Closed() {
				continue
			}
			edge(points[(i+len(points)-1)%len(points)], p)
		}
	}
	return first, first <= 1
}

// Raycast reports one contact per shape, including open edges and chains.
func Raycast(instances []Instance, from, to matrix.Vec2) []Hit {
	hits := []Hit{}
	for _, i := range instances {
		a, ok := LocalPoint(i.World, from)
		if !ok {
			continue
		}
		b, ok := LocalPoint(i.World, to)
		if !ok {
			continue
		}
		if t, ok := i.Shape.Cast(a, b); ok {
			hits = append(hits, i.hit(a.Add(b.Subtract(a).Scale(t)), from.Distance(to)*t))
		}
	}
	return sorted(hits)
}

// Overlap tests actual shapes against a world XY rectangle. The contact
// is a witness inside both shapes, not necessarily their centers.
func Overlap(instances []Instance, a, b matrix.Vec2) []Hit {
	hits := []Hit{}
	if !valid(a) || !valid(b) {
		return hits
	}
	lo, hi := matrix.Vec2Min(a, b), matrix.Vec2Max(a, b)
	box := []matrix.Vec2{lo, {hi[0], lo[1]}, hi, {lo[0], hi[1]}}
	for _, i := range instances {
		last, ok := LocalPoint(i.World, box[3])
		if !ok {
			continue
		}
		local := i.Shape.Center
		if len(i.Shape.Points) > 0 && (i.Shape.Kind == "polygon" || !i.Shape.Closed()) {
			local = local.Add(i.Shape.Points[0])
		}
		h := i.hit(local, 0)
		if h.Point[0] >= lo[0] && h.Point[0] <= hi[0] && h.Point[1] >= lo[1] && h.Point[1] <= hi[1] {
			hits = append(hits, h)
			continue
		}
		for _, corner := range box {
			next, ok := LocalPoint(i.World, corner)
			if !ok {
				break
			}
			if t, ok := i.Shape.Cast(last, next); ok {
				hits = append(hits, i.hit(last.Add(next.Subtract(last).Scale(t)), 0))
				break
			}
			last = next
		}
	}
	return sorted(hits)
}
