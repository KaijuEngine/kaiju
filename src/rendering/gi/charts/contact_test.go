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

func contactFixture(t *testing.T, objects []Placement) (Layout, ContactReport) {
	t.Helper()
	l, err := BuildCompact(objects, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r, err := FindContacts(objects, l)
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[[2]uint32]bool)
	check := func(a, b uint32) {
		key := [2]uint32{a, b}
		if a >= b || int(b) >= len(l.FaceChart) || seen[key] {
			t.Fatal("duplicate or invalid pair", key)
		}
		seen[key] = true
	}
	for i := 0; i < len(r.Segments); i += 2 {
		a, b := r.Segments[i], r.Segments[i+1]
		check(a.Face, b.Face)
		if a.Other != b.Face || b.Other != a.Face {
			t.Fatal("unpaired contacts", a, b)
		}
		for _, c := range []Contact{a, b} {
			if c.Chart != l.FaceChart[c.Face] || c.A == c.B {
				t.Fatal("invalid projected contact", c)
			}
			lo, hi := l.Charts[c.Chart].Bounds()
			for _, p := range []matrix.Vec2{c.A, c.B} {
				for k := range 2 {
					if !(p[k] >= lo[k]-.001 && p[k] <= hi[k]+.001) {
						t.Fatal("contact outside chart", c, lo, hi)
					}
				}
			}
		}
	}
	for _, pairs := range [][][2]uint32{r.Coplanar, r.Ambiguous} {
		for _, pair := range pairs {
			check(pair[0], pair[1])
		}
	}
	return l, r
}

func TestSavedContacts(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to the chartcheck.py output directory")
	}
	for _, test := range []struct {
		name  string
		faces int
	}{{"ceramic", 640}, {"textured", 916}, {"nocturne", 36308}} {
		t.Run(test.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, test.name+".json"))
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
			var owners []int
			for i, o := range scene.Objects {
				for j, p := range o.Positions {
					o.Positions[j] = p.Add(o.Translation)
				}
				objects[i] = o.Placement
				for range len(o.Indices) / 3 {
					owners = append(owners, i)
				}
			}
			l, r := contactFixture(t, objects)
			if len(l.FaceChart) != test.faces {
				t.Fatal("wrong fixture size", len(l.FaceChart))
			}
			if test.name == "ceramic" && len(r.Segments)+len(r.Ambiguous)+len(r.Coplanar) != 0 {
				t.Fatal("unexpected contacts on disjoint smooth meshes")
			}
			if test.name != "ceramic" && (len(r.Segments) == 0 || len(r.Coplanar) == 0) {
				t.Fatal("missing contacts or unreported coplanar overlaps")
			}
			perChart := make([]int, len(l.Charts))
			same, touched := 0, 0
			for _, s := range r.Segments {
				if owners[s.Face] == owners[s.Other] {
					same++
				}
				if perChart[s.Chart] == 0 {
					touched++
				}
				perChart[s.Chart]++
			}
			t.Logf("%d faces, %d candidates, %d segment pairs (%d same placement), %d/%d charts touched, max %d segments/chart, %d coplanar pairs, %d ambiguous pairs",
				test.faces, r.Candidates, len(r.Segments)/2, same/2, touched, len(l.Charts), slices.Max(perChart), len(r.Coplanar), len(r.Ambiguous))
		})
	}
}

func TestDividerContacts(t *testing.T) {
	floor := isolationQuad{matrix.Vec3{-1, 0, -1}, matrix.Vec3{-1, 0, 1}, matrix.Vec3{1, 0, -1}}
	for _, phase := range []matrix.Float{.125, .25, .5, .75, .875} {
		x := phase / 4
		wall := isolationQuad{matrix.Vec3{x, 0, -1}, matrix.Vec3{x, 0, 1}, matrix.Vec3{x, 1, -1}}
		for _, parts := range [][]Placement{
			{isolationPlacement(floor), isolationPlacement(wall)},
			{isolationPlacement(floor, wall)},
		} {
			l, r := contactFixture(t, parts)
			if len(r.Segments) != 4 || len(r.Coplanar)+len(r.Ambiguous) != 0 {
				t.Fatalf("missing divider at %g: %+v", x, r)
			}
			for _, c := range r.Segments {
				// The floor diagonal z=x divides the full contact into
				// [x,1] on face 0 and [-1,x] on face 1. Only wall face 2
				// lies on that edge. Face 3 touches at an isolated point.
				f, w := min(c.Face, c.Other), max(c.Face, c.Other)
				lo, hi := x, matrix.Float(1)
				if f == 1 {
					lo, hi = -1, x
				}
				chart := l.Charts[c.Chart]
				if f > 1 || w != 2 || c.A != chart.Texel(matrix.Vec3{x, 0, lo}) || c.B != chart.Texel(matrix.Vec3{x, 0, hi}) {
					t.Fatal("incorrect divider endpoints", c)
				}
			}
		}
	}
}

func TestContactKinds(t *testing.T) {
	triangle := func(a, b, c matrix.Vec3) Placement {
		return Placement{[]matrix.Vec3{a, b, c}, []uint32{0, 1, 2}}
	}
	a, b, c := matrix.Vec3{}, matrix.Vec3{2, 0, 0}, matrix.Vec3{0, 0, 2}
	floor := triangle(a, b, c)
	t.Run("penetration", func(t *testing.T) {
		// Two interior edge crossings, clipped at z=1.5 by the floor.
		wall := triangle(matrix.Vec3{.5, -1, -2}, matrix.Vec3{.5, 1, 2}, matrix.Vec3{.5, -1, 2})
		l, r := contactFixture(t, []Placement{floor, wall})
		if len(r.Segments) != 2 {
			t.Fatal(r)
		}
		for _, s := range r.Segments {
			chart := l.Charts[s.Chart]
			if s.A != chart.Texel(matrix.Vec3{.5, 0, 0}) || s.B != chart.Texel(matrix.Vec3{.5, 0, 1.5}) {
				t.Fatal(s)
			}
		}
	})
	t.Run("shallow_penetration", func(t *testing.T) {
		// The tip extends less than a micrometre through the floor.
		// The intersection is nevertheless 1/8 m long.
		const u = 1.0 / (1 << 21)
		wall := triangle(matrix.Vec3{.5, -u, .5}, matrix.Vec3{.5, 7 * u, 0}, matrix.Vec3{.5, 7 * u, 1})
		l, r := contactFixture(t, []Placement{floor, wall})
		if len(r.Segments) != 2 {
			t.Fatal("shallow intersection lost", r)
		}
		s := r.Segments[0]
		chart := l.Charts[s.Chart]
		if s.A != chart.Texel(matrix.Vec3{.5, 0, 7.0 / 16}) || s.B != chart.Texel(matrix.Vec3{.5, 0, 9.0 / 16}) {
			t.Fatal("incorrect shallow cut", s)
		}
	})
	t.Run("uncertain_plane", func(t *testing.T) {
		wall := triangle(matrix.Vec3{.5, 0, 0}, matrix.Vec3{.5, 0, 1}, matrix.Vec3{.5, .5e-6, 0})
		_, r := contactFixture(t, []Placement{floor, wall})
		if len(r.Segments)+len(r.Coplanar) != 0 || !slices.Equal(r.Ambiguous, [][2]uint32{{0, 1}}) {
			t.Fatal("near-plane ambiguity lost", r)
		}
	})
	t.Run("welded_seam", func(t *testing.T) {
		wall := triangle(b, a, matrix.Vec3{0, 1, 0})
		_, r := contactFixture(t, []Placement{floor, wall})
		if len(r.Segments) != 2 {
			t.Fatal("edge of another placement lost", r)
		}
		joined := Placement{append(slices.Clone(floor.Positions), wall.Positions...), []uint32{0, 1, 2, 3, 4, 5}}
		_, r = contactFixture(t, []Placement{joined})
		if len(r.Segments)+len(r.Coplanar)+len(r.Ambiguous) != 0 {
			t.Fatal("shared edge classified as a cut", r)
		}
		joined.Positions = append(joined.Positions, matrix.Vec3{0, 1, 1})
		joined.Indices = append(joined.Indices, 0, 1, 6)
		_, r = contactFixture(t, []Placement{joined})
		if len(r.Segments) != 6 {
			t.Fatal("non-manifold edge suppressed", r)
		}
	})
	t.Run("coplanar", func(t *testing.T) {
		_, r := contactFixture(t, []Placement{floor, triangle(b, a, c), triangle(b, matrix.Vec3{2, 0, 2}, c)})
		if len(r.Segments)+len(r.Ambiguous) != 0 || !slices.Equal(r.Coplanar, [][2]uint32{{0, 1}}) {
			t.Fatal("wrong overlapping pair", r)
		}
	})
	t.Run("clearance", func(t *testing.T) {
		wall := triangle(matrix.Vec3{.5, .0001, 0}, matrix.Vec3{.5, .0001, 1}, matrix.Vec3{.5, 1, 0})
		_, r := contactFixture(t, []Placement{floor, wall})
		if len(r.Segments)+len(r.Coplanar)+len(r.Ambiguous) != 0 {
			t.Fatal("cut across an opening", r)
		}
	})
	t.Run("budget", func(t *testing.T) {
		objects := slices.Repeat([]Placement{floor}, 364)
		l, err := BuildCompact(objects, 512, 256, 4)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range [][]Placement{objects, objects[:1]} {
			r, err := FindContacts(bad, l)
			if err == nil || len(r.Segments)+len(r.Coplanar)+len(r.Ambiguous)+r.Candidates != 0 {
				t.Fatal("expected failure without partial results")
			}
		}
	})
}
