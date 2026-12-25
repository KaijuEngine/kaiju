// Copyright (c) 2015-present Brent Farris. MIT License.

package chartref

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func quad(a, b, c, d matrix.Vec3, rho matrix.Vec3) []incident.Triangle {
	return []incident.Triangle{{P: [3]matrix.Vec3{a, b, c}, Albedo: rho}, {P: [3]matrix.Vec3{a, c, d}, Albedo: rho}}
}

func fixture() ([]incident.Triangle, []incident.Source, []Query) {
	// A receiver centered beneath a unit-height square. Sun rays from
	// that square reach z=0 at x<=-1/3 and miss the small receiver.
	faces := []incident.Triangle{{P: [3]matrix.Vec3{{-.125, -.125, 0}, {.125, -.125, 0}, {0, .125, 0}}}}
	faces = append(faces, quad(matrix.Vec3{-1, -1, 1}, matrix.Vec3{-1, 1, 1}, matrix.Vec3{1, 1, 1}, matrix.Vec3{1, -1, 1}, matrix.Vec3{1, .5, 0})...)
	sun := incident.Source{Kind: incident.DirectionalSource, Direction: matrix.Vec3{4, 0, 3}, Radiance: matrix.Vec3One().Scale(math.Pi / .6)}
	return faces, []incident.Source{sun}, []Query{{Face: 0}}
}

func TestFirstBounce(t *testing.T) {
	faces, lights, q := fixture()
	eval := func(f []incident.Triangle, l []incident.Source) Estimate {
		t.Helper()
		out, err := Evaluate(f, l, nil, q, 4096, 42)
		if err != nil || len(out) != 1 {
			t.Fatal(err)
		}
		return out[0]
	}
	open := eval(faces, lights)
	if open.RGB[0] < .5 || open.RGB[1] != open.RGB[0]*.5 || open.RGB[2] != 0 {
		t.Fatal("lost color or donor illumination", open)
	}
	if eval(faces, nil) != (Estimate{}) || eval(faces, []incident.Source{{Constant: 1}}) != (Estimate{}) {
		t.Fatal("blackout leaked")
	}
	black := slices.Clone(faces)
	for i := range black {
		black[i].Albedo = matrix.Vec3{}
	}
	if eval(black, lights) != (Estimate{}) {
		t.Fatal("black reflector returned light")
	}
	// A white back face must still hide the lit square. The sun can
	// independently see the donor past either side of this blocker.
	seal := quad(matrix.Vec3{-.3, -.3, .25}, matrix.Vec3{.3, -.3, .25}, matrix.Vec3{.3, .3, .25}, matrix.Vec3{-.3, .3, .25}, matrix.Vec3One())
	if e := eval(append(slices.Clone(faces), seal...), lights); e != (Estimate{}) {
		t.Fatal("sealed opening leaked", e)
	}
	// This blocker is outside the entire receiver-to-donor pyramid.
	// It intersects the light-to-donor rays only.
	shadow := quad(matrix.Vec3{-1.15, -2, -1}, matrix.Vec3{-1.15, -2, 1}, matrix.Vec3{-1.15, 2, 1}, matrix.Vec3{-1.15, 2, -1}, matrix.Vec3{})
	for range 2 {
		if e := eval(append(slices.Clone(faces), shadow...), lights); e != (Estimate{}) {
			t.Fatal("donor shadow leaked", e)
		}
		for i := range shadow {
			p := &shadow[i].P
			p[0], p[1] = p[1], p[0]
		}
	}
	if eval(faces, lights) != open {
		t.Fatal("reopened paths changed with fixed seed")
	}
}

func TestEmission(t *testing.T) {
	faces, lamps, q := fixture()
	emitted := func(face int, u, v matrix.Float) matrix.Vec3 {
		if face != 1 && face != 2 {
			return matrix.Vec3{}
		}
		return matrix.Vec3{2, 0, .5}
	}
	run := func(f []incident.Triangle, l []incident.Source, emit func(int, matrix.Float, matrix.Float) matrix.Vec3) Estimate {
		t.Helper()
		out, err := EvaluateEmissive(f, l, nil, emit, q, 16384, 21)
		if err != nil {
			t.Fatal(err)
		}
		return out[0]
	}
	black := slices.Clone(faces)
	for i := range black {
		black[i].Albedo = matrix.Vec3{}
	}
	only := run(black, nil, emitted)
	want := 2 * 4 * math.Atan(1/math.Sqrt2) / (math.Pi * math.Sqrt2)
	if math.Abs(float64(only.RGB[0])-want) > .01 || only.RGB[1] != 0 || only.RGB[2] != only.RGB[0]*.25 || only.StdErr[0] <= 0 {
		t.Fatal("emitted radiance lost at unlit black surface", only)
	}
	if only != run(black, lamps, emitted) || only != run(faces, nil, emitted) {
		t.Fatal("emission coupled to albedo or lamps")
	}
	direct := run(faces, lamps, nil)
	mixed := run(faces, lamps, emitted)
	if mixed.RGB.Subtract(only.RGB.Add(direct.RGB)).Length() > 1e-6 {
		t.Fatal("emission and reflection did not add", mixed, only, direct)
	}
	back := slices.Clone(faces)
	for i := 1; i < len(back); i++ {
		p := &back[i].P
		p[1], p[2] = p[2], p[1]
	}
	wall := quad(matrix.Vec3{-.3, -.3, .25}, matrix.Vec3{-.3, .3, .25}, matrix.Vec3{.3, .3, .25}, matrix.Vec3{.3, -.3, .25}, matrix.Vec3One())
	if run(back, nil, emitted) != (Estimate{}) || run(append(faces, wall...), nil, emitted) != (Estimate{}) {
		t.Fatal("blocked or rear emission leaked")
	}
	for _, bad := range []matrix.Float{-1, 1e13, matrix.Float(math.NaN()), matrix.Float(math.Inf(1))} {
		invalid := func(int, matrix.Float, matrix.Float) matrix.Vec3 { return matrix.Vec3{1, bad, 0} }
		if out, err := EvaluateEmissive(black, nil, nil, invalid, q, 64, 21); err == nil || out != nil {
			t.Fatal("invalid emission accepted", bad)
		}
	}
}

func TestConvergence(t *testing.T) {
	faces, lights, q := fixture()
	// Unit donor radiance after accounting for lamp cosine and BRDF.
	// Integral of (1+x*x+y*y)^-2 / pi over [-1,1]^2.
	want := 4 * math.Atan(1/math.Sqrt2) / (math.Pi * math.Sqrt2)
	rms := func(samples int) (float64, float64) {
		t.Helper()
		var err2, noise2 float64
		const seeds = 16
		for i := range seeds {
			e, err := Evaluate(faces, lights, nil, q, samples, uint64(i))
			if err != nil {
				t.Fatal(err)
			}
			diff := float64(e[0].RGB[0]) - want
			err2 += diff * diff
			sigma := float64(e[0].StdErr[0])
			noise2 += sigma * sigma
		}
		return math.Sqrt(err2 / seeds), math.Sqrt(noise2 / seeds)
	}
	low, lowNoise := rms(64)
	high, highNoise := rms(4096)
	t.Logf("target %.7f, 64 rays RMS %.6f noise %.6f, 4096 rays RMS %.6f noise %.6f", want, low, lowNoise, high, highNoise)
	if !(high < .005 && high < low/3 && highNoise > 0 && highNoise < lowNoise/3) {
		t.Fatal("no convergence")
	}
}

func TestPointAndSpot(t *testing.T) {
	faces, _, q := fixture()
	for _, kind := range []incident.SourceKind{incident.PointSource, incident.SpotSource} {
		light := incident.Source{Kind: kind, Position: matrix.Vec3{0, 0, .5}, Radiance: matrix.Vec3{4, 0, 0}, Constant: 1, Linear: .25, Quadratic: .5}
		if kind == incident.SpotSource {
			light.Direction = matrix.Vec3{0, 0, 3}
			light.Cutoff, light.OuterCutoff, light.ClusterRange = .85, .65, 1.05
		}
		sample := func(face int, u, v matrix.Float) matrix.Vec3 {
			p := faces[face].P
			x := p[0][0]*(1-u-v) + p[1][0]*u + p[2][0]*v
			return matrix.Vec3{.25 + .35*x*x, 0, 0}
		}
		out, err := Evaluate(faces, []incident.Source{light}, sample, q, 32768, 37)
		if err != nil {
			t.Fatal(err)
		}
		const steps = 320
		// Independent midpoint integration over area, without ray queries.
		var sum float64
		for i := range steps {
			x := 2*(float64(i)+.5)/steps - 1
			for j := range steps {
				y := 2*(float64(j)+.5)/steps - 1
				r2 := 1 + x*x + y*y
				d := math.Sqrt(.25 + x*x + y*y)
				w := 1.0
				if kind == incident.SpotSource {
					v := min(1, max(0, (1.05-d)/.105))
					w = v * v * (3 - 2*v) * min(1, max(0, (.5/d-.65)/.2))
				}
				sum += w * 4 * (.25 + .35*x*x) * (.5 / d) / (1 + .25*d + .5*d*d) / (r2 * r2)
			}
		}
		want := sum * 4 / (math.Pi * math.Pi * steps * steps)
		got := float64(out[0].RGB[0])
		t.Logf("kind %d direct area %.7f, cosine %.7f ± %.7f", kind, want, got, out[0].StdErr[0])
		if math.Abs(got-want) > .002 || out[0].RGB[1] != 0 || out[0].RGB[2] != 0 {
			t.Fatal("light mismatch")
		}
	}
}

func TestScrambles(t *testing.T) {
	faces, lights, q := fixture()
	q = append(q, Query{Position: matrix.Vec3{.03125, 0, 0}}, Query{Position: matrix.Vec3{-.03125, 0, 0}})
	run := func(seed uint64) []Estimate {
		t.Helper()
		got, err := Evaluate(faces, lights, nil, q, 97, seed)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	first := run(75)
	if slices.Equal(first, run(76)) {
		t.Fatal("seed ignored")
	}
	slices.Reverse(q)
	second := run(75)
	slices.Reverse(second)
	if !slices.Equal(first, second) {
		t.Fatal("changed with query order")
	}
}

func TestRejections(t *testing.T) {
	faces, lights, q := fixture()
	nan := matrix.Float(math.NaN())
	reject := func(f []incident.Triangle, l []incident.Source, queries []Query, n int) {
		t.Helper()
		if out, err := Evaluate(f, l, nil, queries, n, 1); err == nil || out != nil {
			t.Fatal("published malformed batch")
		}
	}
	reject(nil, lights, q, 64)
	reject(faces, lights, nil, 64)
	reject(faces, lights, q, 1)
	reject(faces, lights, q, math.MaxInt)
	reject(faces, lights, make([]Query, 1024), 65536)
	reject(faces, lights, make([]Query, 1001), 32000)
	reject(faces, make([]incident.Source, 33), q, 64)
	for _, bad := range []Query{{Face: -1}, {Face: 3}, {Position: matrix.Vec3{0, 0, .01}}, {Position: matrix.Vec3{1, 0, 0}}, {Position: matrix.Vec3{nan, 0, 0}}} {
		reject(faces, lights, []Query{q[0], bad}, 64)
	}
	for _, bad := range []incident.Source{{Kind: 255}, {Constant: -1}, {Radiance: matrix.Vec3{nan, 0, 0}}, {Kind: incident.DirectionalSource}, {Kind: incident.SpotSource, Direction: matrix.Vec3One(), OuterCutoff: .5}} {
		reject(faces, []incident.Source{bad}, q, 64)
	}
	reject([]incident.Triangle{{}}, lights, q, 64)
	bad := slices.Clone(faces)
	bad[1].Albedo[0] = 1.1
	reject(bad, lights, q, 64)
	bad[1] = faces[1]
	bad[1].P[0][0] = nan
	reject(bad, lights, q, 64)
	if out, err := Evaluate(faces, lights, func(int, matrix.Float, matrix.Float) matrix.Vec3 { return matrix.Vec3{nan, 0, 0} }, q, 64, 1); err == nil || out != nil {
		t.Fatal("invalid sampled albedo published")
	}
}
