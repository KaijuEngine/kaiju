// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"math"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func restartScene() ([]Triangle, []uint8, []Point) {
	faces, _ := coldFixture()
	faces = faces[:4]
	for i := range faces {
		faces[i].Albedo = matrix.Vec3{.7, .5, .3}
	}
	lamp := Point{Position: matrix.Vec3{.1, -.2, .55}, Constant: 1, Radiance: matrix.Vec3{1, 2, 3}}
	return faces, []uint8{4, 4, 4, 4}, []Point{lamp}
}

func restartField(t *testing.T, emission bool) *Field {
	t.Helper()
	faces, levels, _ := restartScene()
	var emit func(int, matrix.Float, matrix.Float) matrix.Vec3
	if emission {
		emit = func(_ int, u, v matrix.Float) matrix.Vec3 { return matrix.Vec3{.1, u, v} }
	}
	f, err := NewEmissivePropagation(faces, levels, 64, nil, .1, 8, true, emit)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A transfer overwrites every donor's direct radiance. On a hit the
// freshly recomputed direct values are still there after publication.
func directDonors(f *Field) bool {
	for i, h := range f.cache.donors {
		if f.cache.radiance[i] != f.direct(h, f.surfaces[h.face]) {
			return false
		}
	}
	return true
}

func TestRestartFeedback(t *testing.T) {
	f, control := restartField(t, false), restartField(t, false)
	p, exact := f.cache.propagation, control.cache.propagation
	_, _, lamp := restartScene()
	moved := slices.Clone(lamp)
	moved[0].Position[0] += .001
	// The control uses Update for every full solve. Advance only carries
	// ordinary motion forward from the independently computed solution.
	for tick, step := range []struct {
		lights []Point
		age    int
		hit    bool
		change bool
	}{
		{lamp, 0, false, true}, {moved, 1, false, true}, {lamp, 2, false, true},
		{nil, 0, false, true}, {nil, 0, false, false}, {lamp, 0, true, true},
		{lamp, 0, false, false}, {moved, 1, false, true}, {moved, 0, false, true},
		{nil, 0, false, true}, {lamp, 0, true, true},
	} {
		solve := control.Update
		if step.age != 0 {
			solve = control.Advance
		}
		want, changed, err := solve(step.lights)
		if err != nil || changed != step.change || exact.saved.valid {
			t.Fatalf("tick %d: unexpected control change=%v, err=%v", tick, changed, err)
		}
		got, changed, err := f.Advance(step.lights)
		if err != nil || changed != step.change || f.FeedbackAge() != step.age ||
			!slices.Equal(got, want) || !slices.Equal(p.first, exact.first) || !slices.Equal(p.scratch, exact.scratch) {
			t.Fatalf("tick %d: changed=%v age=%d err=%v", tick, changed, f.FeedbackAge(), err)
		}
		if len(step.lights) == 0 {
			dark(t, got)
			continue
		}
		if changed && directDonors(f) != step.hit {
			t.Fatalf("tick %d: expected hit=%v", tick, step.hit)
		}
		if tick == 0 || step.hit {
			if !p.saved.valid || !slices.Equal(p.saved.first, exact.first) || !slices.Equal(p.saved.total, exact.scratch) ||
				len(f.seams) == 0 || slices.Equal(got, p.saved.total) {
				t.Fatalf("tick %d: saved display values instead of raw propagation", tick)
			}
		}
		if confirmed, changed, err := f.Confirm(step.lights); err != nil || changed || !slices.Equal(confirmed, want) {
			t.Fatalf("tick %d: failed confirmation", tick)
		}
	}
}

func TestRestartChecksGatherAndEmission(t *testing.T) {
	f, control := restartField(t, true), restartField(t, true)
	p := f.cache.propagation
	_, _, lamp := restartScene()
	solve := func(lights []Point, hit bool) {
		t.Helper()
		want, _, err := control.Update(lights)
		got, changed, gotErr := f.Advance(lights)
		if err != nil || gotErr != nil || !changed || !slices.Equal(got, want) || directDonors(f) != hit {
			t.Fatalf("unexpected emissive restart, hit=%v, errors %v, %v", hit, err, gotErr)
		}
	}
	solve(nil, false)
	if !slices.ContainsFunc(f.values, func(v matrix.Vec3) bool { return v[0] > 0 }) || p.saved.valid {
		t.Fatal("missing emission or cached an empty light list")
	}
	solve(lamp, false)
	solve(nil, false)
	before := f.Bytes()
	if _, _, err := f.Advance([]Point{{Constant: -1}}); err == nil {
		t.Fatal("accepted invalid activation")
	}
	solve(lamp, true)
	if before != f.Bytes() {
		t.Fatal("repeated activation grew storage")
	}
	solve(nil, false)
	// Inject a difference in the last channel of the actual first order
	// while keeping exactly the same normalized light on both fields.
	last := len(f.emitted) - 1
	f.emitted[last][2] += .001
	control.emitted[last][2] += .001
	solve(lamp, false)
	solve(nil, false)
	solve(lamp, true)
	other := slices.Clone(lamp)
	other[0].Radiance[0] *= 2
	solve(nil, false)
	solve(other, false)
	solve(nil, false)
	solve(append(slices.Clone(lamp), other...), false)
	solve(nil, false)
	solve(other, true)
	solve(nil, false)
	solve(lamp, false) // the one slot was replaced by the other source
	// A cached activation must never short-circuit an exact solve.
	for _, solve := range []func([]Point) ([]matrix.Vec3, bool, error){f.Update, f.Confirm} {
		if _, _, err := f.Update(nil); err != nil {
			t.Fatal(err)
		}
		if got, changed, err := solve(lamp); err != nil || !changed || !slices.Equal(got, control.values) || directDonors(f) {
			t.Fatal("exact path reused a restart")
		}
	}
}

func TestRestartStorageAndLimits(t *testing.T) {
	faces, levels, lamp := restartScene()
	cfg := DynamicConfig{Directions: 64, Cell: .1, Orders: 8, MaxBytes: 20_000_000}
	build := func(limit int) *Dynamic {
		t.Helper()
		cfg.MaxBytes = limit
		d, err := NewDynamic(cfg)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := build(cfg.MaxBytes)
	if _, _, err := d.Update(faces, levels, lamp); err != nil {
		t.Fatal(err)
	}
	f := d.current.field
	p := f.cache.propagation
	one := d.Bytes()
	saved := p.saved
	p.saved = restartSolution{}
	charged := one - d.Bytes()
	p.saved = saved
	if charged != 2*len(f.values)*int(unsafe.Sizeof(matrix.Vec3{})) {
		t.Fatalf("restart storage charge %d", charged)
	}
	if _, _, err := build(one-1).Update(faces, levels, lamp); err == nil {
		t.Fatal("admitted a snapshot over budget")
	}
	other := slices.Clone(faces)
	other[0].Albedo[0] = .2
	for i := range other[2:] {
		for j := range other[i+2].P {
			other[i+2].P[j][2] += .25
		}
	}
	if _, _, err := d.Update(other, levels, lamp); err != nil {
		t.Fatal(err)
	}
	if d.previous == nil || d.current.field.cache.propagation.saved.valid ||
		&d.current.field.cache.propagation.saved.total[0] == &saved.total[0] {
		t.Fatal("two geometry and material snapshots shared restart state")
	}
	limited := build(d.Bytes() - 1)
	for _, pose := range [][]Triangle{faces, other} {
		if _, _, err := limited.Update(pose, levels, lamp); err != nil || limited.Bytes() > limited.config.MaxBytes {
			t.Fatal("snapshot admission failed", err)
		}
	}
	if limited.previous != nil {
		t.Fatal("retained two restart arrays beyond the snapshot limit")
	}
}

func TestRestartRejectsNonfiniteAndReusesArrays(t *testing.T) {
	f := restartField(t, false)
	_, _, lamp := restartScene()
	if _, _, err := f.Advance(lamp); err != nil {
		t.Fatal(err)
	}
	p := f.cache.propagation
	old := slices.Clone(p.saved.total)
	if n := testing.AllocsPerRun(10, func() {
		copy(f.values, p.saved.first)
		p.restart(f.cache, f.values, f.lights[0])
	}); n != 0 {
		t.Fatalf("restart hit allocated %g times", n)
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1)} {
		copy(f.values, p.saved.first)
		f.values[0][0] = matrix.Float(bad)
		p.restart(f.cache, f.values, f.lights[0])
		if !slices.Equal(old, p.saved.total) || slices.Equal(old, f.values) {
			t.Fatal("nonfinite first order entered or hit the restart slot")
		}
	}
}
