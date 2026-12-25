// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/incident"
)

func visibleGuardFixture(t *testing.T, objects []charts.Placement) ([]incident.Triangle, []MaterialFace, []uint32) {
	t.Helper()
	if matrix.FloatBits != 32 {
		t.Skip("visible shader requires FP32")
	}
	l, err := charts.BuildCompact(objects, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	guards, err := charts.PackGuards(objects, l)
	if err != nil {
		t.Fatal(err)
	}
	var faces []incident.Triangle
	var mats []MaterialFace
	mat := ConstantFace(matrix.Vec3{.6, .3, .2}, matrix.Vec3{})
	for _, o := range objects {
		for i := 0; i < len(o.Indices); i += 3 {
			var f incident.Triangle
			for j := range f.P {
				f.P[j] = o.Positions[o.Indices[i+j]]
			}
			faces = append(faces, f)
			mats = append(mats, mat)
		}
	}
	if _, _, err := PrepareVisible(faces, mats, guards, 1280, 720, 256); err != nil {
		t.Fatal(err)
	}
	return faces, mats, guards
}

func TestVisibleGuardRows(t *testing.T) {
	triangle := func(p ...matrix.Vec3) charts.Placement {
		return charts.Placement{Positions: p, Indices: []uint32{0, 1, 2}}
	}
	floor := triangle(matrix.Vec3{}, matrix.Vec3{0, 0, 1}, matrix.Vec3{1, 0, 0})
	items := []charts.Placement{floor}
	for i := range 17 {
		x := matrix.Float(i+1) / 34
		items = append(items, triangle(matrix.Vec3{x, -.125, .1}, matrix.Vec3{x, .125, .1}, matrix.Vec3{x, .125, .4}))
	}
	f, m, g := visibleGuardFixture(t, items)
	r := int(g[1])
	c := int(g[r+1])
	if g[r] != 17 || c != 1+len(f) {
		t.Fatal("expected two whole blocks and one partial block")
	}
	reject := func(w []uint32) {
		t.Helper()
		if v, p, err := PrepareVisible(f, m, w, 1280, 720, 256); err == nil || v != nil || p != nil {
			t.Fatal("accepted corrupt guard section")
		}
	}
	for end := range len(g) {
		reject(g[:end])
	}
	reject(append(slices.Clone(g), 0))
	reject(make([]uint32, (1<<20)+1))
	for _, tc := range []struct {
		name string
		at   int
		word uint32
	}{
		{"count", 0, math.MaxUint32}, {"count mismatch", 0, uint32(len(f) - 1)},
		{"row wrap", 1, math.MaxUint32}, {"row table", 1, 1}, {"alias", 2, g[1]}, {"row gap", 2, g[2] + 1},
		{"empty row", r, 0}, {"huge row", r, 0xffffffff}, {"oversize row", r, 2049},
		{"chart wrap", r + 1, math.MaxUint32}, {"chart in table", r + 1, 1}, {"misaligned chart", r + 1, uint32(c + 1)},
		{"unreferenced chart", r + 1, uint32(c + 5)}, {"row as transform", r + 1, uint32(r)},
		{"x offset", c, g[c] | 511}, {"y offset", c, g[c] | 511<<10},
		{"bad axis", c, g[c] | 3<<20}, {"wrong axis", c, g[c] & 0xfffff},
		{"NaN origin", c + 1, math.Float32bits(float32(math.NaN()))}, {"infinite origin", c + 2, 0x7f800000},
		{"negative scale", c + 3, math.Float32bits(-1)}, {"zero scale", c + 4, 0},
		{"infinite scale", c + 4, 0x7f800000}, {"outside atlas", c + 4, math.Float32bits(1024)},
		{"lower bound", r + 2, g[r+2] ^ 1}, {"upper bound", r + 3, g[r+3] ^ 1},
		{"partial block", r + 2 + 2*26, g[r+2+2*26] ^ 1}, {"coordinate", r + 4, 0xffffffff},
		{"short cut coordinate", int(g[2]) + 2, 0xffffffff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := slices.Clone(g)
			if w[tc.at] == tc.word {
				t.Fatal("ineffective mutation")
			}
			w[tc.at] = tc.word
			reject(w)
		})
	}
}

func TestVisibleGuardPrisms(t *testing.T) {
	p := charts.Placement{Positions: []matrix.Vec3{{0, 0, 0}, {0, 0, 1}, {1, 0, 0}}, Indices: []uint32{0, 1, 2}}
	f, m, w := visibleGuardFixture(t, []charts.Placement{p, p, p, p})
	a := int(w[1])
	if w[a] != 3<<16 {
		t.Fatal("expected three overlapping prisms")
	}
	for name, mutate := range map[string]func([]uint32){
		"invalid low":     func(g []uint32) { g[a+1] |= 65535 },
		"invalid high":    func(g []uint32) { g[a+1] |= 65535 << 16 },
		"self":            func(g []uint32) { g[a+1] &= 65535 << 16 },
		"duplicate":       func(g []uint32) { g[a+1] = (g[a+1] & 65535) * 65537 },
		"nonzero padding": func(g []uint32) { g[a+2] |= 1 << 16 },
		"truncated":       func(g []uint32) { g[w[4]] = 4 << 16 },
	} {
		t.Run(name, func(t *testing.T) {
			g := slices.Clone(w)
			mutate(g)
			if _, _, err := PrepareVisible(f, m, g, 1, 1, 4); err == nil {
				t.Fatal("accepted corrupt prism IDs")
			}
		})
	}
	// Correct counts and range, but 2 references 1 instead of 3.
	if validVisibleGuards(f, []uint32{4, 5, 7, 9, 11, 1 << 16, 1, 1 << 16, 0, 1 << 16, 1, 1 << 16, 2}) {
		t.Fatal("accepted nonreciprocal prism pair")
	}
}

func TestVisibleGuardLimits(t *testing.T) {
	// The last possible face ID is a valid prism, including in the high
	// half-word. A maximum-length row must not truncate it to a sentinel.
	const n = 65536
	faces := make([]incident.Triangle, n)
	makeRows := func(count int) []uint32 {
		w := make([]uint32, n+1)
		w[0] = n
		w[1] = uint32(len(w))
		w = append(w, uint32(count)<<16)
		for i := 0; i < count; i += 2 {
			pair := uint32(n - count + i)
			if i+1 < count {
				pair |= (pair + 1) << 16
			}
			w = append(w, pair)
		}
		for i := n - count; i < n; i++ {
			w[1+i] = uint32(len(w))
			w = append(w, 1<<16, 0)
		}
		return w
	}
	w := makeRows(2048)
	if !validVisibleGuards(faces, w) || validVisibleGuards(faces, makeRows(2049)) {
		t.Fatal("incorrect packed row or face limit")
	}
	w[n] = math.MaxUint32
	if validVisibleGuards(faces, w) {
		t.Fatal("accepted wrapped last row offset")
	}
}

func TestVisibleGuardSaved(t *testing.T) {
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
					Positions   []matrix.Vec3
					Indices     []uint32
					Translation matrix.Vec3
				}
			}
			if err = json.Unmarshal(data, &scene); err != nil {
				t.Fatal(err)
			}
			objects := make([]charts.Placement, len(scene.Objects))
			for i, o := range scene.Objects {
				for j := range o.Positions {
					o.Positions[j] = o.Positions[j].Add(o.Translation)
				}
				objects[i] = charts.Placement{Positions: o.Positions, Indices: o.Indices}
			}
			f, _, g := visibleGuardFixture(t, objects)
			t.Logf("%d faces, %d guard words", len(f), len(g))
		})
	}
}
