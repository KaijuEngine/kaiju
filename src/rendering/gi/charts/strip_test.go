// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
)

func TestStripMapping(t *testing.T) {
	for _, cuts := range [][]Cut{
		{{matrix.Vec2{0, .375}, matrix.Vec2{1, .375}}},
		{{matrix.Vec2{.125, 0}, matrix.Vec2{.5, 1}}},
		{{matrix.Vec2{0, .75}, matrix.Vec2{1, .5}}, {matrix.Vec2{1, .625}, matrix.Vec2{0, .875}}},
		{{matrix.Vec2{0, 0}, matrix.Vec2{1, 1}}},
	} {
		s, ok := NewStrip(cuts)
		if !ok {
			t.Fatalf("unsupported strip %v", cuts)
		}
		for side := range 2 {
			for x := range 33 {
				for y := range 32 {
					uv := matrix.Vec2{matrix.Float(x) / 32, matrix.Float(y) / 32}
					p := s.Point(side, uv)
					if s.Point(side, matrix.Vec2{uv[0], 1}) == s.Point(side, matrix.Vec2{uv[0], 0}) {
						continue
					}
					which, r, ok := s.Locate(p)
					if !ok || which != side || matrix.Abs(r[0]-uv[0]) > 1e-5 || matrix.Abs(r[1]-uv[1]) > 1e-5 {
						t.Fatalf("lost %v on side %d: %v -> %d %v", uv, side, p, which, r)
					}
					var pos matrix.Vec2
					for k := range 4 {
						corner := matrix.Vec2{matrix.Float(k & 1), matrix.Float(k >> 1)}
						w := (1 - matrix.Abs(r[0]-corner[0])) * (1 - matrix.Abs(r[1]-corner[1]))
						pos = pos.Add(s.Point(side, corner).Scale(w))
					}
					if matrix.Abs(pos[0]-p[0]) > 1e-6 || matrix.Abs(pos[1]-p[1]) > 1e-6 {
						t.Fatal("affine signal displaced")
					}
				}
			}
		}
	}
	for _, c := range []Cut{{matrix.Vec2{0, .5}, matrix.Vec2{.75, .5}}, {matrix.Vec2{.25, 0}, matrix.Vec2{1, .5}}} {
		if _, ok := NewStrip([]Cut{c}); ok {
			t.Fatal("accepted partial or adjacent edge cut")
		}
	}
}

func TestStripEmitter(t *testing.T) {
	for _, sealed := range []bool{false, true} {
		var den, num, total, leak, peak float64
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			cut := phase / 32
			parts, faces, q := worldEmitter(cut, sealed)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			contacts, err := FindContacts(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			cells, err := Footprints(l, contacts.Segments)
			if err != nil {
				t.Fatal(err)
			}
			c := l.Charts[0]
			ref, err := chartref.EvaluateEmissive(faces, nil, nil, worldEmission, q, 16384, 71)
			if err != nil {
				t.Fatal(err)
			}
			var taps []chartref.Query
			var weights []float64
			for _, r := range q {
				p := c.Texel(r.Position).Subtract(matrix.Vec2{.5, .5})
				cell := Cell{0, int(p[0]), int(p[1])}
				origin := matrix.Vec2{matrix.Float(cell.X), matrix.Float(cell.Y)}
				u := p.Subtract(origin)
				strip, ok := NewStrip(cells[cell])
				side := 0
				if len(cells[cell]) != 0 {
					if !ok {
						t.Fatalf("unrecognized contact %v", cells[cell])
					}
					side, u, ok = strip.Locate(u)
					if !ok {
						t.Fatal("ambiguous side")
					}
				}
				for k := range 4 {
					v := matrix.Vec2{matrix.Float(k & 1), matrix.Float(k >> 1)}
					weights = append(weights, float64((1-matrix.Abs(v[0]-u[0]))*(1-matrix.Abs(v[1]-u[1]))))
					if ok {
						if v[1] == 1 {
							v[1] -= .0005
						}
						v = strip.Point(side, v)
					}
					var w matrix.Vec3
					for j, base := range []int{c.X, c.Y} {
						w[(c.axis+1+j)%3] = c.Origin[j] + (origin[j]+v[j]-matrix.Float(base))/c.Scale[j]
					}
					if sealed && (r.Position[0]-cut)*(w[0]-cut) <= 0 {
						t.Fatal("opposite tap")
					}
					f := 0
					if w[0] > w[2] {
						f = 1
					}
					taps = append(taps, chartref.Query{Face: f, Position: w})
				}
			}
			lit, err := chartref.EvaluateEmissive(faces, nil, nil, worldEmission, taps, 16384, 89)
			if err != nil {
				t.Fatal(err)
			}
			for i, r := range q {
				var value float64
				for j := 4 * i; j < 4*i+4; j++ {
					value += weights[j] * float64(lit[j].RGB[0])
					peak = max(peak, float64(lit[j].StdErr[0]))
				}
				truth := float64(ref[i].RGB[0])
				if sealed && r.Position[0] > cut {
					leak = max(leak, value)
					if truth != 0 {
						t.Fatal("reference leaked")
					}
				} else if !(value > 0) {
					t.Fatal("missing positive light")
				}
				den += truth
				num += math.Abs(truth - value)
				total += value
			}
		}
		t.Logf("strip sealed=%v leak=%g L1=%.5f energy=%.5f peakSE=%.6f", sealed, leak, num/den, total/den, peak)
		if leak != 0 || den <= 0 || num/den > .15 || total/den < .95 || total/den > 1.05 {
			t.Fatal("strip quality miss")
		}
	}
}
