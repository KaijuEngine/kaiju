// Copyright (c) 2015-present Brent Farris. MIT License.

package gi

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Two parallel squares lit from between. The top square reflects red only.
func plates() []Triangle {
	type v = matrix.Vec3
	return []Triangle{
		{P: [3]v{{-1, -1, 0}, {1, -1, 0}, {1, 1, 0}}, Albedo: matrix.Vec3Half()},
		{P: [3]v{{-1, -1, 0}, {1, 1, 0}, {-1, 1, 0}}, Albedo: matrix.Vec3Half()},
		{P: [3]v{{-1, -1, 1}, {1, 1, 1}, {1, -1, 1}}, Albedo: v{.8, 0, 0}},
		{P: [3]v{{-1, -1, 1}, {-1, 1, 1}, {1, 1, 1}}, Albedo: v{.8, 0, 0}},
	}
}

func TestTransfer(t *testing.T) {
	const n = 14
	solver, err := New(plates(), n, 193)
	if err != nil {
		t.Fatal(err)
	}
	l := Light{Position: matrix.Vec3{0, 0, .5}, Power: matrix.Vec3One()}
	a := slices.Clone(solver.Update(l, 1))
	b := slices.Clone(solver.Update(l, 1))
	if slices.Equal(a, b) || !slices.Equal(b, solver.Update(l, 1)) {
		t.Fatal("expected two-frame refinement then fixed result")
	}
	for i, s := range b {
		if a[i].Direct != s.Direct || s.Indirect[1] != 0 || s.Indirect[2] != 0 {
			t.Fatalf("unexpected color at %d: %+v", i, s)
		}
	}
	// Independent midpoint cubature on the red reflector, projected onto
	// a differential receiver at the center of the other square. The two
	// cosines and inverse-square attenuation yield 1 / (pi * r^4).
	var want matrix.Float
	const cells = 100
	for i := range cells {
		for j := range cells {
			u, v := (matrix.Float(i)+.5)*2/cells-1, (matrix.Float(j)+.5)*2/cells-1
			r2 := 1 + u*u + v*v
			d2 := .25 + u*u + v*v
			want += .5 * .8 * .5 / (matrix.Sqrt(d2) * d2) * 4 / (cells * cells * 3.14159265359 * r2 * r2)
		}
	}
	k := Index(n, 0, n/2)
	if got := b[k].Indirect[0]; matrix.Abs(got/want-1) > .08 {
		t.Fatalf("first order red %v, expected %v", got, want)
	}
	t.Logf("estimated %g, integrated %g", b[k].Indirect[0], want)
	solver.Update(l, 5)
	more := solver.Update(l, 5)
	if more[k].Indirect[0] <= b[k].Indirect[0] {
		t.Fatal("no higher bounce")
	}
	// Each row is a nonnegative contraction, including any black misses.
	var bound matrix.Float
	for _, s := range more {
		bound = max(bound, s.Direct[0])
	}
	for _, s := range more {
		if !validRGB(s.Indirect, bound*(.8+.64+.512+.4096+.32768+.0001)) {
			t.Fatalf("unbounded gain %+v", s)
		}
	}
	if solver.Bytes() < len(more)*193*4 {
		t.Fatal("link storage missing")
	}
	for i, s := range solver.Update(l, 0) {
		if s.Direct != b[i].Direct || s.Indirect != (matrix.Vec3{}) {
			t.Fatalf("disabled lighting %d", i)
		}
	}
	if !slices.Equal(a, solver.Update(l, 1)) {
		t.Fatal("history survived mode change")
	}
	l.Power = matrix.NewVec3XYZ(.5)
	for i, s := range solver.Update(l, 1) {
		if s.Indirect != a[i].Indirect.Scale(.5) || s.Direct != a[i].Direct.Scale(.5) {
			t.Fatal("power change did not reset history")
		}
	}
}

func TestDividerAcrossContinuousFaces(t *testing.T) {
	// Keep both large faces intact across an off-grid divider. The geometry
	// blocks both directions even though only one side reflects.
	type v = matrix.Vec3
	const x = .077
	room := append(plates(),
		Triangle{P: [3]v{{x, -1, 0}, {x, 1, 0}, {x, 1, 1}}},
		Triangle{P: [3]v{{x, -1, 0}, {x, 1, 1}, {x, -1, 1}}},
	)
	s, err := New(room, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range []matrix.Float{-.5, .5, -.5} {
		for range 3 {
			s.Update(Light{Position: v{side, 0, .5}, Power: matrix.Vec3One()}, 5)
			samples := s.Filtered()
			var lit, dark int
			for i, r := range samples[:4*Stride(10)] {
				if (s.origins[i][0]-x)*side < 0 {
					dark++
					if r != (Sample{}) {
						t.Fatalf("leak at %v from %v: %+v", s.origins[i], side, r)
					}
				} else if r.Direct[0] > 0 && r.Indirect[0] > 0 {
					lit++
				}
			}
			if lit == 0 || dark == 0 {
				t.Fatalf("missing controls %d %d", lit, dark)
			}
		}
	}
}

func TestLimitsAndFallback(t *testing.T) {
	scene := plates()
	for _, pair := range [][2]int{{0, 1}, {1, -1}, {128, 4096}, {1, 1 << 24}, {1 << 24, 1}} {
		if _, err := New(scene, pair[0], pair[1]); err == nil {
			t.Fatalf("unexpected success: %v", pair)
		}
	}
	for _, bad := range []Triangle{{}, {P: scene[0].P, Albedo: matrix.Vec3{.2, 1.01, .1}}, {P: scene[0].P, Albedo: matrix.Vec3NaN()}, {P: [3]matrix.Vec3{matrix.Vec3Inf(1)}}} {
		if _, err := New([]Triangle{bad}, 1, 1); err == nil {
			t.Fatalf("invalid face %+v", bad)
		}
	}
	s, err := New(scene, 4, 8)
	if err != nil {
		t.Fatal(err)
	}
	l := Light{Position: matrix.Vec3{0, 0, .5}, Power: matrix.Vec3One()}
	for _, bad := range []Light{{}, {Power: matrix.Vec3Inf(1)}, {Power: matrix.Vec3NaN()}, {Position: matrix.Vec3NaN(), Power: l.Power}, {Power: l.Power.Negative()}} {
		s.Update(l, 3)
		for _, v := range s.Update(bad, 3) {
			if v != (Sample{}) {
				t.Fatalf("blackout left stale illumination: %+v", v)
			}
		}
	}
}

func TestSteadyStorage(t *testing.T) {
	s, err := New(plates(), 6, 13)
	if err != nil {
		t.Fatal(err)
	}
	l := Light{Position: matrix.Vec3{.1, 0, .5}, Power: matrix.Vec3One()}
	bytes := s.Bytes()
	alloc := testing.AllocsPerRun(100, func() {
		l.Position[0] *= -1
		s.Update(l, 3)
		s.Filtered()
		s.Update(l, 3)
		s.Filtered()
	})
	if alloc != 0 || bytes != s.Bytes() {
		t.Fatalf("storage growth %v allocations, bytes %d -> %d", alloc, bytes, s.Bytes())
	}
}

// Compare all lower-plate sites with independent quadrature over the
// opposite square. Fix the lamp and angular budget before reconstruction.
func TestFiltered(t *testing.T) {
	const n = 12
	l := Light{Position: matrix.Vec3{.07, -.14, .5}, Power: matrix.Vec3One()}
	s, err := New(plates(), n, 48)
	if err != nil {
		t.Fatal(err)
	}
	raw := s.Update(l, 1)
	before := slices.Clone(raw)
	filtered := s.Filtered()
	if !slices.Equal(slices.Clone(filtered), s.Filtered()) || !slices.Equal(raw, before) {
		t.Fatal("filter modified cached history")
	}
	var total, errorRaw, errorFiltered matrix.Float
	for face := range s.faces {
		var unfilteredSum, filteredSum matrix.Vec3
		for i := 0; i <= n; i++ {
			for j := 0; j <= n-i; j++ {
				k := face*Stride(n) + Index(n, i, j)
				a, b := raw[k], filtered[k]
				if a.Direct != b.Direct || !validRGB(b.Indirect, 10) {
					t.Fatalf("invalid reconstruction: %+v => %+v", a, b)
				}
				mass := siteMass(n, i, j)
				unfilteredSum.AddAssign(a.Indirect.Scale(mass))
				filteredSum.AddAssign(b.Indirect.Scale(mass))
				if face >= 2 {
					continue
				}
				const cells = 64
				var want matrix.Float
				for x := range cells {
					for y := range cells {
						u, v := (matrix.Float(x)+.5)*2/cells-1, (matrix.Float(y)+.5)*2/cells-1
						q := matrix.Vec3{u, v, 1}
						r2 := s.origins[k].SquareDistance(q)
						d2 := l.Position.SquareDistance(q)
						want += .5 * .8 * .5 / (matrix.Sqrt(d2) * d2) * 4 / (cells * cells * 3.14159265359 * r2 * r2)
					}
				}
				total += want * mass
				errorRaw += matrix.Abs(a.Indirect[0]-want) * mass
				errorFiltered += matrix.Abs(b.Indirect[0]-want) * mass
			}
		}
		if filteredSum.Distance(unfilteredSum) > 1e-5*max(1, unfilteredSum.Length()) {
			t.Fatalf("face %d energy change %v => %v", face, unfilteredSum, filteredSum)
		}
	}
	t.Logf("first order area-weighted normalized red error: raw %.4f filtered %.4f", errorRaw/total, errorFiltered/total)
	if errorFiltered >= errorRaw {
		t.Fatal("smoothing increased error")
	}
	s.Update(Light{}, 1)
	for _, v := range s.Filtered() {
		if v != (Sample{}) {
			t.Fatal("stale filter state")
		}
	}
}
