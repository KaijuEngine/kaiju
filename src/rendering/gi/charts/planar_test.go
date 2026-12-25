// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func checkPlanarMates(t *testing.T, parts []Placement, want ...uint32) {
	t.Helper()
	l, err := BuildCompact(parts, 128, 128, 4)
	if err != nil {
		t.Fatal(err)
	}
	got, err := PlanarMates(parts, l)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got mates %v, want %v: %v", got, want, err)
	}
}

func TestPlanarMates(t *testing.T) {
	// Shared geometry with split attribute indices, all six signed axes.
	for k := range 3 {
		m := splitQuad()
		for i, p := range m.Positions {
			m.Positions[i] = matrix.Vec3{}
			m.Positions[i][(k+1)%3] = p[0]
			m.Positions[i][(k+2)%3] = p[1]
		}
		checkPlanarMates(t, []Placement{m, m}, 2, 1, 4, 3)
		m.Indices = []uint32{2, 1, 0, 5, 4, 3}
		checkPlanarMates(t, []Placement{m}, 2, 1)
	}
	// First-longest tie on a 5-unit edge of each incident triangle.
	q := Placement{Positions: []matrix.Vec3{{0, 0, 0}, {5, 0, 0}, {3, 4, 0}, {2, -4, 0}}, Indices: []uint32{0, 1, 2, 1, 0, 3}}
	checkPlanarMates(t, []Placement{q}, 2, 1)
	q.Indices = []uint32{2, 0, 1, 1, 0, 3}
	checkPlanarMates(t, []Placement{q}, 0, 0)
	q.Indices = []uint32{0, 1, 2, 1, 0, 3}
	q.Positions[3][1] = -5
	checkPlanarMates(t, []Placement{q}, 0, 0)
}

func TestPlanarMatesStrictPlane(t *testing.T) {
	// The joint is exactly on z=x/4+y/2. The sub-ulp deflection of
	// one corner disappears when subtracted from a unit-scale height
	// even in FP64, but cannot pass the exact plane predicate.
	q := Placement{Positions: []matrix.Vec3{{1, 1, .75}, {-1, 0, -.25}, {0, 0, 0}, {0, 1, .5}}, Indices: []uint32{0, 1, 2, 1, 0, 3}}
	checkPlanarMates(t, []Placement{q}, 2, 1)
	q.Positions[2][2] = 0x1p-70
	checkPlanarMates(t, []Placement{q}, 0, 0)
	q.Positions[2][2] = .01
	checkPlanarMates(t, []Placement{q}, 0, 0)
	q = Placement{Positions: []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, 1e-6, 0}, {.5, -1e-6, 0}}, Indices: []uint32{0, 1, 2, 1, 0, 3}}
	checkPlanarMates(t, []Placement{q}, 0, 0)
	// Both opposite corners lie on the same side of the diagonal.
	if planarJoint(matrix.Vec3{}, matrix.Vec3{1, 0, 0}, matrix.Vec3{.5, .5, 0}, matrix.Vec3{.5, .25, 0}, 2) {
		t.Fatal("accepted concave or folded join")
	}
}

func TestPlanarMatesManifold(t *testing.T) {
	m := splitQuad()
	// A reversed duplicate, repeated use or a third face has no unique
	// opposite neighbor even if two of the faces alone would join.
	for _, indices := range [][]uint32{{0, 1, 2, 2, 1, 0}, {0, 1, 2, 0, 1, 2}, {0, 1, 2, 3, 4, 5, 0, 1, 2}, {0, 1, 2, 3, 4, 5, 4, 3, 6}} {
		q := m
		q.Positions = append(q.Positions, matrix.Vec3{0, 1, 1})
		q.Indices = indices
		checkPlanarMates(t, []Placement{q}, make([]uint32, len(indices)/3)...)
	}
	// A reversed wall a fraction of a micron behind the original
	// retains its own diagonal. No tolerance weld across the two planes.
	q := splitQuad()
	for _, p := range m.Positions {
		p[2] = 0x1p-24
		q.Positions = append(q.Positions, p)
	}
	q.Indices = append(q.Indices, 8, 7, 6, 11, 10, 9)
	checkPlanarMates(t, []Placement{q}, 2, 1, 4, 3)
	// Even exact matching endpoints never join distinct placements.
	checkPlanarMates(t, []Placement{{m.Positions, m.Indices[:3]}, {m.Positions, m.Indices[3:]}}, 0, 0)
	q = splitQuad()
	q.Positions[3][2] = 0x1p-24
	q.Positions[4][2] = 0x1p-24
	checkPlanarMates(t, []Placement{q}, 0, 0)
}

func TestPlanarMatesInput(t *testing.T) {
	parts := []Placement{splitQuad()}
	l, err := BuildCompact(parts, 128, 128, 4)
	if err != nil {
		t.Fatal(err)
	}
	l.Charts = append(l.Charts, l.Charts[0])
	l.FaceChart[1] = 1
	got, err := PlanarMates(parts, l)
	if err != nil || !slices.Equal(got, []uint32{0, 0}) {
		t.Fatal("merged different charts", got, err)
	}
	parts[0].Indices[1] = 99
	if got, err := PlanarMates(parts, l); err == nil || got != nil {
		t.Fatal("accepted malformed input")
	}
}

func TestPlanarMatesSaved(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT for public FP32 inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		parts := visibleParts(t, dir, name)
		l, err := BuildCompact(parts, 512, 256, 4)
		if err != nil {
			t.Fatal(err)
		}
		mates, err := PlanarMates(parts, l)
		if err != nil {
			t.Fatal(err)
		}
		faces, err := contactGeometry(parts, l)
		if err != nil {
			t.Fatal(err)
		}
		paired := 0
		for i, id := range mates {
			if id == 0 {
				continue
			}
			f, g := faces[i], faces[id-1]
			k, j := planarLongest(f), planarLongest(g)
			if mates[id-1] != uint32(i+1) || f.neighbor[k] != id || l.FaceChart[i] != l.FaceChart[id-1] ||
				newPrimitiveAddress(f).o != f.p[k] || solidOrientation(f.p, g.p[(j+2)%3]) != 0 {
				t.Fatal(name, "invalid pair", i, id)
			}
			paired++
		}
		t.Logf("%s: %d pairs, %d/%d faces", name, paired/2, paired, len(faces))
	}
}
