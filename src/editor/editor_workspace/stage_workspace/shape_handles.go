package stage_workspace

import (
	"kaijuengine.com/engine/systems/shape2d"
	"kaijuengine.com/matrix"
	"slices"
)

func shapePreset(kind string, center matrix.Vec2) shape2d.Shape {
	s := shape2d.Shape{Kind: kind, Center: center, Radius: .5, Height: 2, Size: matrix.Vec2{1, 1}}
	switch kind {
	case "edge":
		s.Points = []matrix.Vec2{{-.5, 0}, {.5, 0}}
	case "chain":
		s.Points = []matrix.Vec2{{-.5, -.25}, {0, .25}, {.5, -.25}}
	case "polygon":
		s.Points = []matrix.Vec2{{-.5, -.5}, {.5, -.5}, {.5, .5}, {-.5, .5}}
	}
	return s
}

// Index zero always moves the center. Polygon handles retain the authored
// point order even when the drawing contour has its winding reversed.
func shapeHandles(s shape2d.Shape) []matrix.Vec2 {
	h := []matrix.Vec2{s.Center}
	switch s.Kind {
	case "rectangle":
		return append(h, s.Outline(0)...)
	case "circle", "capsule":
		r, top := s.Radius, s.Radius
		if s.Kind == "capsule" {
			top = s.Height / 2
		}
		for _, p := range []matrix.Vec2{{r, 0}, {-r, 0}, {0, top}, {0, -top}} {
			h = append(h, p.Add(s.Center))
		}
	default:
		for _, p := range s.Points {
			h = append(h, p.Add(s.Center))
		}
	}
	return h
}

func dragShape(s shape2d.Shape, idx int, p matrix.Vec2) shape2d.Shape {
	if idx == 0 {
		s.Center = p
		return s
	}
	q := p.Subtract(s.Center)
	switch s.Kind {
	case "rectangle":
		opposite := shapeHandles(s)[1+(idx+1)%4]
		s.Center = p.Add(opposite).Scale(.5)
		s.Size = matrix.Vec2Max(p, opposite).Subtract(matrix.Vec2Min(p, opposite))
	case "circle":
		s.Radius = q.Length()
	case "capsule":
		if idx <= 2 {
			s.Radius = min(matrix.Abs(q[0]), s.Height/2)
		} else {
			s.Height = max(2*s.Radius, 2*matrix.Abs(q[1]))
		}
	default:
		s.Points = slices.Clone(s.Points)
		s.Points[idx-1] = q
	}
	return s
}

// Insert after the closest span. An edge acquires a third point as a chain.
func insertShapePoint(s shape2d.Shape, p matrix.Vec2) shape2d.Shape {
	if len(s.Points) < 2 {
		return s
	}
	q := p.Subtract(s.Center)
	index, best := 1, matrix.Inf(1)
	for i, a := range s.Points {
		if i == 0 && !s.Closed() {
			continue
		}
		b := s.Points[(i+len(s.Points)-1)%len(s.Points)]
		d := b.Subtract(a)
		v := q.Subtract(a)
		t := min(1, max(0, (v[0]*d[0]+v[1]*d[1])/(d[0]*d[0]+d[1]*d[1])))
		if dist := a.Add(d.Scale(t)).Distance(q); dist < best {
			index, best = i, dist
		}
	}
	if s.Kind == "edge" {
		s.Kind = "chain"
	}
	s.Points = slices.Insert(slices.Clone(s.Points), index, q)
	return s
}
