// Copyright (c) 2015-present Brent Farris. MIT License.

package gi

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Check physical identities directly. Matching a graph rebuild cannot rule
// out bugs shared by the two solvers, particularly sky and emission errors.
func dynamicFrame(t *testing.T, d *Dynamic, faces []Triangle, l Lighting, orders int) []Sample {
	t.Helper()
	samples, _, err := d.Update(faces, l, orders)
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

func TestDynamicSourceUnits(t *testing.T) {
	type v = matrix.Vec3
	const n = 4
	scene := plates()[:2]
	d, err := NewDynamic(scene, 2, n, 48, false)
	if err != nil {
		t.Fatal(err)
	}
	// The receiver at (0,-.5,0) faces +Z. Its small normal lift is below
	// the numeric tolerance. Half reflectance, open sky and no donor.
	at := Index(n, 1, 1)
	for _, c := range []struct {
		l    Lighting
		want v
	}{
		{Lighting{Sky: v{.4, .2, 1}}, v{.2, .1, .5}},
		{Lighting{Sun: v{1, .5, .25}, SunDirection: v{0, 3, 4}}, v{.4, .2, .1}},
		{Lighting{Sun: v{1, .5, .25}, SunDirection: v{0, 0, -1}}, v{}},
		{Lighting{Points: []Light{{Position: v{0, -.5, 2}, Power: v{2, 1, 4}}}}, v{.25, .125, .5}},
		{Lighting{Emission: []v{{1, .4, .2}, {}}}, v{1, .4, .2}},
	} {
		x := dynamicFrame(t, d, scene, c.l, 5)[at]
		if x.Direct.Subtract(c.want).Length() > 2e-5 || x.Indirect != (v{}) {
			t.Fatalf("lighting %+v got %+v, want %v", c.l, x, c.want)
		}
	}
}

func TestDynamicSuperposition(t *testing.T) {
	type v = matrix.Vec3
	scene := plates()
	d, err := NewDynamic(scene, 2, 5, 49, false)
	if err != nil {
		t.Fatal(err)
	}
	lights := []Light{
		{Position: v{-.23, 0, .45}, Power: v{.5, .3, .6}},
		{Position: v{.42, .1, .6}, Power: v{.1, .2, .6}},
	}
	all := Lighting{Points: lights, Sun: v{1, .4, .5}, SunDirection: v{3, 0, 2}, Sky: v{.08, .12, .23}, Emission: []v{{}, {}, {0, .2, .5}, {}}}
	// Compare the sum in linear radiance, before nonlinear contrast filtering.
	want := make([]Sample, len(scene)*Stride(5))
	for _, l := range []Lighting{
		{Points: lights[:1]}, {Points: lights[1:]},
		{Sun: all.Sun, SunDirection: all.SunDirection}, {Sky: all.Sky}, {Emission: all.Emission},
	} {
		dynamicFrame(t, d, scene, l, 3)
		var positive bool
		for i, s := range dynamicFrame(t, d, scene, l, 3) {
			want[i].Direct.AddAssign(s.Direct)
			want[i].Indirect.AddAssign(s.Indirect)
			positive = positive || s.Indirect.LengthSquared() > 0
		}
		if !positive {
			t.Fatalf("no indirect contribution from %+v", l)
		}
	}
	dynamicFrame(t, d, scene, all, 3)
	for i, x := range dynamicFrame(t, d, scene, all, 3) {
		if !(x.Direct.Subtract(want[i].Direct).Length() < 2e-5 && x.Indirect.Subtract(want[i].Indirect).Length() < 2e-5) {
			t.Fatalf("site %d all %+v independent sum %+v", i, x, want[i])
		}
	}
	// Mutate the caller-owned slices in place. Changes must invalidate both
	// temporal batches. Direct-only must never retain any previous bounces.
	lights[0].Power = v{}
	all.Emission[2] = v{}
	if _, dirty, err := d.Update(scene, all, 3); err != nil || !dirty {
		t.Fatal("edited light not observed")
	}
	lit := slices.Clone(dynamicFrame(t, d, scene, all, 3))
	for i, x := range dynamicFrame(t, d, scene, all, 0) {
		if x.Direct != lit[i].Direct || x.Indirect != (v{}) {
			t.Fatalf("direct mode site %d: %+v", i, x)
		}
	}
	dynamicFrame(t, d, scene, Lighting{}, 3)
	for _, s := range d.Filtered() {
		if s != (Sample{}) {
			t.Fatalf("stale light on blackout: %+v", s)
		}
	}
}

func TestDynamicMovingReflector(t *testing.T) {
	type v = matrix.Vec3
	const n = 6
	scene := plates()
	d, err := NewDynamic(scene, 2, n, 128, false)
	if err != nil {
		t.Fatal(err)
	}
	floor := Index(n, 1, 2)
	roof := 2*Stride(n) + Index(n, 2, 1)
	light := Lighting{
		Sun: v{0, 1, 0}, SunDirection: v{0, 0, 1},
		Points: []Light{
			{Position: v{0, 0, .5}, Power: v{1, 0, 0}},
			{Position: v{0, 0, 2}, Power: v{0, 0, 1}},
		},
	}
	sealed := dynamicFrame(t, d, scene, light, 3)
	if sealed[roof].Direct[0] <= 0 || sealed[floor].Indirect[0] <= 0 || sealed[floor].Direct[1] != 0 || sealed[floor].Direct[2] != 0 {
		t.Fatalf("missing moving receiver, bounce or shadow: %+v %+v", sealed[roof], sealed[floor])
	}
	// Only the material changes. It still blocks both external sources.
	scene[2].Albedo, scene[3].Albedo = v{}, v{}
	black := dynamicFrame(t, d, scene, light, 3)
	if d.Repaired() != 0 || black[floor].Indirect != (v{}) || black[floor].Direct[1] != 0 || black[floor].Direct[2] != 0 {
		t.Fatal("black reflector retained energy, lost shadow or retraced geometry")
	}
	copy(scene[2:], plates()[2:])
	for i := 2; i < 4; i++ {
		for j := range 3 {
			scene[i].P[j][0] += 3
		}
	}
	moved := dynamicFrame(t, d, scene, light, 3)
	if moved[floor].Direct[1] != .5 || moved[floor].Direct[2] <= 0 || moved[roof].Direct[0] <= 0 {
		t.Fatalf("failed disocclusion or moved receiver: %+v %+v", moved[floor], moved[roof])
	}
	clear(scene[2:])
	light.Emission = []v{{}, {}, {1, 1, 1}, {1, 1, 1}}
	for i, x := range dynamicFrame(t, d, scene, light, 3) {
		if x.Indirect != (v{}) || i >= 2*Stride(n) && x.Direct != (v{}) {
			t.Fatalf("deleted emitter leaked: %d %+v", i, x)
		}
	}
	copy(scene[2:], plates()[2:])
	if dynamicFrame(t, d, scene, light, 3)[floor].Indirect[1] <= 0 {
		t.Fatal("reinserted emitter missing")
	}
	dynamicFrame(t, d, scene, light, 3)
	if _, dirty, err := d.Update(scene, light, 3); err != nil || dirty || d.Repaired() != 0 {
		t.Fatal("stopped scene did not settle")
	}
}

func TestDynamicSkyAndEmitterPartition(t *testing.T) {
	// A black overhead panel emits exactly the background radiance. For
	// each floor direction, the sky and panel terms must partition unity.
	// Moving, folding and deleting the panel cannot change the total.
	type v = matrix.Vec3
	const n = 5
	scene := plates()
	scene[2].Albedo, scene[3].Albedo = v{}, v{}
	d, err := NewDynamic(scene, 2, n, 64, false)
	if err != nil {
		t.Fatal(err)
	}
	white := matrix.Vec3One()
	l := Lighting{Sky: white, Emission: []v{{}, {}, white, white}}
	for k := 0; k < 4; k++ {
		switch k {
		case 1:
			scene[2].P[2][2] = 1.4
		case 2:
			clear(scene[2:])
		case 3:
			copy(scene[2:], plates()[2:])
			scene[2].Albedo, scene[3].Albedo = v{}, v{}
		}
		dynamicFrame(t, d, scene, l, 5)
		settled := dynamicFrame(t, d, scene, l, 5)
		var sum matrix.Float
		for i, x := range settled[:2*Stride(n)] {
			if x.Direct.Add(x.Indirect) != matrix.Vec3Half() {
				t.Fatalf("sky and emitter at edit %d site %d: %+v", k, i, x)
			}
			sum += x.Indirect[0]
		}
		if (sum > 0) == (k == 2) {
			t.Fatalf("incorrect emitter participation at edit %d", k)
		}
	}
}

func TestDynamicBadUpdate(t *testing.T) {
	type v = matrix.Vec3
	scene := plates()
	d, err := NewDynamic(scene, 2, 4, 32, false)
	if err != nil {
		t.Fatal(err)
	}
	l := Lighting{Sky: matrix.Vec3One()}
	dynamicFrame(t, d, scene, l, 3)
	expected := slices.Clone(dynamicFrame(t, d, scene, l, 3))
	size := d.Bytes()
	for _, bad := range []Lighting{
		{Sky: matrix.Vec3Inf(1)}, {SunDirection: matrix.Vec3NaN()},
		{Sun: matrix.Vec3One()}, {Points: make([]Light, 33)},
		{Points: []Light{{Position: matrix.Vec3NaN()}}},
		{Emission: []v{{}}}, {Emission: []v{{}, {}, {}, {-1, 1, 1}}},
	} {
		if _, dirty, err := d.Update(scene, bad, 3); err == nil || dirty {
			t.Fatal("bad lights accepted")
		}
	}
	for _, order := range []int{-1, 6} {
		if _, dirty, err := d.Update(scene, l, order); err == nil || dirty {
			t.Fatal("bad bounce count accepted")
		}
	}
	got, dirty, err := d.Update(scene, l, 3)
	if err != nil || dirty || !slices.Equal(got, expected) || d.Bytes() != size {
		t.Fatal("last valid frame lost")
	}
}

func TestDynamicDivider(t *testing.T) {
	type v = matrix.Vec3
	const n = 8
	scene := append(plates(), Triangle{}, Triangle{})
	d, err := NewDynamic(scene, 4, n, 48, false)
	if err != nil {
		t.Fatal(err)
	}
	l := Lighting{Points: []Light{{Position: v{-.5, 0, .5}, Power: matrix.Vec3One()}}}
	// One continuous floor and ceiling, split by a moving off-grid wall.
	// Probe interior sites on opposite sides before and after each edit.
	left, right := Stride(n)+Index(n, 2, 3), Index(n, 4, 2)
	open := slices.Clone(dynamicFrame(t, d, scene, l, 5))
	if open[right].Direct[0] <= 0 || open[right].Indirect[0] <= 0 {
		t.Fatal("missing positive control")
	}
	for _, x := range []matrix.Float{.07, -.03, .11} {
		scene[4] = Triangle{P: [3]v{{x, -1, 0}, {x, 1, 0}, {x, 1, 1}}}
		scene[5] = Triangle{P: [3]v{{x, -1, 0}, {x, 1, 1}, {x, -1, 1}}}
		for range 3 {
			raw := dynamicFrame(t, d, scene, l, 5)
			for _, samples := range [][]Sample{raw, d.Filtered()} {
				if samples[left].Direct[0] <= 0 || samples[left].Indirect[0] <= 0 || samples[right] != (Sample{}) {
					t.Fatalf("wall %g left %+v right %+v", x, samples[left], samples[right])
				}
			}
		}
	}
	clear(scene[4:])
	if !slices.Equal(open, dynamicFrame(t, d, scene, l, 5)) {
		t.Fatal("removal failed to restore initial light")
	}
}
