// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSunVisibilityAndSpotFalloff(t *testing.T) {
	f := field(t, facing(), 64)
	h := hit{position: matrix.Vec3{0, 0, 1}.Subtract(f.center), face: 1}
	test := func(l Source, want matrix.Float) {
		t.Helper()
		if _, _, err := f.Update([]Source{l}); err != nil {
			t.Fatal(err)
		}
		got := f.direct(h, f.surfaces[h.face])
		if matrix.Abs(got[0]-want) > 1e-5 || got[1] != 0 || got[2] != 0 {
			t.Fatalf("source %+v got %v want %g", l, got, want)
		}
	}
	sun := Source{Kind: DirectionalSource, Direction: matrix.Vec3{0, 0, 2}, Radiance: matrix.Vec3{5, 0, 0}}
	test(sun, 0) // horizontal receiver lies between this donor and the sky
	sun.Direction = matrix.Vec3{-4, 0, 3}
	test(sun, 3) // unit projection 3/5, ray misses receiver
	sun.Position = matrix.Vec3{500, 600, 700}
	if _, changed, err := f.Advance([]Source{sun}); err != nil || changed {
		t.Fatalf("camera-dependent sun %v %v", changed, err)
	}
	spot := Source{Kind: SpotSource, Position: matrix.Vec3{0, 0, .5}, Direction: matrix.Vec3{0, 0, 3}, Constant: 2, Cutoff: .9, OuterCutoff: .7, Radiance: sun.Radiance}
	test(spot, 2.5)
	spot.Direction = matrix.Vec3{3, 0, 4}
	test(spot, 1.25)
	spot.Direction = matrix.Vec3{4, 0, 3}
	test(spot, 0)
	spot.Position = matrix.Vec3{0, 0, -1}
	spot.Direction = matrix.Vec3{0, 0, 1}
	test(spot, 0)
}

func TestSourceTransitions(t *testing.T) {
	f, err := NewGuidedPropagation(facing(), []uint8{3, 3}, 64, nil, .1, 16)
	if err != nil {
		t.Fatal(err)
	}
	sky := Source{Kind: DirectionalSource, Direction: matrix.Vec3{-4, 0, 3}, Radiance: matrix.Vec3One()}
	lit, changed, err := f.Advance([]Source{sky})
	if err != nil || !changed || !slices.ContainsFunc(lit, func(v matrix.Vec3) bool { return v[0] > 0 }) {
		t.Fatalf("no daylight %v", err)
	}
	prior := slices.Clone(lit)
	for _, bad := range []Source{{Kind: SpotSource}, {Kind: DirectionalSource, Direction: matrix.Vec3{matrix.Float(math.NaN()), 0, 1}}, {Kind: SpotSource, Direction: sky.Direction, Cutoff: .3, OuterCutoff: .7}, {Kind: 255}} {
		if _, _, e := f.Advance([]Source{bad}); e == nil {
			t.Fatalf("accepted %+v", bad)
		}
		v, ch, e := f.Update([]Source{sky})
		if e != nil || ch || !slices.Equal(v, prior) {
			t.Fatal("invalid source displaced daylight")
		}
	}
	v, _, err := f.Advance(nil)
	if err != nil {
		t.Fatal(err)
	}
	dark(t, v)
	v, _, err = f.Advance([]Source{sky})
	if err != nil || !slices.Equal(v, prior) {
		t.Fatal("daylight failed to return")
	}
}

func TestSourceShaderProbe(t *testing.T) {
	f := field(t, facing(), 64)
	h := hit{position: matrix.Vec3{0, 0, 1}.Subtract(f.center), face: 1}
	sun := Source{Kind: DirectionalSource, Direction: matrix.Vec3{-4, 0, 3}, Radiance: matrix.Vec3{5, 0, 0}}
	spot := Source{Kind: SpotSource, Direction: matrix.Vec3{0, 0, 1}, Position: matrix.Vec3{-.3, 0, .6},
		Constant: 1, Linear: 1, Quadratic: 4, ClusterRange: .5 / .95,
		Cutoff: .9, OuterCutoff: .7, Radiance: matrix.Vec3{25, 50, 75}}
	check := func(tag string, want matrix.Vec3, lights ...Source) {
		t.Helper()
		if _, _, err := f.Update(lights); err != nil {
			t.Errorf("%s %v", tag, err)
			return
		}
		got := f.direct(h, f.surfaces[h.face])
		t.Logf("%s got %v expected %v", tag, got, want)
		if got.Subtract(want).Length() > .0001 {
			t.Errorf("disagreement at %s", tag)
		}
	}
	check("combined", matrix.Vec3{5, 4, 6}, sun, spot)
	spot.ClusterRange = .5
	check("range", matrix.Vec3{3, 0, 0}, sun, spot)
	spot.ClusterRange = 0
	check("unbounded", matrix.Vec3{7, 8, 12}, sun, spot)
	spot.Direction = matrix.Vec3{-.00005, 0, 0}
	if _, _, err := f.Update([]Source{spot}); err == nil {
		t.Fatal("accepted receiver-dependent fallback direction")
	}
}

func TestEmissiveIntegral(t *testing.T) {
	// A unit square subtends 0.55412642 of the cosine-weighted hemisphere
	// at its center one half-unit above (half-width / distance = 1).
	// Use the analytic rectangle integral for this two-unit square at z=1.
	fs, _ := coldFixture()
	emit := func(i int, _, _ matrix.Float) matrix.Vec3 {
		if i == 2 || i == 3 {
			return matrix.Vec3{2, 0, 0}
		}
		return matrix.Vec3{}
	}
	build := func(block bool) *Field {
		faces := slices.Clone(fs[:4])
		levels := []uint8{8, 8, 8, 8}
		if block {
			for _, face := range fs[4:] {
				for k := range face.P {
					face.P[k][0] += 1
				}
				faces = append(faces, face)
				levels = append(levels, 2)
			}
		}
		f, err := NewEmissivePropagation(faces, levels, 512, nil, .25, 16, true, emit)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := build(false)
	v, changed, err := f.Update(nil)
	if err != nil || !changed || f.emit != nil {
		t.Fatal("emissive initialization", err)
	}
	// Midpoint of shared diagonal. No surface has diffuse albedo.
	center := v[4]
	want := matrix.Float(8 / (math.Pi * math.Sqrt2) * math.Atan(1/math.Sqrt2))
	if matrix.Abs(center[0]-want) > .03 || center[1] != 0 || center[2] != 0 {
		t.Fatalf("emitter got %v want %v", center, want)
	}
	v, _, err = build(true).Update(nil)
	if err != nil {
		t.Fatal(err)
	}
	dark(t, v[:90])
	if _, e := NewEmissivePropagation(fs[:4], []uint8{3, 3, 3, 3}, 64, nil, .25, 1, true, func(int, matrix.Float, matrix.Float) matrix.Vec3 { return matrix.Vec3{-1, 0, 0} }); e == nil {
		t.Fatal("accepted negative radiance")
	}
}
