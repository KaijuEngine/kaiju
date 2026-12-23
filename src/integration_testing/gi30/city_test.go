// Copyright (c) 2015-present Brent Farris. MIT License.
package gi30

import (
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/tinybvh"
)

// Exercise every reusable slot through the complete route, including the
// cross streets and a cold teleport back to the first room.
func TestCityTraversal(t *testing.T) {
	for _, side := range []int{8, 32, 64} {
		var clock chrono.HighResolutionTimer
		clock.Start()
		c := NewCity(side)
		cold := clock.Elapsed()
		clock.Start()
		mesh, lights, cam := c.Frame(0, .25, 32)
		first := clock.Elapsed()
		for k, f := range mesh {
			if f.P[1].Subtract(f.P[0]).Cross(f.P[2].Subtract(f.P[0])).LengthSquared() < 1e-8 {
				t.Fatalf("degenerate face %d", k)
			}
		}
		base, points := slices.Clone(mesh), slices.Clone(lights.Points)
		initial := c.Stats()
		if initial.Loaded != 8 || initial.Evicted != 0 || initial.Candidates != 16*side*side || len(points) != 32 {
			t.Fatalf("unexpected first frame %+v", initial)
		}
		seen := make([]bool, side*side)
		last := cam.Eye
		steps := int(c.End() * 4)
		clock.Start()
		for i := 0; i <= steps; i++ {
			_, _, view := c.Frame(matrix.Float(i)/4, matrix.Float(i)*.021, 32)
			s := c.Stats()
			if s.Loaded != s.Evicted || s.Loaded > 2 || s.Bytes != initial.Bytes || s.Checked != 128 || s.Resident != 8 {
				t.Fatalf("side %d step %d unbounded streaming %+v", side, i, s)
			}
			if view.Eye.Subtract(last).Length() > 3.501 {
				t.Fatalf("side %d step %d camera discontinuity %v to %v", side, i, last, view.Eye)
			}
			last = view.Eye
			for _, id := range c.resident {
				seen[id] = true
			}
		}
		elapsed := clock.Elapsed()
		s := c.Stats()
		if slices.Contains(seen, false) || s.Loads != side*side || s.Evictions != side*side-8 {
			t.Fatalf("skipped a building or dropped residency %+v", s)
		}
		mesh, lights, view := c.Frame(0, .25, 32)
		if !slices.Equal(mesh, base) || !slices.Equal(lights.Points, points) || cam != view || c.Stats().Evicted != 8 {
			t.Fatal("return failed to restore initial contents")
		}
		t.Logf("side=%d initialization=%v cold frame=%v full traversal steps=%d CPU prep including checks=%v per step=%v %+v", side, cold, first, steps+1, elapsed, elapsed/time.Duration(steps+1), s)
	}
}

func TestCityLocality(t *testing.T) {
	small, large := NewCity(8), NewCity(64)
	for _, moving := range []int{0, 1, 32} {
		mesh, lights, cam := small.Frame(2.35, 0, moving)
		base, points := slices.Clone(mesh), slices.Clone(lights.Points)
		mesh, lights, _ = small.Frame(2.35, .73, moving)
		var faces, lamps int
		for i := range mesh {
			if mesh[i] != base[i] {
				faces++
			}
		}
		for i := range lights.Points {
			if lights.Points[i] != points[i] {
				lamps++
			}
		}
		if faces != 8*moving || lamps != moving || small.Stats().Loaded != 0 {
			t.Fatalf("moving %d changed faces=%d lamps=%d", moving, faces, lamps)
		}
		other, more, view := large.Frame(2.35, .73, moving)
		if !slices.Equal(other, mesh) || !slices.Equal(lights.Points, more.Points) || cam != view {
			t.Fatal("distant city growth changed local lighting inputs")
		}
	}
	if got := testing.AllocsPerRun(10, func() {
		large.Frame(6, .1, 32)
		large.Frame(0, .5, 1)
	}); got != 0 {
		t.Fatalf("allocations on eviction %g", got)
	}
}

// Check the 128-entry query against all 16,384 rooms, including turns.
func TestCityDiscovery(t *testing.T) {
	c := NewCity(32)
	for _, d := range []matrix.Float{0, .5, 1, 2.35, 5.55, 31, 32.5, 33, 34, 35, 36, 67.5, 75.25, c.End()} {
		_, _, cam := c.Frame(d, 0, 32)
		var distances []matrix.Float
		for row := range 32 {
			for col := range 32 {
				for k := range 16 {
					center := matrix.Vec3{matrix.Float(col*14+k%4*3) - 4.5, 1.28 + 3.25*matrix.Float(k/4), matrix.Float(row/2*28) + 5.9*matrix.Float(2*(row%2)-1)}
					distances = append(distances, center.Subtract(cam.Eye).LengthSquared())
				}
			}
		}
		slices.Sort(distances)
		for i, p := range c.active {
			if matrix.Abs(distances[i]-p.distance) > .001 {
				t.Fatalf("distance %g selection %d got %g want %g", d, i, p.distance, distances[i])
			}
		}
	}
}

func TestCityDoor(t *testing.T) {
	c := NewCity(32)
	mesh, _, cam := c.Frame(0, 0, 0)
	var vertices []matrix.Vec3
	for _, face := range mesh {
		vertices = append(vertices, face.P[:]...)
	}
	b, err := tinybvh.New(vertices, nil, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	_, _, outside := c.Frame(1, 0, 0)
	up := matrix.Vec3{0, 1, 0}
	if !b.IsOccluded(tinybvh.Ray{Origin: cam.Eye, Direction: up, Limit: 3}) ||
		b.IsOccluded(tinybvh.Ray{Origin: outside.Eye, Direction: up, Limit: 100}) ||
		b.IsOccluded(tinybvh.Ray{Origin: cam.Eye, Direction: matrix.Vec3{0, 0, 1}, Limit: 10}) {
		t.Fatal("indoor ceiling, open sky or doorway invalid")
	}
}
