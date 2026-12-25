// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func splitQuad() Placement {
	return Placement{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 0, 0}, {1, 1, 0}, {0, 1, 0}}, []uint32{0, 1, 2, 3, 4, 5}}
}

func TestSharedProjectionEndpoint(t *testing.T) {
	// A long diagonal with a large exponent difference between endpoints.
	// Both orientations must agree on the shared edge without an epsilon.
	p, q := matrix.Vec2{-.0015, -10.002598}, matrix.Vec2{-1.234567e-11, -10.076537}
	a := [3]matrix.Vec2{p, q, {-.038268, -10.066282}}
	b := [3]matrix.Vec2{p, {-1.234567e-11, -10.003}, q}
	if !separated(a, b) || !separated(b, a) {
		t.Fatal("shared endpoints reported as an interior overlap")
	}
	b[1] = a[2]
	if separated(a, b) || separated(b, a) {
		t.Fatal("coincident interiors passed as a shared edge")
	}
}

func TestAddressIdentity(t *testing.T) {
	m := splitQuad()
	back := splitQuad()
	back.Indices = []uint32{0, 1, 2, 3, 5, 4}
	parts := []Placement{m, m, back}
	a, err := Build(parts, 12, 12, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.FaceChart, []uint32{0, 0, 1, 1, 2, 3}) {
		t.Fatal(a)
	}
	c := a.Charts[0]
	if c.Texel(m.Positions[0]) != (matrix.Vec2{matrix.Float(c.X) + .5, matrix.Float(c.Y) + .5}) ||
		c.Texel(m.Positions[2]) != (matrix.Vec2{matrix.Float(c.X) + 3.5, matrix.Float(c.Y) + 3.5}) {
		t.Fatal(c)
	}
	checkLayout(t, a, parts, 12, 12)
	for range 20 {
		b, err := Build(parts, 12, 12, 3)
		if err != nil || !reflect.DeepEqual(a, b) {
			t.Fatal(b, err)
		}
	}
}

func TestNonManifold(t *testing.T) {
	m := splitQuad()
	m.Indices = append(m.Indices, 3, 4, 5)
	a, err := Build([]Placement{m}, 32, 32, 4)
	if err != nil || len(a.Charts) != 3 {
		t.Fatal(a, err)
	}
	// Force one label to exercise the narrow-phase test for hidden folds.
	m.Positions = append(m.Positions, matrix.Vec3{.2, .1, 1}, matrix.Vec3{.8, .1, 1}, matrix.Vec3{.8, .4, 1})
	m.Indices = []uint32{0, 1, 2, 6, 7, 8}
	if checkProjection(m, []uint32{0, 0}, []Chart{{axis: 2}}) == nil {
		t.Fatal("accepted projected overlap")
	}
}

func TestRefusePartialLayout(t *testing.T) {
	m := splitQuad()
	bad := splitQuad()
	bad.Positions[1][0] = matrix.Float(math.NaN())
	for _, p := range []Placement{bad, {}, {m.Positions, []uint32{0, 1, 2, 3}}, {m.Positions, []uint32{0, 1, 99}}, {m.Positions, []uint32{0, 1, 3}}, {make([]matrix.Vec3, 3*65536), m.Indices}, {m.Positions, make([]uint32, 3*65536)}} {
		a, err := Build([]Placement{m, p}, 32, 32, 1)
		if err == nil || !reflect.DeepEqual(a, Layout{}) {
			t.Fatal("published invalid mesh")
		}
	}
	for _, d := range []matrix.Float{0, -1, matrix.Float(math.NaN()), matrix.Float(math.Inf(1)), 2, 10} {
		if _, err := Build([]Placement{m}, 4, 4, d); err == nil {
			t.Fatal(d)
		}
	}
}

func checkLayout(t *testing.T, l Layout, parts []Placement, w, h int) {
	t.Helper()
	grid := make([]bool, w*h)
	g := l.Gutter
	padded, interior, tiny, largest := 0, 0, 0, 0
	for _, c := range l.Charts {
		if c.X < g || c.Y < g || c.X+c.Width+g > w || c.Y+c.Height+g > h || c.Width < 2 || c.Height < 2 {
			t.Fatal(c)
		}
		if g == 0 {
			lo, hi := c.Bounds()
			for k, dim := range []int{w, h} {
				start, end := c.X, c.X+c.Width-1
				if k == 1 {
					start, end = c.Y, c.Y+c.Height-1
				}
				for _, v := range []matrix.Float{lo[k] - .0625, hi[k] + .0625, lo[k], hi[k]} {
					u := min(hi[k], max(lo[k], v)) / matrix.Float(dim)
					f := float64(u)*float64(dim) - .5
					if int(math.Floor(f)) < start || int(math.Ceil(f)) > end {
						t.Fatal("cross-chart tap", c, v)
					}
				}
			}
		}
		if c.Width*c.Height == 4 {
			tiny++
		}
		largest = max(largest, c.Width*c.Height)
		interior += c.Width * c.Height
		for y := c.Y - g; y < c.Y+c.Height+g; y++ {
			for x := c.X - g; x < c.X+c.Width+g; x++ {
				if grid[y*w+x] {
					t.Fatal("chart collision", x, y)
				}
				grid[y*w+x] = true
				padded++
			}
		}
	}
	t.Logf("%d faces, %d charts (%d minimum, largest %d), %d interior, %d guard, %d padded", len(l.FaceChart), len(l.Charts), tiny, largest, interior, padded-interior, padded)
	face := 0
	seen := make(map[uint32]int)
	for obj, m := range parts {
		for i := 0; i < len(m.Indices); i += 3 {
			id := l.FaceChart[face]
			if previous, ok := seen[id]; ok && previous != obj {
				t.Fatal("shared address")
			}
			seen[id] = obj
			c := l.Charts[id]
			var v [3]matrix.Vec2
			for j, idx := range m.Indices[i : i+3] {
				p := c.Texel(m.Positions[idx])
				v[j] = p
				if !(p[0] >= matrix.Float(c.X)+.499 && p[0] <= matrix.Float(c.X+c.Width)-.499 && p[1] >= matrix.Float(c.Y)+.499 && p[1] <= matrix.Float(c.Y+c.Height)-.499) {
					t.Fatal(face, p, c)
				}
			}
			x, y := v[1].Subtract(v[0]), v[2].Subtract(v[0])
			area := x[0]*y[1] - x[1]*y[0]
			if area == 0 || (area < 0) != (c.axis >= 3) {
				t.Fatal("mapped winding lost", face, v)
			}
			face++
		}
	}
	if face != len(l.FaceChart) || len(seen) != len(l.Charts) {
		t.Fatal("incomplete coverage")
	}
}

// Generate inputs with tools/gi-production/verify/chartcheck.py.
func TestSavedMeshes(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to the fixture directory")
	}
	for _, name := range []string{"ceramic", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var s struct {
				Objects []struct {
					Placement
					Translation matrix.Vec3
				}
			}
			if err = json.Unmarshal(data, &s); err != nil {
				t.Fatal(err)
			}
			parts := make([]Placement, len(s.Objects))
			for i, m := range s.Objects {
				for j, p := range m.Positions {
					m.Positions[j] = p.Add(m.Translation)
				}
				parts[i] = m.Placement
			}
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				// Size the rejected layout without changing the acceptance limit.
				if probe, e := BuildCompact(parts, 2048, 2048, 4); e == nil {
					checkLayout(t, probe, parts, 2048, 2048)
				}
				t.Fatal(err)
			}
			checkLayout(t, l, parts, 512, 256)
			checkSavedCells(t, l, parts)
			compareDomains(t, parts, l)
			checkLocalSupport(t, parts, l)
			checkFootprints(t, l, parts, checkExterior(t, parts, l), name)
		})
	}
}
