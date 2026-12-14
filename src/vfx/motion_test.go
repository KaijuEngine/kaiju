package vfx

import (
	"math"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func TestMotionValidation(t *testing.T) {
	for _, bad := range []Motion{
		{Type: "unknown"},
		{Type: "drag", Strength: -1},
		{Type: "drag", Strength: matrix.NaN()},
		{Type: "drag", Speed: 1},
		{Type: "drag", Seed: 1},
		{Type: "turbulence", Strength: 1},
		{Type: "turbulence", Frequency: matrix.Inf(1)},
		{Type: "turbulence", Frequency: 1, Speed: matrix.NaN()},
		{Type: "turbulence", Frequency: 1, Axis: matrix.Vec3Up()},
		{Type: "vortex", Strength: 1},
		{Type: "vortex", Strength: 1, Axis: matrix.Vec3{matrix.NaN(), 0, 0}},
		{Type: "vortex", Strength: 200, Axis: matrix.Vec3Up()},
	} {
		e := fixture()
		e.Layers[0].Motion = []Motion{{Type: "drag", Strength: 1}, bad}
		if _, err := Compile(e); err == nil || !strings.Contains(err.Error(), "motion[1]") {
			t.Errorf("expected motion[1] error for %+v, got %v", bad, err)
		}
	}
	if _, err := compileMotion(make([]Motion, maxMotionOps+1)); err == nil {
		t.Fatal("accepted oversized motion list")
	}
}

func TestMotionDrag(t *testing.T) {
	e := fixture()
	e.Layers[0].Lifetime = matrix.Vec2{2, 2}
	e.Layers[0].Motion = []Motion{{Type: "drag", Strength: math.Ln2}}
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	e.Layers[0].Motion[0].Strength = 0
	for range tickRate + 1 { // first tick spawns
		h.Step(Tick, matrix.Vec3{})
	}
	if !matrix.Vec3Approx(h.Sprites(0)[0].Velocity, matrix.Vec3{0, .5, 0}) {
		t.Fatal("drag should halve velocity after one second")
	}
}

func TestVortexOrbit(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Lifetime = matrix.Vec2{5, 5}
	l.Offset = matrix.Vec3{3, 0, -1}
	l.Motion = []Motion{{Type: "vortex", Axis: matrix.Vec3{0, 2, 0}, Strength: -math.Pi / 2}}
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	origin := matrix.Vec3{-1, 2, 0}
	center := origin.Add(l.Offset)
	h.Step(Tick, origin.Add(matrix.Vec3Right()))
	for i := 1; i <= tickRate*4; i++ {
		h.Step(Tick, origin)
		tm := matrix.Float(i) * Tick
		angle := tm * (math.Pi / 2)
		want := center.Add(matrix.Vec3{matrix.Cos(angle), tm, matrix.Sin(angle)})
		if got := h.Sprites(0)[0].Position; !matrix.Vec3Approx(got, want) {
			t.Fatalf("tick %d: got %v, want %v", i, got, want)
		}
	}
}

func TestTurbulenceCoherenceAndOrder(t *testing.T) {
	wind := Motion{Type: "turbulence", Strength: 2.5, Frequency: 1, Speed: .55, Seed: 123}
	drag := Motion{Type: "drag", Strength: math.Ln2 * tickRate}
	e := fixture()
	e.Layers[0].Motion = []Motion{drag, wind}
	p := mustCompile(t, e)
	sample := func(p *Plan, x, seconds matrix.Float) matrix.Vec3 {
		b := Sprite{Position: matrix.Vec3{x, 0, -3}}
		sim := simulation{layer: &p.layers[0], seconds: seconds, stream: &stream{motionSeed: foldSeed(p.layers[0].seed)}}
		sim.applyMotion(&b, 1, tickRate)
		return b.Velocity
	}
	base := sample(p, -1, 0)
	if !validVector(base) || base == (matrix.Vec3{}) || base != sample(p, -1, 0) {
		t.Fatal("invalid or unstable noise", base)
	}
	for _, x := range []matrix.Float{-1.0001, -.9999} {
		if !matrix.Vec3Approx(sample(p, x, 0), base) {
			t.Fatal("discontinuous noise at negative cell boundary")
		}
	}
	if sample(p, -1, 1) == base || !matrix.Vec3Approx(sample(p, -1, .0001), base) {
		t.Fatal("field should drift smoothly over time")
	}
	e.Layers[0].Motion = []Motion{wind, drag}
	if got := sample(mustCompile(t, e), -1, 0); !matrix.Vec3Approx(got, base.Scale(.5)) {
		t.Fatal("order should affect drag", got, base)
	}
	e.Layers[0].Motion = []Motion{wind}
	e.Layers[0].Motion[0].Seed++
	if sample(mustCompile(t, e), -1, 0) == base {
		t.Fatal("motion seed ignored")
	}
	e.Layers[0].Motion[0] = wind
	e.Seed++
	if sample(mustCompile(t, e), -1, 0) == base {
		t.Fatal("effect seed ignored")
	}
}

func motionPlayer(t testing.TB) Player {
	t.Helper()
	e := fixture()
	e.Layers[0].Motion = []Motion{
		{Type: "vortex", Axis: matrix.Vec3Up(), Strength: 3},
		{Type: "turbulence", Strength: 2.5, Frequency: 1.2, Speed: .55},
		{Type: "drag", Strength: .3},
	}
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	for range tickRate {
		h.Step(Tick, matrix.Vec3{})
	}
	return h
}

func TestMotionZeroAllocs(t *testing.T) {
	h := motionPlayer(t)
	if n := testing.AllocsPerRun(120, func() {
		h.Step(Tick, matrix.Vec3{})
	}); n != 0 {
		t.Fatalf("%v allocations per tick", n)
	}
}

func BenchmarkMotion(b *testing.B) {
	h := motionPlayer(b)
	b.ReportAllocs()
	for b.Loop() {
		h.Step(Tick, matrix.Vec3{})
	}
}
