package shape2d

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func shapes() []Shape {
	return []Shape{
		{Kind: "rectangle", Size: matrix.Vec2{2, 4}},
		{Kind: "circle", Radius: 1},
		{Kind: "capsule", Radius: 1, Height: 4},
		{Kind: "polygon", Points: []matrix.Vec2{{-1, -1}, {-1, 1}, {0, 1}, {0, .5}, {1, .5}, {1, -1}}},
		{Kind: "edge", Points: []matrix.Vec2{{0, -1}, {0, 1}}},
		{Kind: "chain", Points: []matrix.Vec2{{0, -1}, {0, 1}, {1, 2}}},
	}
}
func TestShapes(t *testing.T) {
	for _, s := range shapes() {
		s.Center = matrix.Vec2{2, 3}
		if err := s.Validate(); err != nil {
			t.Errorf("%s %v", s.Kind, err)
		}
		outline := s.Outline(16)
		if s.Closed() && area(outline) <= 0 {
			t.Error("winding", s.Kind)
		}
		if !s.Closed() && !slices.Equal(outline, []matrix.Vec2{{2, 2}, {2, 4}, {3, 5}}[:len(outline)]) {
			t.Error("path order")
		}
		if !s.Contains(s.Center, 0) || s.Contains(matrix.Vec2{4, 5}, 0) {
			t.Error("containment", s.Kind)
		}
		u, ok := s.Cast(matrix.Vec2{0, 3}, matrix.Vec2{4, 3})
		expected := matrix.Float(.25)
		if !s.Closed() {
			expected = .5
		}
		if !ok || u != expected {
			t.Error(s.Kind, u, ok)
		}
	}
	if shapes()[3].Contains(matrix.Vec2{.5, .75}, 0) {
		t.Error("concave notch accepted")
	}
	if !shapes()[4].Contains(matrix.Vec2{.05, 0}, .1) || shapes()[5].Contains(matrix.Vec2{.2, .5}, 0) {
		t.Fatal("open-chain tolerance")
	}
	// Invalid self-crossings, zero-length edges, nonfinite geometry and
	// backwards runs must fail before either picking or simulation.
	for _, bad := range []Shape{
		{}, {Kind: "rectangle", Size: matrix.Vec2{1, -1}},
		{Kind: "circle", Radius: matrix.NaN()}, {Kind: "capsule", Radius: 1, Height: 1.5},
		{Kind: "edge", Points: []matrix.Vec2{{}, {}}},
		{Kind: "chain", Points: []matrix.Vec2{{}, {1, 0}, {.5, 0}}},
		{Kind: "polygon", Points: []matrix.Vec2{{}, {1, 1}, {1, 0}, {0, 1}}},
		{Kind: "polygon", Points: []matrix.Vec2{{}, {1, 0}, {2, 0}}},
		{Kind: "polygon", Points: []matrix.Vec2{{}, {1, 0}, {1, 1}, {}}},
		{Kind: "chain", Points: make([]matrix.Vec2, MaxPoints+1)},
	} {
		if bad.Validate() == nil {
			t.Errorf("accepted %s", bad.Kind)
		}
	}
}

func TestTransformedShapeQueries(t *testing.T) {
	world := matrix.Mat4Identity()
	world.Scale(matrix.Vec3{-2, 3, 1})
	world.Rotate(matrix.Vec3{0, 0, 37})
	world.Translate(matrix.Vec3{5, -3, 0})
	local := matrix.Vec2{.8, .1}
	transform := func(p matrix.Vec2) matrix.Vec2 { return world.TransformPoint(matrix.Vec3{p[0], p[1], 0}).AsVec2() }
	point := transform(local)
	regions := []Instance{
		{ID: "z", Shape: shapes()[1], World: world, Priority: 3},
		{ID: "b", Shape: shapes()[0], World: world, Priority: 5},
		{ID: "a", Shape: shapes()[1], World: world, Priority: 5},
		{ID: "singular", Shape: shapes()[1]},
	}
	ray := geometry.Ray{Origin: matrix.Vec3{point[0], point[1], 10}, Direction: matrix.Vec3{0, 0, -2}}
	for _, hits := range [][]Hit{Point(regions, point, 0), Pointer(regions, ray, 0)} {
		if len(hits) != 3 || hits[0].ID != "a" || hits[1].ID != "b" || hits[2].ID != "z" || hits[0].Local.Distance(local) > 1e-4 {
			t.Fatal("overlapping hits", hits)
		}
	}
	if h := Pointer(regions, ray, 0); h[0].Distance != 10 {
		t.Fatal(h)
	}
	ray.Direction[2] = 1
	if len(Pointer(regions, ray, 0)) != 0 {
		t.Error("behind camera")
	}
	if out := Point(regions, transform(matrix.Vec2{.9, .9}), 0); len(out) != 1 || out[0].ID != "b" {
		t.Error("circle corner", out)
	}
	if h := Raycast(regions, transform(matrix.Vec2{-2, 0}), transform(matrix.Vec2{2, 0})); len(h) != 3 || matrix.Abs(h[0].Distance-2) > 1e-4 {
		t.Error("segment", h)
	}
	if len(Overlap(regions, matrix.Vec2{-30, -30}, matrix.Vec2{30, 30})) != 3 || len(Overlap(regions, point, point)) != 3 {
		t.Error("box containment")
	}
	if n := len(Overlap(regions, matrix.Vec2{100, 100}, matrix.Vec2{102, 102})); n != 0 {
		t.Error("unrelated box", n)
	}
	world.Rotate(matrix.Vec3{38, 0, 0})
	p := world.TransformPoint(matrix.Vec3{local[0], local[1], 0})
	ray.Origin = p.Add(matrix.Vec3{0, 0, 20})
	ray.Direction[2] = -1
	if hit, d, ok := LocalRay(world, ray); !ok || matrix.Abs(d-20) > .0001 || hit.Distance(local) > .0001 {
		t.Error("tilted plane", hit, d)
	}
}

func TestAlphaContours(t *testing.T) {
	mask := image.NewAlpha(image.Rect(10, 20, 26, 36))
	fill := func(x, y, w, h int, alpha uint8) {
		draw.Draw(mask, image.Rect(x+10, y+20, x+w+10, y+h+20), image.NewUniform(color.Alpha{alpha}), image.Point{}, draw.Src)
	}
	fill(1, 1, 10, 8, 200)
	fill(3, 3, 3, 3, 0)
	fill(11, 9, 2, 2, 250)
	fill(6, 0, 1, 1, 110)
	tr, err := TraceAlpha(mask, 128, 0)
	if err != nil || len(tr.Shape.Points) != 4 || tr.Islands != 2 || tr.Holes != 1 || area(tr.Shape.Points) != 80 {
		t.Fatal(tr, err)
	}
	if !tr.Shape.Contains(matrix.Vec2{2, 14}, 0) || tr.Shape.Contains(matrix.Vec2{5, 1}, 0) {
		t.Error("image orientation")
	}
	noisy, err := TraceAlpha(mask, 80, 0)
	if err != nil || len(noisy.Shape.Points) <= 4 {
		t.Fatal(noisy, err)
	}
	simpler, err := TraceAlpha(mask, 80, 1.3)
	if err != nil || len(simpler.Shape.Points) >= len(noisy.Shape.Points) {
		t.Fatal(simpler, err)
	}
	if _, err := TraceAlpha(mask, 255, 0); err == nil {
		t.Error("empty alpha")
	}
	path := Simplify([]matrix.Vec2{{}, {1, .01}, {2, 0}, {2, 1}}, false, .05)
	if len(path) != 3 || path[2] != (matrix.Vec2{2, 1}) {
		t.Fatal(path)
	}
}
