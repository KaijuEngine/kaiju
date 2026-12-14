package vfx

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestScheduledEmission(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Rate = 30
	l.Emission = Emission{
		Delay: 2 * Tick, Duration: 3 * Tick, Loop: true,
		Bursts: []Burst{{Time: 2 * Tick, Count: 3}, {Count: 2}, {Time: 0.001, Count: 1}},
	}
	p := mustCompile(t, e)
	if l.Emission.Bursts[0].Time != 2*Tick {
		t.Fatal("compiler reordered source bursts")
	}
	l.Emission.Bursts[0].Count = 48
	h, _ := p.NewPool(1).Acquire()
	// Delay applies only to the first cycle. The second starts with half a
	// particle left from the continuous rate, so births alternate 1,0,1.
	for i, want := range []int{0, 0, 3, 4, 7, 11, 11, 15} {
		h.Step(Tick, matrix.Vec3Zero())
		if got := len(h.Sprites(0)); got != want {
			t.Fatalf("tick %d: got %d, want %d", i, got, want)
		}
	}
	want := slices.Clone(h.Sprites(0))
	h.Restart()
	for range 4 {
		h.Step(2*Tick, matrix.Vec3Zero())
	}
	if !slices.Equal(h.Sprites(0), want) {
		t.Fatal("restart or frame grouping changed the result")
	}
}

func TestOneShotEmission(t *testing.T) {
	p, err := Parse([]byte(`{"version":1,"name":"Pulse","layers":[{
		"name":"Flash","capacity":4,"lifetime":[0.1,0.1],
		"emission":{"bursts":[{"count":7},{"time":0.1,"count":2}]},
		"appearance":{"shape":"glow","size":[1],"color":["#ffffff"]}
	}]}`))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := p.NewPool(1).Acquire()
	for i, want := range []int{4, 4, 4, 4, 4, 4, 2, 2, 2, 2, 2, 2, 0} {
		h.Step(Tick, matrix.Vec3Zero())
		if got := len(h.Sprites(0)); got != want || h.Dropped(0) != 3 {
			t.Fatalf("tick %d: got %d live, %d dropped", i, got, h.Dropped(0))
		}
	}
}

func TestDurationStopsBirthsOnly(t *testing.T) {
	e := fixture()
	e.Layers[0].Emission.Duration = 0.05
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	for range 60 {
		h.Step(Tick, matrix.Vec3Zero())
	}
	if got := len(h.Sprites(0)); got != 3 {
		t.Fatalf("got %d, want 3", got)
	}
	for range 3 {
		h.Step(Tick, matrix.Vec3Zero())
	}
	if len(h.Sprites(0)) != 0 || !h.Finished() {
		t.Fatal("emission stopped aging particles")
	}
}

func TestStopAndDrain(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Lifetime = matrix.Vec2{2 * Tick, 2 * Tick}
	l.Rate = 0
	l.Emission = Emission{Delay: Tick, Bursts: []Burst{{Count: 1}, {Time: 4 * Tick, Count: 3}}}
	pool := mustCompile(t, e).NewPool(1)
	h, _ := pool.Acquire()
	for i := range 8 {
		if h.Finished() {
			t.Fatalf("finished before tick %d", i)
		}
		h.Step(Tick, matrix.Vec3Zero())
	}
	if !h.Finished() {
		t.Fatal("one-shot did not drain")
	}
	h.Restart()
	h.Step(2*Tick, matrix.Vec3Zero())
	h.Stop()
	if h.Finished() || len(h.Sprites(0)) != 1 {
		t.Fatal("Stop discarded live particles")
	}
	h.Step(2*Tick, matrix.Vec3Zero())
	if !h.Finished() {
		t.Fatal("Stop kept a future burst alive")
	}
	h.Release()
	next, _ := pool.Acquire()
	h.Stop()
	if !h.Finished() || next.Finished() {
		t.Fatal("stale stop altered re-leased player")
	}
}

func TestEmissionZeroAllocs(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Radius = 1
	l.Emission = Emission{Shape: "ball", Duration: 0.001, Loop: true, Bursts: []Burst{{Count: 2}}}
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	if n := testing.AllocsPerRun(50, func() {
		h.Restart()
		h.Step(2*Tick, matrix.Vec3Zero())
	}); n != 0 {
		t.Fatalf("%v allocations per loop", n)
	}
	if got := len(h.Sprites(0)); got != 6 {
		t.Fatalf("sub-tick loop duration: got %d, want 6", got)
	}
}

func TestRejectInvalidEmission(t *testing.T) {
	for _, rate := range []matrix.Float{-1, 0, MaxParticles + 1, matrix.Inf(1), matrix.NaN()} {
		e := fixture()
		e.Layers[0].Rate = rate
		if _, err := Compile(e); err == nil {
			t.Errorf("accepted rate %v without bursts", rate)
		}
	}
	for _, invalid := range []Emission{
		{Shape: "unknown"}, {Loop: true}, {Delay: -1}, {Delay: matrix.NaN()},
		{Duration: matrix.Inf(1)}, {Duration: -1},
		{Bursts: []Burst{{Time: -1, Count: 1}}},
		{Bursts: []Burst{{Time: matrix.NaN(), Count: 1}}},
		{Bursts: []Burst{{Count: 0}}},
		{Bursts: []Burst{{Count: MaxParticles + 1}}},
		{Bursts: []Burst{{Count: MaxParticles}, {Time: 0.001, Count: 1}}},
		{Duration: 1, Bursts: []Burst{{Time: 1, Count: 1}}},
		{Duration: 1, Bursts: []Burst{{Time: 0.999, Count: 1}}},
	} {
		e := fixture()
		e.Layers[0].Emission = invalid
		if _, err := Compile(e); err == nil {
			t.Errorf("accepted invalid emission %+v", invalid)
		}
	}
}

func TestBurstLimit(t *testing.T) {
	e := fixture()
	bursts := make([]Burst, maxBursts+1)
	for i := range bursts {
		bursts[i].Count = 1
	}
	e.Layers[0].Emission.Bursts = bursts[:maxBursts]
	mustCompile(t, e)
	e.Layers[0].Emission.Bursts = bursts
	if _, err := Compile(e); err == nil {
		t.Fatal("accepted excess burst entries before merging")
	}
}

func TestSpawnDistributions(t *testing.T) {
	const n = 4096
	for _, tc := range []struct {
		shape                                string
		meanSquaredRadius, meanSquaredHeight matrix.Float
	}{
		{"", 0.5, 0}, {"disk", 0.5, 0}, {"ring", 1, 0},
		{"sphere", 1, 1.0 / 3}, {"ball", 0.6, 0.2},
	} {
		e := fixture()
		l := &e.Layers[0]
		l.Rate, l.Capacity, l.Radius = 0, n, 2
		l.Offset = matrix.Vec3{-1, 2, 1}
		l.Emission = Emission{Shape: tc.shape, Bursts: []Burst{{Count: n}}}
		origin := matrix.Vec3{4, 1, -1}
		h, _ := mustCompile(t, e).NewPool(1).Acquire()
		h.Step(Tick, origin)
		var r2, y2 matrix.Float
		for _, b := range h.Sprites(0) {
			d := b.Position.Subtract(origin.Add(l.Offset)).Scale(1 / l.Radius)
			r := d.Dot(d)
			if !(r <= 1.00001) || (tc.meanSquaredRadius == 1 && r < 0.99999) || (tc.meanSquaredHeight == 0 && d[1] != 0) {
				t.Fatalf("%q out of bounds: %v", tc.shape, d)
			}
			r2 += r / n
			y2 += d[1] * d[1] / n
		}
		if matrix.Abs(r2-tc.meanSquaredRadius) > 0.025 || matrix.Abs(y2-tc.meanSquaredHeight) > 0.025 {
			t.Errorf("%q unexpected distribution: radius² %f, height² %f", tc.shape, r2, y2)
		}
	}
}
