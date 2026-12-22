package motion

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestPathSamplingAndTrim(t *testing.T) {
	p := new(Path).MoveTo(0, 0).LineTo(20, 0).LineTo(20, 0).MoveTo(90, 0).LineTo(90, 80)
	if p.Len() != 4 || p.Length() != 100 {
		t.Fatal(p)
	}
	for _, test := range []struct {
		t       matrix.Float
		at, dir matrix.Vec2
	}{
		{-1, matrix.Vec2{0, 0}, matrix.Vec2{1, 0}},
		{.2, matrix.Vec2{20, 0}, matrix.Vec2{1, 0}},
		{.5, matrix.Vec2{90, 30}, matrix.Vec2{0, 1}},
		{2, matrix.Vec2{90, 80}, matrix.Vec2{0, 1}},
	} {
		if p.PointAt(test.t) != test.at || p.TangentAt(test.t) != test.dir {
			t.Fatalf("t=%g point=%v direction=%v", test.t, p.PointAt(test.t), p.TangentAt(test.t))
		}
	}
	q := p.Trim(.1, .5)
	if q.Length() != 40 || q.PointAt(0) != p.PointAt(.1) || q.PointAt(1) != p.PointAt(.5) {
		t.Fatalf("trim crossed a move: %v", q)
	}
	if p.Trim(.8, .4).Len() != 0 {
		t.Error("backwards trim")
	}
	p = RectPath(0, 0, 8, 2, 0).MoveTo(30, 0).LineTo(50, 0)
	q = p.Trim(0, .5)
	if q.Length() != 20 || !q.points[q.Len()-1].close {
		t.Fatal("whole contour lost closure")
	}
	q.LineTo(1, 1)
	if !q.points[q.Len()-2].move || p.Len() != 7 {
		t.Fatal("line after closure should start new contour")
	}
}

func TestPathCurves(t *testing.T) {
	p := new(Path).MoveTo(0, 0).CubicTo(0, 100, 100, 100, 100, 0)
	if matrix.Abs(p.Length()-200) > .15 || p.PointAt(.5).Distance(matrix.Vec2{50, 75}) > .1 {
		t.Errorf("cubic length %g midpoint %v", p.Length(), p.PointAt(.5))
	}
	p = new(Path).MoveTo(0, 0).QuadTo(30, 100, 60, 0)
	if p.PointAt(.5).Distance(matrix.Vec2{30, 50}) > .1 {
		t.Errorf("quadratic midpoint %v", p.PointAt(.5))
	}
	p = new(Path).MoveTo(0, 0).CubicTo(100, 0, -100, 0, 0, 0)
	if p.Length() < 115 {
		t.Error("collinear cusp was flattened to a point")
	}
	p = ArcPath(0, 0, 100, 90, -90)
	if p.PointAt(0).Distance(matrix.Vec2{0, 100}) > .001 || p.PointAt(1).Distance(matrix.Vec2{100, 0}) > .001 || matrix.Abs(p.Length()-157.08) > .1 {
		t.Errorf("negative arc: %v", p)
	}
	p = EllipsePath(100, 60, 80, 50)
	lo, hi := p.Bounds()
	if lo != (matrix.Vec2{20, 10}) || hi != (matrix.Vec2{180, 110}) || p.PointAt(0) != p.PointAt(1) {
		t.Fatalf("ellipse: %v %v", lo, hi)
	}
	p = RectPath(0, 0, 100, 100, 500)
	if matrix.Abs(p.Length()-314.16) > .3 {
		t.Errorf("rounded rectangle radius clamp length %g", p.Length())
	}
}

// Integrate interpolated coverage over the triangles. Summing absolute
// areas catches overlaps that would double blend translucent paint.
func pathArea(t *testing.T, draw func(pathEmit)) matrix.Float {
	t.Helper()
	var area matrix.Float
	draw(func(a, b, c PathVertex) {
		for _, v := range []PathVertex{a, b, c} {
			if !validPathPoint(v.Position) || !(v.Coverage >= 0 && v.Coverage <= 1) {
				t.Fatalf("invalid vertex: %+v", v)
			}
		}
		u, v := b.Position.Subtract(a.Position), c.Position.Subtract(a.Position)
		area += matrix.Abs(u[0]*v[1]-u[1]*v[0]) * (a.Coverage + b.Coverage + c.Coverage) / 6
	})
	return area
}

func TestPathFill(t *testing.T) {
	// A concave L in both directions plus a hole in the same winding.
	for _, test := range []struct {
		p    *Path
		area matrix.Float
	}{
		{new(Path).MoveTo(0, 0).LineTo(30, 0).LineTo(30, 10).LineTo(10, 10).LineTo(10, 30).LineTo(0, 30), 500},
		{new(Path).MoveTo(0, 0).LineTo(0, 30).LineTo(10, 30).LineTo(10, 10).LineTo(30, 10).LineTo(30, 0).Close(), 500},
		{RectPath(0, 0, 30, 30, 0).MoveTo(5, 5).LineTo(25, 5).LineTo(25, 25).LineTo(5, 25).Close(), 500},
	} {
		for _, fringe := range []matrix.Float{0, 1} {
			got := pathArea(t, func(emit pathEmit) { test.p.FillMesh(fringe, emit) })
			if matrix.Abs(got-test.area) > .5 {
				t.Errorf("fringe=%g area=%g want %g", fringe, got, test.area)
			}
		}
	}
}

func TestPathStroke(t *testing.T) {
	line := new(Path).MoveTo(0, 0).LineTo(100, 0)
	bend := new(Path).MoveTo(0, 0).LineTo(50, 0).LineTo(50, 50)
	for _, test := range []struct {
		p           *Path
		width       matrix.Float
		caps, joins bool
		area        matrix.Float
	}{
		{line, 10, false, false, 1000},
		{line, 10, true, false, 1078.54},
		{bend, 10, false, false, 987.5},
		{bend, 10, false, true, 994.635},
		{RectPath(0, 0, 30, 30, 0), 10, false, false, 1150},
		{line, .25, false, false, 25},
	} {
		for _, fringe := range []matrix.Float{0, 1} {
			got := pathArea(t, func(emit pathEmit) { test.p.StrokeMesh(test.width, fringe, test.caps, test.joins, emit) })
			if matrix.Abs(got-test.area) > 2.5 {
				t.Errorf("fringe=%g area=%g want %g", fringe, got, test.area)
			}
		}
	}
}

func TestPathDegenerates(t *testing.T) {
	for _, p := range []*Path{
		{}, new(Path).MoveTo(0, 0).LineTo(0, 0).Close(),
		new(Path).MoveTo(0, 0).LineTo(matrix.NaN(), 0).CubicTo(matrix.Inf(1), 0, 1, 2, 3, 4),
		ArcPath(0, 0, 0, 0, 360), EllipsePath(0, 0, 10, -1),
	} {
		if p.Length() != 0 || p.TangentAt(0) != (matrix.Vec2{}) {
			t.Fatal(p)
		}
		emit := func(a, b, c PathVertex) { t.Error("emitted empty contour") }
		p.FillMesh(1, emit)
		p.StrokeMesh(1, 1, true, true, emit)
	}
	p := new(Path)
	for i := range pathLimit + 1 {
		p.LineTo(matrix.Float(i), 1)
	}
	if !p.Truncated() || p.Len() != pathLimit {
		t.Error("vertex limit")
	}
}

func TestPathFillWorkLimit(t *testing.T) {
	// Alternating deep teeth and staggered endpoints cause each horizontal
	// band to cross many edges. The work bound must apply before emission.
	p := new(Path).MoveTo(0, 0)
	for i := range 800 {
		x := matrix.Float(i + 1)
		p.LineTo(x, x+matrix.Float(i%2)*1000)
	}
	p.LineTo(800, 2000).LineTo(0, 2000).Close()
	count := 0
	err := p.FillMesh(0, func(a, b, c PathVertex) { count++ })
	if err == nil || count > 4*pathLimit {
		t.Fatalf("emitted %d triangles: %v", count, err)
	}
}

func BenchmarkPathStroke(b *testing.B) {
	p := new(Path).MoveTo(0, 0).CubicTo(0, 500, 500, 500, 500, 0)
	b.ReportAllocs()
	for b.Loop() {
		p.StrokeMesh(8, 1, true, true, func(a, b, c PathVertex) {})
	}
}

func BenchmarkPathFill(b *testing.B) {
	p := EllipsePath(0, 0, 250, 150)
	b.ReportAllocs()
	for b.Loop() {
		p.FillMesh(1, func(a, b, c PathVertex) {})
	}
}
