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

func solidCube() Placement {
	return Placement{
		Positions: []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {1, 1, 0}, {0, 0, 1}, {1, 0, 1}, {0, 1, 1}, {1, 1, 1}},
		Indices:   []uint32{0, 2, 3, 0, 3, 1, 4, 5, 7, 4, 7, 6, 0, 4, 6, 0, 6, 2, 1, 3, 7, 1, 7, 5, 0, 1, 5, 0, 5, 4, 2, 6, 7, 2, 7, 3},
	}
}

func TestSolidOwnership(t *testing.T) {
	cube := solidCube()
	// Two separate solids in one mesh with split vertex attributes. A
	// second instance at the same position must have its own classification.
	var pair Placement
	for _, id := range cube.Indices {
		for _, x := range []matrix.Float{0, 3} {
			pair.Positions = append(pair.Positions, cube.Positions[id].Add(matrix.Vec3{x, 0, 0}))
		}
	}
	for k := 0; k < len(pair.Positions); k += 6 {
		i := uint32(k)
		pair.Indices = append(pair.Indices, i, i+2, i+4, i+1, i+3, i+5)
	}
	parts := []Placement{pair, pair}
	s, owner, err := Solids(parts)
	if err != nil || len(s) != 4 || len(owner) != 48 {
		t.Fatal(s, owner, err)
	}
	for i, shell := range s {
		if len(shell.Faces) != 12 || !shell.Closed || !shell.Convex || shell.Uncertain {
			t.Fatal(shell)
		}
		for _, f := range shell.Faces {
			if i != int(f)/24*2+int(f)%2 || owner[f] != i {
				t.Fatal("wrong owner", f, i)
			}
		}
	}
	a, b, err := Solids(parts)
	if err != nil || !reflect.DeepEqual(s, a) || !reflect.DeepEqual(owner, b) {
		t.Fatal("unstable components")
	}
}

func TestSolidCertification(t *testing.T) {
	single := func(p Placement, closed, convex, uncertain bool) {
		t.Helper()
		s, _, err := Solids([]Placement{p})
		if err != nil || len(s) != 1 || s[0].Closed != closed || s[0].Convex != convex || s[0].Uncertain != uncertain {
			t.Fatalf("want closed=%v convex=%v uncertain=%v, got %+v (%v)", closed, convex, uncertain, s, err)
		}
	}
	m := solidCube()
	single(m, true, true, false)
	for i := 0; i < len(m.Indices); i += 3 {
		m.Indices[i], m.Indices[i+1] = m.Indices[i+1], m.Indices[i]
	}
	single(m, true, false, false) // Consistently reversed.
	m = solidCube()
	m.Indices = m.Indices[:len(m.Indices)-3]
	single(m, false, false, false)
	m = solidCube()
	m.Positions[7][2] = .5
	single(m, true, false, false)
	m.Positions[7][2] = 1 - 1.0/(1<<23)
	single(m, true, false, true)
	m = solidCube()
	for i, p := range m.Positions {
		m.Positions[i][2] += p[0] + p[1]
	}
	single(m, true, true, false) // exact oblique coplanarity
	for i := range m.Positions {
		m.Positions[i][2] = matrix.Float(i/4) * 1e-7
	}
	single(m, true, false, true)
}

func TestSolidNonManifold(t *testing.T) {
	for _, duplicate := range []bool{true, false} {
		m := solidCube()
		if duplicate {
			m.Indices = append(m.Indices, m.Indices[:3]...)
		} else {
			m.Indices[0], m.Indices[1] = m.Indices[1], m.Indices[0]
		}
		s, _, err := Solids([]Placement{m})
		if err != nil || len(s) == 0 {
			t.Fatal(err)
		}
		for _, shell := range s {
			if shell.Closed || shell.Convex {
				t.Fatal("invalid shell certified", shell)
			}
		}
	}
	// Identify opposite corners without a common edge. Every edge is
	// paired, but the pinched corner has two disconnected fans.
	m := solidCube()
	m.Indices = []uint32{
		0, 2, 1, 1, 2, 3, 4, 5, 6, 6, 5, 7,
		0, 4, 2, 2, 4, 6, 1, 3, 5, 5, 3, 7,
		0, 1, 4, 4, 1, 5, 2, 6, 3, 3, 6, 7,
	}
	m.Positions[7] = m.Positions[0]
	s, _, err := Solids([]Placement{m})
	if err != nil || len(s) != 1 || s[0].Closed || s[0].Convex {
		t.Fatal("pinch", s, err)
	}
}

func TestSolidFailure(t *testing.T) {
	m := solidCube()
	invalid := solidCube()
	invalid.Positions[0][0] = matrix.Float(math.NaN())
	for _, p := range []Placement{invalid, {}, {m.Positions, []uint32{1, 2}}, {m.Positions, []uint32{1, 2, 8}}, {m.Positions, []uint32{0, 1, 1}}} {
		if s, o, err := Solids([]Placement{m, p}); err == nil || s != nil || o != nil {
			t.Fatal("invalid geometry accepted", err)
		}
	}
	for i, p := range m.Positions {
		m.Positions[i][2] += p[0] + p[1]
	}
	for _, budget := range [][2]int{{95, 100}, {96, 0}} {
		if s, o, err := classifySolids([]Placement{m}, budget[0], budget[1]); err == nil || s != nil || o != nil {
			t.Fatal("partial results on overflow")
		}
	}
}

func TestSolidsSaved(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to chartcheck.py outputs")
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
			var parts []Placement
			total := 0
			for _, obj := range scene.Objects {
				for i, p := range obj.Positions {
					obj.Positions[i] = p.Add(obj.Translation)
				}
				parts = append(parts, obj.Placement)
				total += len(obj.Indices) / 3
			}
			s, ids, err := Solids(parts)
			if err != nil || len(ids) != total {
				t.Fatal(err)
			}
			closed, convex, uncertain, certified := 0, 0, 0, 0
			seen := make([]bool, total)
			for i, v := range s {
				if v.Closed {
					closed++
				}
				if v.Convex {
					if !v.Closed || v.Uncertain {
						t.Fatal("false certification")
					}
					convex++
					certified += len(v.Faces)
				}
				if v.Uncertain {
					uncertain++
				}
				for _, f := range v.Faces {
					if ids[f] != i || seen[f] {
						t.Fatal("owner collision", i, f)
					}
					seen[f] = true
				}
			}
			for _, ok := range seen {
				if !ok {
					t.Fatal("missing face")
				}
			}
			t.Logf("%d shells, %d closed, %d convex, %d uncertain, %d/%d certified faces", len(s), closed, convex, uncertain, certified, total)
			// Translation in the build's position precision moves fifteen
			// near-concave shells across the one-micrometre uncertainty
			// threshold. None is eligible to subtract in either precision.
			near := 70
			if matrix.FloatBits == 64 {
				near = 85
			}
			want := map[string][5]int{
				"ceramic":  {2, 2, 0, 0, 0},
				"textured": {25, 25, 23, 0, 276},
				"nocturne": {1250, 1242, 1125, near, 20420},
			}
			if [5]int{len(s), closed, convex, uncertain, certified} != want[name] {
				t.Fatal("saved geometry shell classification changed")
			}
		})
	}
}
