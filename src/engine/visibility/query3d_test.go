package visibility

import (
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
)

func view3D() View3D {
	return View3D{Direction: matrix.Vec3{0, 0, -2}, Up: matrix.Vec3{0, 2, 1}, HorizontalFOV: 90, VerticalFOV: 90, Range: 10}
}

func TestView3D(t *testing.T) {
	v := view3D()
	targets := []matrix.Vec3{{}, {0, 0, -10}, {0, 0, -11}, {0, 1, -1}, {0, -1, -1}, {1, 0, -1}, {-1, 0, -1}, {1, 1.4, -1}, {1, 1.5, -1}, {1.1, 0, -1}, {0, 0, 1}}
	want := []int{0, 1, 3, 4, 5, 6, 7}
	out := make([]int, len(targets))
	n := QueryTargets3D(nil, v, targets, out)
	if n != len(want) || !slices.Equal(out[:n], want) {
		t.Fatalf("view: %d %v", n, out)
	}
	v.HorizontalFOV = 270
	if Test3D(nil, v, matrix.Vec3{0, 0, 1}) || !Test3D(nil, v, matrix.Vec3{1, 0, 1}) {
		t.Fatal("reflex field of view")
	}
	v.HorizontalFOV, v.VerticalFOV = 360, 180
	for _, p := range []matrix.Vec3{{0, -1, 0}, {0, 1, 0}, {0, 0, 1}, {-5, 0, 5}} {
		if !Test3D(nil, v, p) {
			t.Fatalf("full sphere missed %v", p)
		}
	}
	// The view basis follows the observer, including roll.
	v.Direction, v.Up = matrix.Vec3{1, 0, 0}, matrix.Vec3{0, 0, 1}
	v.HorizontalFOV, v.VerticalFOV = 120, 30
	if Test3D(nil, v, matrix.Vec3{1, 0, 1}) || !Test3D(nil, v, matrix.Vec3{1, 1, 0}) {
		t.Fatal("rotated view")
	}
}

func TestBlockers3D(t *testing.T) {
	v := view3D()
	box := Box3D{matrix.Vec3{-2, -.25, -3}, matrix.Vec3{2, .25, -2}, 1}
	tri := Triangle{matrix.Vec3{-3, -3, -4}, matrix.Vec3{3, -3, -4}, matrix.Vec3{0, 3, -4}, 2}
	s := NewScene3D([]Triangle{tri}, []Box3D{box})
	v.Mask = 1
	if !Test3D(s, v, matrix.Vec3{0, 0, -2}) || Test3D(s, v, matrix.Vec3{0, 0, -2.01}) {
		t.Fatal("first surface should be visible, space behind hidden")
	}
	for _, y := range []matrix.Float{-1, 1} {
		if !Test3D(s, v, matrix.Vec3{0, y, -5}) {
			t.Fatal("ray passing above/below box")
		}
	}
	v.Mask = 0
	if Test3D(s, v, matrix.Vec3{0, 1, -5}) {
		t.Fatal("triangle should block ray over box")
	}
	if d := s.Cast(matrix.Vec3{0, 0, -2.5}, matrix.Vec3Up(), 20, 1); d != 0 {
		t.Fatal("inside solid box", d)
	}
	if d := s.Cast(matrix.Vec3{0, 0, -8}, matrix.Vec3{0, 0, 2}, 20, 2); d != 2 {
		t.Fatal("non-unit backface hit", d)
	}
	if d := s.Cast(v.Origin, v.Direction, 20, 2); d != 2 {
		t.Fatal("frontface hit", d)
	}
	if d := s.Cast(v.Origin, v.Direction, 20, 4); d != 20 {
		t.Fatal("absent mask", d)
	}
	if s.Refit(nil, nil) || s.Cast(v.Origin, v.Direction, 20, 0) != 1 {
		t.Fatal("changed counts must not mutate")
	}
	tri.B = tri.A
	box.Min[1] = 1
	box.Max[1] = 2
	if !s.Refit([]Triangle{tri}, []Box3D{box}) || s.Cast(v.Origin, v.Direction, 20, 0) != 20 {
		t.Fatal("refit and degenerate triangle")
	}
	s.Build(nil, nil)
	if !s.Refit(nil, nil) || !Test3D(s, v, matrix.Vec3{0, 0, -5}) {
		t.Fatal("empty scene")
	}
}

func TestFirstSurface3D(t *testing.T) {
	v := view3D()
	v.Range = 50
	for _, sign := range []matrix.Float{-1, 1} {
		v.Direction = matrix.Vec3{sign, 0, 0}
		b := Box3D{Min: matrix.Vec3{sign*41.5 - .5, -1, -1}, Max: matrix.Vec3{sign*41.5 + .5, 1, 1}}
		s := NewScene3D(nil, []Box3D{b})
		if !Test3D(s, v, v.Direction.Scale(41)) || Test3D(s, v, v.Direction.Scale(41.001)) {
			t.Fatalf("segment endpoint %v", sign)
		}
	}
}

func TestGrid3D(t *testing.T) {
	v := view3D()
	var grid [9]matrix.Vec3
	if Directions3D(v, 3, 3, grid[:]) != 9 || grid[4] != (matrix.Vec3{0, 0, -1}) || grid[0][1] >= 0 || grid[0][0] >= 0 || grid[8][0] <= 0 || grid[8][1] <= 0 {
		t.Fatal("grid axes", grid)
	}
	for _, d := range grid {
		if matrix.Abs(d.Length()-1) > 1e-6 || !Test3D(nil, v, d) {
			t.Fatal("unit view boundary", d)
		}
	}
	var idx [24]uint32
	if VolumeIndices3D(3, 3, idx[:]) != 24 {
		t.Fatal("grid topology")
	}
	for i := 0; i < len(idx); i += 3 {
		a, b, c := grid[idx[i]], grid[idx[i+1]], grid[idx[i+2]]
		if b.Subtract(a).Cross(c.Subtract(a)).Dot(a) >= 0 {
			t.Fatal("winding", idx)
		}
	}
	v.HorizontalFOV, v.VerticalFOV = 360, 180
	Directions3D(v, 3, 3, grid[:])
	if grid[3] != grid[5] || grid[0] != matrix.Vec3Down() || grid[8] != matrix.Vec3Up() {
		t.Fatal("poles/seam", grid)
	}
	grid[0] = matrix.Vec3{42, 42, 42}
	intMax := int(^uint(0) >> 1)
	if Directions3D(v, intMax, 2, grid[:]) != -1 || Query3D(nil, v, 3, 3, grid[:8]) != -1 ||
		VolumeIndices3D(intMax, intMax, idx[:]) != -1 || VolumeIndices3D(3, 3, idx[:23]) != -1 ||
		QueryTargets3D(nil, v, grid[:], nil) != -1 {
		t.Fatal("insufficient or overflowing sizes")
	}
	for i := range 5 {
		bad := v
		switch i {
		case 0:
			bad.Range = 0
		case 1:
			bad.VerticalFOV = 181
		case 2:
			bad.Origin[2] = matrix.NaN()
		case 3:
			bad.Up = bad.Direction
		case 4:
			bad.Direction = matrix.Vec3{}
		}
		if Test3D(nil, bad, bad.Origin) || Query3D(nil, bad, 3, 3, grid[:]) != -1 || grid[0][0] != 42 {
			t.Fatalf("bad view %d", i)
		}
	}
}

func fixture3D(n int) ([]Triangle, []Box3D) {
	rng := rand.New(rand.NewPCG(84, 137))
	triangles := make([]Triangle, n)
	boxes := make([]Box3D, n)
	point := func() matrix.Vec3 {
		return matrix.NewVec3(rng.Float32()*48-24, rng.Float32()*20-10, -2-rng.Float32()*35)
	}
	delta := func() matrix.Vec3 { return matrix.NewVec3(rng.Float32()*2-1, rng.Float32()*2-1, rng.Float32()*2-1) }
	for i := range triangles {
		a, p := point(), point()
		triangles[i] = Triangle{a, a.Add(delta()), a.Add(delta()), uint64(i % 4)}
		boxes[i] = Box3D{p, p.Add(delta().Abs()), uint64((i + 1) % 4)}
	}
	return triangles, boxes
}

// Deliberately ignore the tree. Every primitive participates in this reference.
func scan3D(tris []Triangle, boxes []Box3D, v View3D, d matrix.Vec3) matrix.Float {
	limit := v.Range
	for _, tri := range tris {
		if mask3D(v.Mask)&mask3D(tri.Mask) == 0 {
			continue
		}
		t := TriangleData3D{tri.A, tri.B.Subtract(tri.A), tri.C.Subtract(tri.A)}
		limit = t.hit(v.Origin, d, limit)
	}
	inv := [3]matrix.Float{inverse3D(d[0]), inverse3D(d[1]), inverse3D(d[2])}
	for i := range boxes {
		b := &boxes[i]
		if mask3D(v.Mask)&mask3D(b.Mask) == 0 {
			continue
		}
		if t := b.entry(v.Origin, inv, limit); t >= 0 {
			limit = t
		}
	}
	return limit
}

func TestPackets3D(t *testing.T) {
	tris, boxes := fixture3D(97)
	s := NewScene3D(tris, boxes)
	v := view3D()
	v.Range = 50
	v.Origin = matrix.Vec3{1, -2, 1}
	const rows = 13
	for i, cols := range []int{2, 8, 17, 67, 64} {
		v.Mask = uint64(i % 4)
		if i == 3 {
			slices.Reverse(boxes)
			slices.Reverse(tris)
			if !s.Refit(tris, boxes) {
				t.Fatal("refit failed")
			}
		}
		directions := make([]matrix.Vec3, cols*rows)
		points := make([]matrix.Vec3, len(directions))
		Directions3D(v, cols, rows, directions)
		if Query3D(s, v, cols, rows, points) != len(points) {
			t.Fatal("query count")
		}
		cached := make([]matrix.Vec3, len(points))
		if CastDirections3D(s, v.Origin, v.Range, v.Mask, directions, cached) != len(points) || !slices.Equal(points, cached) {
			t.Fatalf("cached directions diverged for %d columns", cols)
		}
		copy(cached, directions)
		if CastDirections3D(s, v.Origin, v.Range, v.Mask, cached, cached) != len(points) || !slices.Equal(points, cached) {
			t.Fatalf("in-place directions diverged for %d columns", cols)
		}
		for j, d := range directions {
			tHit := scan3D(tris, boxes, v, d)
			want := v.Origin.Add(d.Scale(matrix.Float(tHit)))
			if got := s.Cast(v.Origin, d, v.Range, v.Mask); got != tHit || want != points[j] {
				t.Fatalf("%d columns, sample %d: cast %g, want %g, packet %v, want %v", cols, j, got, tHit, points[j], want)
			}
		}
	}
}

func TestZeroAlloc3D(t *testing.T) {
	tris, boxes := fixture3D(32)
	var nodes [127]Node3D
	var data [32]TriangleData3D
	var dst [9 * 7]matrix.Vec3
	var ids [9 * 7]int
	var idx [6 * 8 * 6]uint32
	v := view3D()
	if allocs := testing.AllocsPerRun(100, func() {
		var s Scene3D
		if !s.BuildInto(tris, boxes, nodes[:], data[:]) {
			panic("build failed")
		}
		s.Refit(tris, boxes)
		s.Cast(v.Origin, v.Direction, 10, 1)
		Test3D(&s, v, matrix.Vec3{0, 0, -5})
		Query3D(&s, v, 9, 7, dst[:])
		QueryTargets3D(&s, v, dst[:], ids[:])
		Directions3D(v, 9, 7, dst[:])
		CastDirections3D(&s, v.Origin, v.Range, v.Mask, dst[:], dst[:])
		VolumeIndices3D(9, 7, idx[:])
	}); allocs != 0 {
		t.Fatalf("%g allocations per run", allocs)
	}
}

func TestStorage3D(t *testing.T) {
	tris, boxes := fixture3D(2)
	var s Scene3D
	var nodes [7]Node3D
	var data [2]TriangleData3D
	if !s.BuildInto(tris, boxes, nodes[:], data[:]) {
		t.Fatal("exact capacity rejected")
	}
	first := nodes
	if s.BuildInto(tris, boxes, nodes[:6], data[:]) || s.BuildInto(tris, boxes, nodes[:], data[:1]) || nodes != first || len(s.nodes) != 7 {
		t.Fatal("short storage changed scene")
	}
	var dst [1]matrix.Vec3
	if CastDirections3D(&s, matrix.Vec3{}, 1, 0, dst[:], nil) != -1 || CastDirections3D(&s, matrix.Vec3{}, matrix.NaN(), 0, dst[:], dst[:]) != -1 {
		t.Fatal("invalid cached cast")
	}
	if !s.BuildInto(nil, nil, nil, nil) || len(s.nodes) != 0 {
		t.Fatal("empty scene failed")
	}
}

func TestConcurrent3D(t *testing.T) {
	s := NewScene3D(fixture3D(127))
	var wg sync.WaitGroup
	var want [128]matrix.Vec3
	Query3D(s, view3D(), 16, 8, want[:])
	for range 8 {
		wg.Go(func() {
			var dst [128]matrix.Vec3
			Query3D(s, view3D(), 16, 8, dst[:])
			if dst != want {
				t.Error("shared scene results differ")
			}
		})
	}
	wg.Wait()
}
