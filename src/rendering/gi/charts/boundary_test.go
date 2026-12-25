// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestBoundariesWinding(t *testing.T) {
	// Each triangle has its own vertex IDs. Duplicate placements must
	// cancel their own diagonals without losing either outside perimeter.
	back := splitQuad()
	back.Indices = []uint32{2, 1, 0, 5, 4, 3}
	objects := []Placement{splitQuad(), splitQuad(), back}
	for _, build := range []func([]Placement, int, int, matrix.Float) (Layout, error){Build, BuildCompact} {
		l, err := build(objects, 32, 32, 4)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Boundaries(objects, l)
		if err != nil {
			t.Fatal(err)
		}
		var want []Contact
		for id, m := range objects {
			c := l.Charts[id]
			segments := [4][2]int{{0, 1}, {1, 2}, {4, 5}, {5, 3}}
			if id == 2 {
				segments = [4][2]int{{2, 1}, {1, 0}, {5, 4}, {3, 5}}
			}
			for _, pair := range segments {
				i, j := pair[0], pair[1]
				want = append(want, Contact{uint32(id), uint32(2*id + i/3), ^uint32(0),
					c.Texel(m.Positions[i]), c.Texel(m.Positions[j])})
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestBoundariesConcavity(t *testing.T) {
	floor := func(x0, x1, z0, z1 matrix.Float) isolationQuad {
		return isolationQuad{matrix.Vec3{x0, 0, z0}, matrix.Vec3{x0, 0, z1}, matrix.Vec3{x1, 0, z0}}
	}
	// Same sub-texel opening as TestBilinearIsolation. Both rims must
	// remain in the single connected chart, with opposite orientations.
	const left, right = .125 - 1.0/64, .125 + 1.0/64
	u := isolationPlacement(floor(-1, left, -.5, 1), floor(right, 1, -.5, 1),
		floor(-1, left, -1, -.5), floor(left, right, -1, -.5), floor(right, 1, -1, -.5))
	objects := []Placement{u}
	l, err := BuildCompact(objects, 512, 256, 4)
	if err != nil || len(l.Charts) != 1 {
		t.Fatal(l, err)
	}
	edges, err := Boundaries(objects, l)
	if err != nil || len(edges) != 12 {
		t.Fatal(edges, err)
	}
	at := func(x, z matrix.Float) matrix.Vec2 { return l.Charts[0].Texel(matrix.Vec3{x, 0, z}) }
	for _, want := range []Contact{
		{0, 1, ^uint32(0), at(left, 1), at(left, -.5)},
		{0, 2, ^uint32(0), at(right, -.5), at(right, 1)},
		{0, 6, ^uint32(0), at(left, -.5), at(right, -.5)},
	} {
		if !slices.Contains(edges, want) {
			t.Fatalf("missing oriented inner edge %v", want)
		}
	}
	// Close the ends around a hole. Boundary area must subtract it.
	var ring []isolationQuad
	for x := range 3 {
		for z := range 3 {
			if x != 1 || z != 1 {
				ring = append(ring, floor(matrix.Float(x), matrix.Float(x+1), matrix.Float(z), matrix.Float(z+1)))
			}
		}
	}
	objects = []Placement{isolationPlacement(ring...)}
	l, err = BuildCompact(objects, 32, 32, 1)
	if err != nil || len(l.Charts) != 1 {
		t.Fatal(l, err)
	}
	edges, err = Boundaries(objects, l)
	if err != nil || len(edges) != 16 {
		t.Fatal(edges, err)
	}
	var twiceArea matrix.Float
	for _, e := range edges {
		twiceArea += e.A[0]*e.B[1] - e.B[0]*e.A[1]
	}
	if twiceArea != 16 {
		t.Fatalf("signed ring area %g", twiceArea/2)
	}
}

func TestBoundariesRejectPartial(t *testing.T) {
	objects := []Placement{splitQuad(), splitQuad()}
	l, err := BuildCompact(objects, 32, 32, 4)
	if err != nil {
		t.Fatal(err)
	}
	objects[1].Indices[4] = 99
	if got, err := Boundaries(objects, l); err == nil || got != nil {
		t.Fatal("returned a partial boundary", got)
	}
	l.FaceChart = make([]uint32, 65537)
	if got, err := Boundaries(objects, l); err == nil || got != nil {
		t.Fatal("accepted over-budget layout")
	}
}

func TestSavedBoundaries(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to the chartcheck.py output directory")
	}
	for _, name := range []string{"ceramic", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var scene struct {
				Objects []struct {
					Placement
					Translation matrix.Vec3
				}
			}
			if err := json.Unmarshal(data, &scene); err != nil {
				t.Fatal(err)
			}
			objects := make([]Placement, len(scene.Objects))
			for i, m := range scene.Objects {
				for j, p := range m.Positions {
					m.Positions[j] = p.Add(m.Translation)
				}
				objects[i] = m.Placement
			}
			l, err := BuildCompact(objects, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Boundaries(objects, l)
			if err != nil {
				t.Fatal(err)
			}
			// Independent directed-edge census in projected coordinates.
			corners, err := Addresses(objects, l, 512, 256)
			if err != nil {
				t.Fatal(err)
			}
			type edgeKey struct{ a, b Address }
			count := make(map[edgeKey]int)
			for i, a := range corners {
				count[edgeKey{a, corners[i-i%3+(i+1)%3]}]++
			}
			n := 0
			for i, a := range corners {
				b := corners[i-i%3+(i+1)%3]
				if count[edgeKey{a, b}] == 1 && count[edgeKey{b, a}] == 1 {
					continue
				}
				want := Contact{a.Chart, uint32(i / 3), ^uint32(0), a.Texel, b.Texel}
				if n >= len(got) || got[n] != want {
					t.Fatalf("expected edge %d to be %v", n, want)
				}
				n++
			}
			if n == 0 || n != len(got) {
				t.Fatalf("got %d, expected %d boundaries", len(got), n)
			}
			t.Logf("%d faces, %d charts, %d boundary edges", len(l.FaceChart), len(l.Charts), n)
		})
	}
}
