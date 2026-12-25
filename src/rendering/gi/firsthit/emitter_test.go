// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"math"
	"math/bits"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

func emitterScene() ([]incident.Triangle, []MaterialFace) {
	receiver := incident.Triangle{P: [3]matrix.Vec3{{-2, -2, 0}, {2, -2, 0}, {0, 2, 0}}}
	a, b := matrix.Vec3{-.4, -.3, 1}, matrix.Vec3{-.4, .3, 1}
	c, d := matrix.Vec3{.4, .3, 1}, matrix.Vec3{.4, -.3, 1}
	source := ConstantFace(matrix.Vec3{}, matrix.Vec3{2, 0, 2})
	return []incident.Triangle{receiver, {P: [3]matrix.Vec3{a, b, c}}, {P: [3]matrix.Vec3{a, c, d}}},
		[]MaterialFace{ConstantFace(matrix.Vec3{}, matrix.Vec3{}), source, source}
}

func emitterBatch(t *testing.T, faces []incident.Triangle, materials []MaterialFace) *Batch {
	t.Helper()
	b, err := Prepare(faces, materials, []Query{{Face: 0, U: .25, V: .5}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEmissionPacking(t *testing.T) {
	f, m := emitterScene()
	m[2] = ConstantFace(matrix.Vec3{}, matrix.Vec3{1e-12, 0, 0})
	b := emitterBatch(t, f, m)
	old := slices.Clone(b.words)
	base := b.output
	reject := func(f []incident.Triangle, m []MaterialFace, n int) {
		t.Helper()
		if b.EnableEmission(f, m, n) == nil || !slices.Equal(old, b.words) || b.output != base {
			t.Fatal("invalid input accepted or modified batch")
		}
	}
	reject(f, m, 0)
	reject(f, m, 33)
	reject(f, m[:2], 8)
	stale := slices.Clone(f)
	stale[0].P[0][0]++
	reject(stale, m, 8)
	reject(f, []MaterialFace{m[0], m[1], m[0]}, 8)
	if err := b.EnableEmission(f, m, 8); err != nil {
		t.Fatal(err)
	}
	if b.output != base+8 || int(b.words[7]) != b.output || int(b.words[11]) != base ||
		!slices.Equal(b.words[b.output:], old[base:]) || !slices.Equal(b.words[headerWords:base], old[headerWords:base]) {
		t.Fatal("changed existing ranges or lost output sentinel")
	}
	cdf := b.words[base:b.output]
	if cdf[0] != 8 || cdf[1] != 2 || cdf[2] != emissionTickets-1 || cdf[3] != 1 ||
		cdf[5] != emissionTickets || cdf[6] != 2 {
		t.Fatal("missing tiny emitter", cdf)
	}
	prev := uint32(0)
	for i := 2; i < len(cdf); i += 3 {
		p := float64(cdf[i]-prev) / emissionTickets
		if math.Abs(p*float64(math.Float32frombits(cdf[i+2]))-.24) > 1e-6 {
			t.Fatal("weight ignores actual ticket probability")
		}
		prev = cdf[i]
	}
	if b.EnableEmission(f, m, 8) == nil {
		t.Fatal("accepted duplicate CDF")
	}
	for _, seed := range []uint32{17, 31} {
		header, err := b.Update(nil, 8, MaxVisits, seed)
		if err != nil || int(header[11]) != base || int(header[7]) != b.output || header[10] != seed {
			t.Fatal("header update invalidated emitters", err)
		}
	}
	black := []MaterialFace{m[0], m[0], m[0]}
	if emitterBatch(t, f, black).EnableEmission(f, black, 8) == nil {
		t.Fatal("missing emission accepted")
	}
}

func emitterMix(x uint32) uint32 {
	x = (x ^ (x >> 16)) * 0x7feb352d
	x = (x ^ (x >> 15)) * 0x846ca68b
	return x ^ (x >> 16)
}

func TestEmissionRayBudget(t *testing.T) {
	f, m := emitterScene()
	b, err := Prepare(f, m, make([]Query, MaxQueries))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.EnableEmission(f, m, 32); err != nil {
		t.Fatal(err)
	}
	// At maximum query count there are 128 rays per query including
	// all direct shadows. Charge 48 cosine, 48 shadow and 32 area.
	light := []incident.Source{{Kind: incident.PointSource}}
	if _, err := b.Update(light, 48, MaxVisits, 5); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Update(light, 49, MaxVisits, 6); err == nil || b.words[10] != 5 {
		t.Fatal("accepted an over-budget dispatch or changed the last valid header")
	}
}

// Decode the shader table with a linear search, explicit group counts and
// independent bit-reversal ranks. Visibility uses TinyBVH over original faces.
func emitterReplay(t *testing.T, f []incident.Triangle, b *Batch, o, n matrix.Vec3, seed uint32) matrix.Vec3 {
	t.Helper()
	tree := geometryTree(t, f)
	table := b.words[b.words[11]:b.output]
	samples := int(table[0])
	shift := int(emitterMix(seed) & (emissionTickets - 1))
	hist := make([]int, table[1])
	for i := range samples {
		ticket := (i*emissionTickets + shift) / samples
		row := 0
		for int(table[2+row*3]) <= ticket {
			row++
		}
		hist[row]++
	}
	stratum := func(j, count int, s uint32) matrix.Float {
		u := (matrix.Float(s>>9) + .5) / emissionTickets
		if j&1 != 0 {
			u = 1 - u
		}
		return (matrix.Float(j) + u) / matrix.Float(count)
	}
	var result matrix.Vec3
	first := 0
	for row, count := range hist {
		at := 2 + 3*row
		if next := (int(table[at])*samples + emissionTickets - 1 - shift) / emissionTickets; next != first+count {
			t.Fatal("incorrect CDF interval count")
		}
		first += count
		face := table[at+1]
		weight := matrix.Float(math.Float32frombits(table[at+2]))
		p := f[face].P
		e1, e2 := p[1].Subtract(p[0]), p[2].Subtract(p[0])
		normal := e1.Cross(e2).Normal()
		scramble := emitterMix(seed ^ (face+1)*0x9e3779b9)
		for j := range count {
			rank := 0
			for k := range count {
				if bits.Reverse32(uint32(k)) < bits.Reverse32(uint32(j)) {
					rank++
				}
			}
			r := matrix.Sqrt(stratum(j, count, scramble))
			y := stratum(rank, count, emitterMix(scramble))
			u, v := r*(1-y), r*y
			delta := p[0].Add(e1.Scale(u)).Add(e2.Scale(v)).Subtract(o)
			d := delta.Normal()
			ci, co := n.Dot(d), -normal.Dot(d)
			if ci <= 0 || co <= 0 {
				continue
			}
			h, ok := tree.Intersect(tinybvh.Ray{Origin: o, Direction: delta, Limit: 2})
			if !ok || h.Prim != face {
				continue
			}
			_, emitted := materialRead(b.words, int(b.words[3]), int(face), u, v)
			result.AddAssign(emitted.Scale(weight * ci * co / delta.LengthSquared()))
		}
	}
	return result.Scale(1 / (math.Pi * matrix.Float(samples)))
}

func TestEmissionArea(t *testing.T) {
	f, m := emitterScene()
	o, n := matrix.Vec3{0, 0, 1e-6}, matrix.Vec3{0, 0, 1}
	// Analytic differential view factor for a centered parallel rectangle.
	a, c := .4/(1-1e-6), .3/(1-1e-6)
	x, y := math.Sqrt(1+a*a), math.Sqrt(1+c*c)
	want := 2 * 2 / math.Pi * (a/x*math.Atan(c/x) + c/y*math.Atan(a/y))
	for _, samples := range []int{8, 17, 32} {
		b := emitterBatch(t, f, m)
		if err := b.EnableEmission(f, m, samples); err != nil {
			t.Fatal(err)
		}
		sum := 0.
		for seed := range 128 {
			v := emitterReplay(t, f, b, o, n, uint32(seed))
			if !(v[0] > 0 && v[0] == v[2] && v[1] == 0) {
				t.Fatal("incorrect source color", v)
			}
			sum += float64(v[0])
		}
		if math.Abs(sum/128/want-1) > .01 {
			t.Fatalf("%d samples, mean %g expected %g", samples, sum/128, want)
		}
		t.Logf("%d samples, mean %g analytic %g", samples, sum/128, want)
		if v := emitterReplay(t, f, b, o, n.Negative(), 29); v != (matrix.Vec3{}) {
			t.Fatal("receiver backface", v)
		}
	}
	for _, name := range []string{"blocked", "back face", "black map", "behind source", "self"} {
		t.Run(name, func(t *testing.T) {
			f, m := emitterScene()
			switch name {
			case "back face":
				for i := 1; i < 3; i++ {
					f[i].P[1], f[i].P[2] = f[i].P[2], f[i].P[1]
				}
			case "black map":
				m[1].Material.Emission.Pixels[0] = 0xff000000
			case "self":
				m[0], m[1], m[2] = m[1], m[0], m[0]
			default:
				block := f[0]
				for j := range block.P {
					block.P[j][2] = .999999
					if name == "behind source" {
						block.P[j][2] = 1.001
					}
				}
				f, m = append(f, block), append(m, m[0])
			}
			b := emitterBatch(t, f, m)
			if err := b.EnableEmission(f, m, 8); err != nil {
				t.Fatal(err)
			}
			v := emitterReplay(t, f, b, o, n, 29)
			if (v != (matrix.Vec3{})) != (name == "behind source") {
				t.Fatal("wrong visibility", v)
			}
		})
	}
}
