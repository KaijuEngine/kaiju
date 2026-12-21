package visibility

import (
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
)

func TestPlanar2DSector(t *testing.T) {
	segments := []Segment{
		{matrix.Vec2{3, -1}, matrix.Vec2{3, 1}, 1},
		{matrix.Vec2{2, -1}, matrix.Vec2{2, 1}, 2},
		{matrix.Vec2{1, 0}, matrix.Vec2{4, 0}, 0}, // collinear
	}
	s := NewScene2D(segments)
	v := View2D{Direction: matrix.Vec2{7, 0}, FOV: 90, Range: 5, Mask: 1}
	targets := []matrix.Vec2{{0, 0}, {3, 0}, {4, 0}, {-1, 0}, {3, 4}, {2, 2}, {4, -2}, {4, -4}}
	expected := []int{0, 1, 5, 6}
	dst := make([]int, len(targets))
	n := QueryTargets2D(s, v, targets, dst)
	if n != len(expected) || !slices.Equal(dst[:n], expected) {
		t.Fatalf("targets %v (%d)", dst, n)
	}
	for i, p := range targets {
		if Test2D(s, v, p) != slices.Contains(expected, i) {
			t.Fatalf("target %d", i)
		}
	}
	if s.Cast(v.Origin, matrix.Vec2{2, 0}, 4, 0) != 1 {
		t.Fatal("all masks and non-unit direction")
	}
	if s.Cast(v.Origin, matrix.Vec2{3, 1}, 4, 1) != 1 {
		t.Fatal("endpoint touch")
	}
	if s.Cast(v.Origin, matrix.Vec2Right(), 4, 4) != 4 {
		t.Fatal("collinear edge occluded")
	}
	if s.Cast(v.Origin, matrix.Vec2Right(), 2, 1) != 2 {
		t.Fatal("hit beyond range")
	}
	v.FOV = 270
	if !Test2D(s, v, matrix.Vec2{-1, 1}) || Test2D(s, v, matrix.Vec2{-1, 0}) {
		t.Fatal("wide sector")
	}
	v.FOV = 360
	if !Test2D(s, v, matrix.Vec2{-5, 0}) {
		t.Fatal("full sector")
	}
	v.FOV = .01
	if Test2D(s, v, matrix.Vec2{1, .0002}) || !Test2D(s, v, matrix.Vec2{1, .00004}) {
		t.Fatal("narrow sector")
	}
}

func TestPlanar2DCorners(t *testing.T) {
	s := NewScene2D([]Segment{{matrix.Vec2{2, .3}, matrix.Vec2{2, .4}, 0}})
	v := View2D{Direction: matrix.Vec2Right(), FOV: 90, Range: 8}
	var dst [9]matrix.Vec2
	var angles [9]matrix.Float
	if Query2D(s, v, 2, dst[:]) != 3 || dst[1] != (matrix.Vec2{8, 0}) {
		t.Fatal("center ray")
	}
	if Test2D(s, v, matrix.Vec2{4, .7}) {
		t.Fatal("narrow blocker")
	}
	n := QueryCorners2D(s, v, 2, dst[:], angles[:])
	if n != 9 || !slices.IsSorted(angles[:n]) {
		t.Fatalf("corner samples %v %d", angles, n)
	}
	if dst[2][0] < 7 || matrix.Abs(dst[4][0]-2) > 1e-5 || matrix.Abs(dst[5][0]-2) > 1e-5 || dst[7][0] < 7 {
		t.Fatalf("corner clipping %v", dst)
	}
	v.FOV = 360
	v.Direction = matrix.Vec2Left()
	if Query2D(s, v, 8, dst[:]) != 9 || dst[0] != dst[8] {
		t.Fatal("fan seam")
	}
	if Query2D(s, v, 9, dst[:]) != -1 || Query2D(s, v, 0, dst[:]) != -1 ||
		QueryCorners2D(s, v, 8, dst[:], angles[:]) != -1 ||
		QueryTargets2D(s, v, dst[:], nil) != -1 {
		t.Fatal("unreported insufficient space")
	}
	for _, bad := range []View2D{{}, {Direction: matrix.Vec2Right(), FOV: 361, Range: 1}, {Direction: matrix.Vec2Right(), FOV: 90, Range: matrix.NaN()}} {
		if Test2D(s, bad, matrix.Vec2Zero()) || Query2D(s, bad, 2, dst[:]) != -1 {
			t.Fatal("accepted invalid view")
		}
	}
}

func sceneSegments2D(count int) []Segment {
	r := rand.New(rand.NewPCG(4, 9))
	segments := make([]Segment, count)
	for i := range segments {
		a := matrix.Vec2{matrix.Float(r.Float32()*100 - 50), matrix.Float(r.Float32()*100 - 50)}
		b := a.Add(matrix.Vec2{matrix.Float(r.Float32()*3 - 1.5), matrix.Float(r.Float32()*3 - 1.5)})
		segments[i] = Segment{a, b, uint64(i % 4)}
	}
	return segments
}

// Independent parametric line intersection over all segments, without a tree.
func reference2D(segments []Segment, origin, d matrix.Vec2, limit matrix.Float, mask uint64) matrix.Float {
	for _, e := range segments {
		if mask != 0 && e.Mask != 0 && mask&e.Mask == 0 {
			continue
		}
		a, b := e.A.Subtract(origin), e.B.Subtract(e.A)
		den := cross2D(d, b)
		if den == 0 {
			continue
		}
		u, t := cross2D(a, d)/den, cross2D(a, b)/den
		if t > 0 && t < limit && u >= 0 && u <= 1 {
			limit = t
		}
	}
	return limit
}

func TestPlanar2DShortDistantEdge(t *testing.T) {
	// Both endpoints are only one float32 ULP from the center on each axis.
	const center, offset = 10000, 1.0 / 1024
	a := matrix.Vec2{center - offset, center + offset}
	b := matrix.Vec2{center + offset, center - offset}
	for _, edge := range []Segment{{A: a, B: b}, {A: b, B: a}} {
		s := NewScene2D([]Segment{edge})
		v := View2D{Direction: matrix.Vec2{1, 1}, FOV: 90, Range: 20000}
		if got := s.Cast(v.Origin, v.Direction, v.Range, 0); got != center {
			t.Fatalf("expected t=%d, got %g", center, got)
		}
		var dst [3]matrix.Vec2
		if Query2D(s, v, 2, dst[:]) != 3 || dst[1].Distance(matrix.Vec2{center, center}) > .002 {
			t.Fatalf("expected packet hit at edge midpoint, got %v", dst[1])
		}
	}
}

func TestPlanar2DPacketAndRefit(t *testing.T) {
	edges := sceneSegments2D(239)
	s := NewScene2D(edges)
	if s.Refit(edges[:10]) {
		t.Fatal("accepted count mismatch")
	}
	v := View2D{Origin: matrix.Vec2{.35, -.2}, Direction: matrix.Vec2{1, 0}, Range: 55, FOV: 260}
	var dst [80]matrix.Vec2
	for step := range 16 {
		v.Mask = uint64(step % 4)
		n := Query2D(s, v, 64+step, dst[:])
		if n != 65+step {
			t.Fatalf("ray count %d", n)
		}
		for i, p := range dst[:n] {
			a := matrix.Deg2Rad(v.FOV * (matrix.Float(i)/matrix.Float(n-1) - .5))
			d := matrix.Vec2{matrix.Cos(a), matrix.Sin(a)}
			want := reference2D(edges, v.Origin, d, v.Range, v.Mask)
			got := s.Cast(v.Origin, d, v.Range, v.Mask)
			if matrix.Abs(got-want) > .001 || matrix.Abs(p.Distance(v.Origin)-want) > .004 {
				t.Fatalf("step %d lane %d packet=%g scalar=%g want=%g", step, i, p.Distance(v.Origin), got, want)
			}
		}
		for i := range edges {
			edges[i].A[0] += .5
			edges[i].B[0] += .5
			edges[i].Mask = (edges[i].Mask + 1) % 4
		}
		if !s.Refit(edges) {
			t.Fatal("refit rejected")
		}
	}
	s.Build(nil)
	if s.Cast(v.Origin, v.Direction, 1, 0) != 1 || !s.Refit(nil) {
		t.Fatal("empty scene")
	}
}

func TestPlanar2DBuildInto(t *testing.T) {
	var nodes [64]Node2D
	var edges [64]Edge2D
	segments := sceneSegments2D(64)
	if allocs := testing.AllocsPerRun(100, func() {
		var s Scene2D
		if !s.BuildInto(segments, nodes[:], edges[:]) {
			t.Fatal("rejected caller buffers")
		}
	}); allocs != 0 {
		t.Fatalf("%g allocs/build", allocs)
	}
	var s Scene2D
	for n := range 65 {
		if !s.BuildInto(segments[:n], nodes[:n], edges[:n]) {
			t.Fatal("rejected exact buffers", n)
		}
		if n == 0 {
			continue
		}
		if s.BuildInto(segments[:n], nodes[:n-1], edges[:n]) ||
			s.BuildInto(segments[:n], nodes[:n], edges[:n-1]) ||
			!s.Refit(segments[:n]) {
			t.Fatal("failed buffer checks", n)
		}
	}
}

func TestPlanar2DNil(t *testing.T) {
	var s *Scene2D
	v := View2D{Direction: matrix.Vec2Right(), Range: 5, FOV: 90}
	var dst [3]matrix.Vec2
	var angles [3]matrix.Float
	var indices [3]int
	if s.Cast(v.Origin, v.Direction, 5, 0) != 5 || !Test2D(s, v, v.Direction) ||
		Query2D(s, v, 2, dst[:]) != 3 || dst[1] != (matrix.Vec2{5, 0}) ||
		QueryCorners2D(s, v, 2, dst[:], angles[:]) != 3 || dst[1] != (matrix.Vec2{5, 0}) ||
		QueryTargets2D(s, v, []matrix.Vec2{{1, 0}}, indices[:]) != 1 {
		t.Fatal("nil scene query")
	}
}

func TestPlanar2DNoAlloc(t *testing.T) {
	edges := sceneSegments2D(64)
	s := NewScene2D(edges)
	v := View2D{Direction: matrix.Vec2Right(), FOV: 180, Range: 100}
	var dst [500]matrix.Vec2
	var angles [500]matrix.Float
	var indices [65]int
	var dirs [65]matrix.Vec2
	if Directions2D(v, 64, dirs[:]) != 65 || CastDirections2D(s, v.Origin, v.Range, v.Mask, dirs[:], dst[:]) != 65 {
		t.Fatal("cached directions")
	}
	before := dirs
	if CastDirections2D(s, v.Origin, v.Range, v.Mask, dirs[:], dirs[:]) != 65 || !slices.Equal(dirs[:], dst[:65]) {
		t.Fatal("cached directions in-place")
	}
	dirs = before
	if allocs := testing.AllocsPerRun(100, func() {
		s.Build(edges)
		s.Refit(edges)
		s.Cast(v.Origin, v.Direction, 100, 0)
		Test2D(s, v, edges[0].B)
		Query2D(s, v, 64, dst[:])
		CastDirections2D(s, v.Origin, v.Range, v.Mask, dirs[:], dst[:])
		QueryTargets2D(s, v, dst[:65], indices[:])
		QueryCorners2D(s, v, 64, dst[:], angles[:])
	}); allocs != 0 {
		t.Fatalf("%g allocs/run", allocs)
	}
}

func TestPlanar2DConcurrent(t *testing.T) {
	s := NewScene2D(sceneSegments2D(32))
	v := View2D{Direction: matrix.Vec2Right(), FOV: 250, Range: 30}
	var expected [257]matrix.Vec2
	var scratch [257]matrix.Float
	n := QueryCorners2D(s, v, 64, expected[:], scratch[:])
	if n < 0 {
		t.Fatal("expected corner query to succeed")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			var dst [257]matrix.Vec2
			var work [257]matrix.Float
			if QueryCorners2D(s, v, 64, dst[:], work[:]) != n || dst != expected {
				t.Error("inconsistent concurrent fan")
			}
		})
	}
	wg.Wait()
}

func BenchmarkPlanar2D(b *testing.B) {
	const segments = 96
	for _, cfg := range []struct {
		name string
		size int
	}{{"Sparse", 16}, {"Dense", 2048}} {
		edges := sceneSegments2D(cfg.size)
		s := NewScene2D(edges)
		v := View2D{Direction: matrix.Vec2Right(), FOV: 130, Range: 40}
		dst := make([]matrix.Vec2, segments+1+6*len(edges))
		angles := make([]matrix.Float, len(dst))
		var dirs [segments + 1]matrix.Vec2
		Directions2D(v, segments, dirs[:])
		b.Run(cfg.name+"/CastIndividually", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for j, d := range dirs {
					dst[j] = v.Origin.Add(d.Scale(s.Cast(v.Origin, d, v.Range, v.Mask)))
				}
			}
		})
		b.Run(cfg.name+"/CastDirections", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				CastDirections2D(s, v.Origin, v.Range, v.Mask, dirs[:], dst)
			}
		})
		b.Run(cfg.name+"/Fan", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				Query2D(s, v, segments, dst)
			}
		})
		b.Run(cfg.name+"/Corners", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				QueryCorners2D(s, v, segments, dst, angles)
			}
		})
		b.Run(cfg.name+"/Refit", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				s.Refit(edges)
			}
		})
		b.Run(cfg.name+"/Point", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				Test2D(s, v, matrix.Vec2{35, 3})
			}
		})
	}
}
