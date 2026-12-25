// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func exteriorBox() Placement {
	return Placement{Positions: []matrix.Vec3{
		{-1, -1, -1}, {1, -1, -1}, {1, 1, -1}, {-1, 1, -1},
		{-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1}},
		Indices: []uint32{
			0, 2, 1, 0, 3, 2, 4, 5, 6, 4, 6, 7,
			0, 4, 7, 0, 7, 3, 1, 2, 6, 1, 6, 5,
			0, 1, 5, 0, 5, 4, 3, 7, 6, 3, 6, 2}}
}

func checkExterior(t *testing.T, parts []Placement, l Layout) Exterior {
	t.Helper()
	e, err := ExteriorSupport(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Offsets) != len(e.Faces)+1 || int(e.Offsets[len(e.Faces)]) != len(e.Corners) {
		t.Fatal("invalid corner ranges")
	}
	f, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	area := make([]float64, len(f))
	var sum float64
	for i, id := range e.Faces {
		poly := e.Corners[e.Offsets[i]:e.Offsets[i+1]]
		orig := exteriorFace(f[id])
		n := orig[1].Subtract(orig[0]).Cross(orig[2].Subtract(orig[0]))
		if len(poly) < 3 {
			t.Fatal("empty polygon")
		}
		for j := 2; j < len(poly); j++ {
			tri := poly[j-1].Subtract(poly[0]).Cross(poly[j].Subtract(poly[0]))
			a := tri.Dot(n) / n.LengthSquared()
			if !(a >= -1e-8) {
				t.Fatalf("inverted output %d area %g", id, a)
			}
			area[id] += a
			sum += math.Sqrt(tri.LengthSquared()) * .5
		}
	}
	for i, a := range area {
		if !(a >= 0 && a <= 1.000001) {
			t.Fatalf("invalid exterior coverage %d: %g", i, a)
		}
	}
	t.Logf("exterior: %d original, %d hidden and %d partial, %d polygons with %d corners, %.4f m² retained, %d uncertified components, %d volume pairs and %d tests", len(f), e.Hidden, e.Partial, len(e.Faces), len(e.Corners), sum, e.Uncertified, e.Candidates, e.Tests)
	return e
}

func TestExteriorSignedCuts(t *testing.T) {
	poly := exteriorPolygon{{0, 0, 0}, {2, 0, 0}, {0, 2, 0}}
	// The two edge products round to zero, but both edges cross the plane.
	for _, d := range []float64{1, 1e-200, math.SmallestNonzeroFloat64} {
		inside, outside := clipExterior(poly, []float64{-d, d, d}, nil, nil)
		if len(inside) != 3 || len(outside) != 4 || inside[0] != (contactPoint{0, 1, 0}) || inside[2] != (contactPoint{1, 0, 0}) {
			t.Fatalf("inconsistent cut at scale %g: %v %v", d, inside, outside)
		}
	}
	inside, outside := clipExterior(poly, []float64{0, -1, 1}, nil, nil)
	if len(inside) != 3 || len(outside) != 3 || inside[0] != poly[0] || outside[0] != poly[0] {
		t.Fatal("lost contact vertex")
	}
}

func TestExteriorPreservesVisibleGeometry(t *testing.T) {
	floor := func(x, y matrix.Float) Placement {
		return isolationPlacement(isolationQuad{
			matrix.Vec3{-x, y, -.5}, matrix.Vec3{-x, y, .5}, matrix.Vec3{x, y, -.5}})
	}
	run := func(receiver, solid Placement) Exterior {
		parts := []Placement{receiver, solid}
		l, err := BuildCompact(parts, 512, 256, 4)
		if err != nil {
			t.Fatal(err)
		}
		return checkExterior(t, parts, l)
	}
	box := exteriorBox()
	e := run(floor(2, 0), box)
	if e.Partial != 2 || e.Hidden != 0 {
		t.Fatal("expected two divided faces")
	}
	var sides [2]bool
	for i, id := range e.Faces {
		if id > 1 {
			continue
		}
		q := e.Corners[e.Offsets[i]:e.Offsets[i+1]]
		side := 0
		if q[0][0] > 0 {
			side = 1
		}
		sides[side] = true
		for _, p := range q {
			if float64(2*side-1)*p[0] < 1-1.01*contactTolerance {
				t.Fatal("footprint crosses solid")
			}
		}
	}
	if !sides[0] || !sides[1] {
		t.Fatal("lost visible side")
	}
	if e = run(floor(.5, 0), box); e.Hidden != 2 || e.Partial != 0 {
		t.Fatal("unseen contained face retained")
	}
	if e = run(floor(.5, 1), box); e.Hidden != 0 || e.Partial != 0 {
		t.Fatal("coplanar face removed")
	}
	box.Indices = box.Indices[:30]
	if e = run(floor(.5, 0), box); e.Hidden != 0 || e.Partial != 0 {
		t.Fatal("open shell treated as sealed")
	}
}
