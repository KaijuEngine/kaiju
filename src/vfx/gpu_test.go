package vfx

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestGPUProceduralLayout(t *testing.T) {
	if unsafe.Sizeof(matrix.Float(0)) != 4 {
		t.Skip("Vulkan VFX requires 32-bit sprites")
	}
	var m GPUMotion
	if unsafe.Sizeof(m) != 48 || unsafe.Offsetof(m.Axis) != 16 || unsafe.Offsetof(m.Inward) != 28 ||
		unsafe.Offsetof(m.Seed) != 32 || unsafe.Offsetof(m.PointOffset) != 36 ||
		unsafe.Offsetof(m.PointCount) != 40 || unsafe.Offsetof(m.Side) != 44 || unsafe.Sizeof(matrix.Vec4{}) != 16 {
		t.Fatal("motion and point layout differs from vfx.comp")
	}
}

func TestGPUProceduralStack(t *testing.T) {
	e := parameterFixture()
	l := &e.Layers[0]
	l.Lifetime = matrix.Vec2{4, 4}
	l.Motion = []Motion{
		{Type: "attract", Strength: 60, Center: matrix.Vec3{1, 2, 3}, Radius: 4},
		{Type: "repel", Strength: 30, Center: matrix.Vec3{-1, 0, 2}},
		{Type: "oscillate", Strength: .3, Frequency: 2, Axis: matrix.Vec3{0, 0, 2}},
		{Type: "curl", Strength: 15, Frequency: 1.5, Speed: -.5, Seed: 91},
		{Type: "spline", Strength: 1, Points: []matrix.Vec3{{}, {1, 2, 3}}},
		{Type: "morph", Strength: .5, Points: []matrix.Vec3{{-1, 2, -3}, {4, 5, 6}, {7, 8, 9}}},
		{Type: "field", Strength: 30, Radius: 3, Center: matrix.Vec3{0, 2, 0}, Points: make([]matrix.Vec3, 8)},
		{Type: "flock", Strength: 6, Radius: 2},
		{Type: "drag", Strength: .5},
	}
	for i := range l.Motion[6].Points {
		l.Motion[6].Points[i] = matrix.Vec3{matrix.Float(i), 3, -4}
	}
	// Binding individual strengths still requires per-tick parameter history.
	bound := l.Clone("Bound")
	bound.Bindings = []Binding{{"charge", "motion.3.strength"}}
	long := l.Clone("Long")
	long.Lifetime = matrix.Vec2{4 + Tick, 4 + Tick}
	variable := l.Clone("Variable")
	variable.Lifetime[0] = 2
	e.Add(bound, long, variable)
	plan := mustCompile(t, e)
	count := 0
	for i, req := range plan.GPULayers(2, 1) {
		count++
		if i != 0 || req.PointCount != 13 || !req.Flock || !req.Procedural || req.Analytical || req.HistoryCapacity != 240 {
			t.Fatalf("unexpected layer %d requirements %+v", i, req)
		}
	}
	if count != 1 {
		t.Fatalf("expected one GPU layer, got %d", count)
	}
	pool := plan.NewGPUPool(2, 1)
	a, _ := pool.Acquire()
	b, _ := pool.Acquire()
	for i := range plan.Layers() {
		if (a.GPUStream(i) != nil) != (i == 0) || (b.GPUStream(i) != nil) != (i == 0) {
			t.Fatalf("GPU selection differs from requirements for %s", plan.LayerName(i))
		}
	}
	g, other := a.GPUStream(0).Plan, b.GPUStream(0).Plan
	if g == other || !g.Flock || !g.Procedural || g.Analytical || len(g.Points) != 13 || len(other.Points) != 13 ||
		&g.Points[0] != &other.Points[0] || len(g.Motion) != len(l.Motion) {
		t.Fatal("expected private curves and shared motion points")
	}
	for i, kind := range [...]uint32{3, 4, 5, 6, 7, 8, 9, 10, 0} {
		if g.Motion[i].Kind != kind {
			t.Fatalf("op %d got kind %d, want %d", i, g.Motion[i].Kind, kind)
		}
	}
	m := g.Motion
	if m[0].Gain != 1 || m[0].Axis != l.Motion[0].Center || m[0].Inward != 4 ||
		m[1].Gain != -.5 || m[1].Axis != l.Motion[1].Center || m[1].Inward != 0 ||
		m[2].Axis != (matrix.Vec3{0, 0, 1}) || m[2].Frequency != plan.layers[0].motion[2].frequency ||
		m[3].Gain != .25 || m[3].Frequency != 1.5 || m[3].Speed != -.5 || m[3].Seed != 91 ||
		m[6].Axis != l.Motion[6].Center || m[6].Inward != 3 || m[6].Side != 2 || m[7].Inward != 2 {
		t.Fatal("incorrect GPU motion constants", m)
	}
	offset := 0
	for _, i := range []int{4, 5, 6} {
		if int(m[i].PointOffset) != offset || int(m[i].PointCount) != len(l.Motion[i].Points) {
			t.Fatalf("incorrect point range for op %d: %+v", i, m[i])
		}
		for _, p := range l.Motion[i].Points {
			if g.Points[offset] != (matrix.Vec4{p[0], p[1], p[2], 0}) {
				t.Fatalf("incorrect point at %d: %v", offset, g.Points[offset])
			}
			offset++
		}
	}
	if n := testing.AllocsPerRun(250, func() {
		a.SetFloat("charge", .5)
		a.Step(Tick, matrix.Vec3{})
		b.Step(Tick, matrix.Vec3{})
	}); n != 0 {
		t.Fatalf("%g allocations per tick", n)
	}
	if g.Curve[0].Width != .5 || other.Curve[0].Width != 1 || a.Live(0) != 60 || b.Live(0) != 60 {
		t.Fatal("unexpected per-lease controls or live counts")
	}
}

func TestGPUFlockSurvivors(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Capacity, l.Rate = 4, 0
	l.Lifetime = matrix.Vec2{2.5 * Tick, 2.5 * Tick}
	l.Emission = Emission{Loop: true, Duration: 5 * Tick,
		Bursts: []Burst{{Count: 2}, {Time: Tick, Count: 1}, {Time: 2 * Tick, Count: 2}, {Time: 3 * Tick, Count: 3}}}
	other := l.Clone("Non-flock")
	l.Motion = []Motion{{Type: "flock", Strength: 1, Radius: 1}}
	e.Add(other)
	h, _ := mustCompile(t, e).NewGPUPool(1, 1).Acquire()
	g, regular := h.GPUStream(0), h.GPUStream(1)
	if g.HistoryCapacity() != 3 || regular.survivors != nil {
		t.Fatal("unexpected flock history allocation")
	}
	// Accepted births are 2, 1, 1, 2, 0 in each cycle. Age two includes
	// neighbors which have expired by the time we read the ring.
	want := []int{0, 2, 3, 2, 3, 2, 2, 3, 2, 3, 2}
	for tick := range want {
		h.Step(Tick, matrix.Vec3{})
		for age := -1; age <= 3; age++ {
			n := 0
			if age >= 0 && age <= tick && age < 3 {
				n = want[tick-age]
			}
			if got := g.FlockSurvivors(age); got != n || regular.FlockSurvivors(age) != 0 {
				t.Fatalf("tick %d age %d got %d survivors, want %d", tick, age, got, n)
			}
		}
	}
	h.Restart()
	if g.FlockSurvivors(0) != 0 || g.FlockSurvivors(1) != 0 {
		t.Fatal("restart exposed stale neighbors")
	}
}

func TestGPUHistoryMatchesCPU(t *testing.T) {
	// A moving emitter with quiet ticks, fractional lifetime/rate, looping
	// bursts, variable wind and a deliberately undersized pool. Reconstruct
	// the CPU cohort counts from each particle's normalized age.
	e := fixture()
	l := &e.Layers[0]
	l.Capacity, l.Rate = 7, 16.25
	l.Lifetime = matrix.Vec2{5.5 * Tick, 5.5 * Tick}
	l.Offset = matrix.Vec3{0, 2, 0}
	l.Acceleration = matrix.Vec3{0, -3, 0}
	l.WindResponse = .5
	l.Emission = Emission{Delay: 4 * Tick, Loop: true, Duration: 11 * Tick,
		Bursts: []Burst{{Count: 5}, {Time: 3 * Tick, Count: 6}}}
	p := mustCompile(t, e)
	cpu, _ := p.NewPool(1).Acquire()
	gpu, _ := p.NewGPUPool(1, 1).Acquire()
	g := gpu.GPUStream(0)
	if g == nil || g.HistoryCapacity() != 6 || g.Plan.Analytical || g.Generation == 0 {
		t.Fatal("bad GPU stream")
	}
	for step := range 96 {
		if step == 90 {
			cpu.Stop()
			gpu.Stop()
		}
		origin := matrix.Vec3{0, 0, matrix.Float(step)}
		wind := matrix.Vec3{matrix.Float(2 * step), 0, 0}
		for _, player := range []Player{cpu, gpu} {
			player.SetWind(wind)
			player.Step(Tick, origin)
		}
		if gpu.Live(0) != len(cpu.Sprites(0)) || gpu.Dropped(0) != cpu.Dropped(0) || gpu.Finished() != cpu.Finished() {
			t.Fatalf("step %d CPU %d/%d vs GPU %d/%d", step, cpu.Live(0), cpu.Dropped(0), gpu.Live(0), gpu.Dropped(0))
		}
		if gpu.Finished() {
			break
		}
		older, newer := g.History()
		history := slices.Concat(older, newer)
		if g.Tick != uint64(step) || len(history) != min(6, step+1) {
			t.Fatalf("step %d tick %d records %d", step, g.Tick, len(history))
		}
		serial := g.NextSerial - uint64(g.Live)
		for j, tick := range history {
			age := len(history) - 1 - j
			index := matrix.Float(step - age)
			if tick.Origin != (matrix.Vec3{0, 2, index}) || tick.Acceleration != (matrix.Vec3{index, -3, 0}) {
				t.Fatalf("tick %v lost transform or wind %+v", index, tick)
			}
			want := uint32(0)
			for _, b := range cpu.Sprites(0) {
				if int(matrix.Round(b.Age*g.Plan.Lifetime)) == age {
					want++
				}
			}
			if tick.First != uint32(serial) || tick.Count != want {
				t.Fatalf("step %d age %d got %d/%d, want %d/%d", step, age, tick.First, tick.Count, serial, want)
			}
			serial += uint64(want)
		}
	}
	if !gpu.Finished() || gpu.Dropped(0) == 0 {
		t.Fatal("expected overflow followed by drain")
	}
}

func TestGPUPlanAndFallback(t *testing.T) {
	e := fixture()
	base := &e.Layers[0]
	base.Capacity, base.WindResponse = 16384, 0
	base.Emission.Shape = "ball"
	stateful := base.Clone("Motion")
	stateful.Motion = []Motion{
		{Type: "drag", Strength: 1},
		{Type: "turbulence", Frequency: 2, Speed: 1, Seed: 67, Strength: .33},
		{Type: "vortex", Axis: matrix.Vec3Up(), Strength: -.5},
	}
	long := base.Clone("Long")
	long.Lifetime = matrix.Vec2{70, 70}
	longMotion := stateful.Clone("Long motion")
	longMotion.Lifetime = matrix.Vec2{5, 5}
	e.Add(stateful, long, longMotion, Shockwave("Tiny"), Smoke("Variable"), Beam("Beam"),
		Ribbon("Ribbon"), Mesh("Mesh"), Decal("Decal"), Distortion("Distortion"), Light("Light"))
	p := mustCompile(t, e)
	if !p.HasGPULayers(1, 16384) || p.HasGPULayers(1, 16385) {
		t.Fatal("incorrect capacity filter")
	}
	h, _ := p.NewGPUPool(1, 16384).Acquire()
	forced, _ := p.NewGPUPool(1, 1).Acquire()
	for i, req := range p.GPULayers(1, 1) {
		g := forced.GPUStream(i).Plan
		variable := i == 5 || i == 8 // Smoke and mesh
		if req.Variable != variable || g.Variable != variable || req.Procedural != variable ||
			req.Flock || req.PointCount != 0 || g.Procedural != variable || g.Flock || len(g.Points) != 0 {
			t.Fatalf("unexpected procedural pipeline for %s", p.LayerName(i))
		}
	}
	for i := range p.Layers() {
		if (h.GPUStream(i) != nil) != (i < 2) || (forced.GPUStream(i) != nil) != (i < 2 || i == 4 || i == 5 || i == 8) {
			t.Fatalf("wrong execution path for %s", p.LayerName(i))
		}
	}
	if g := h.GPUStream(0).Plan; !g.Analytical || g.Spawn != 3 || g.Curve[0].Width != 1 ||
		g.Curve[255].Width != 2 || g.Curve[255].Color[3] != 0 {
		t.Fatal("wrong ballistic plan")
	}
	g := h.GPUStream(1).Plan
	if g.Analytical || len(g.Motion) != 3 || g.Motion[1].Seed != 67 || g.Motion[2].Kind != 2 ||
		g.Motion[2].Axis != matrix.Vec3Up() || g.Motion[2].Gain >= 0 {
		t.Fatal("wrong motion plan")
	}
	h.Step(Tick, matrix.Vec3Zero())
	if h.Live(0) != 1 || h.Sprites(0) != nil || h.RenderSprites(0) != nil || cap(h.slot.streams[0].life) != 0 || cap(h.Sprites(4)) != 1 {
		t.Fatal("mixed CPU/GPU storage")
	}
}

func TestGPUStreamBudget(t *testing.T) {
	l := Shockwave("First")
	l.Lifetime = matrix.Vec2{4096 * Tick, 4096 * Tick}
	p := mustCompile(t, NewEffect("Budget", l, l.Clone("Second"), l.Clone("Third")))
	for _, count := range []int{32, 64, 65} {
		pool := p.NewGPUPool(count, 1)
		if p.HasGPULayers(count, 1) != (count <= 64) {
			t.Fatalf("unexpected device query for %d leases", count)
		}
		records := 0
		for range count {
			h, _ := pool.Acquire()
			for j := range p.Layers() {
				g := h.GPUStream(j)
				if (g != nil) != (j < 64/count) {
					t.Fatalf("unexpected backend for layer %d with %d leases", j, count)
				}
				if g != nil {
					records += g.HistoryCapacity()
				}
			}
		}
		if records > 64*4096 {
			t.Fatalf("reserved %d tick records", records)
		}
	}
}

func TestGPURestartReleaseAndSerialWrap(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Lifetime = matrix.Vec2{Tick / 2, Tick / 2}
	l.Capacity, l.Rate = 3, 180
	pool := mustCompile(t, e).NewGPUPool(2, 1)
	a, _ := pool.Acquire()
	b, _ := pool.Acquire()
	g := a.GPUStream(0)
	if g == b.GPUStream(0) || g.Plan != b.GPUStream(0).Plan {
		t.Fatal("expected private streams sharing one plan")
	}
	g.NextSerial = 1<<32 - 2
	a.Step(Tick, matrix.Vec3Zero())
	a.Step(Tick, matrix.Vec3One())
	older, newer := g.History()
	if len(older) != 1 || len(newer) != 0 || older[0].First != 1 || g.NextSerial != 1<<32+4 || g.Live != 3 {
		t.Fatal("serial wrap corrupted live interval")
	}
	generation := g.Generation
	a.Restart()
	older, newer = g.History()
	if len(older)+len(newer) != 0 || g.Generation == generation || g.Live != 0 || g.NextSerial != 0 {
		t.Fatal("restart did not invalidate history")
	}
	generation = g.Generation
	a.Step(Tick, matrix.Vec3One())
	a.Release()
	if g.Live != 0 || a.GPUStream(0) != nil {
		t.Fatal("released GPU stream remained active")
	}
	c, _ := pool.Acquire()
	if c.GPUStream(0) != g || g.Generation == generation {
		t.Fatal("reacquisition did not invalidate persistent state")
	}
	if n := testing.AllocsPerRun(50, func() {
		c.Restart()
		c.Step(.25, matrix.Vec3Zero())
		c.Stop()
		c.Step(Tick, matrix.Vec3Zero())
		c.Release()
		c, _ = pool.Acquire()
	}); n != 0 {
		t.Fatalf("%g allocations per playback", n)
	}
}

func TestGPUMultiMillionSchedule(t *testing.T) {
	// At 4 Mi births/s the tick directory's low serial word wraps after
	// only 1024 seconds. Use quarter births/s so expected totals can be
	// computed in integers even for the largest fractional float32 rate.
	for _, quarters := range []uint64{4 * 4_194_304, 4*4_194_304 - 1, 4 * 2_000_003} {
		e := fixture()
		l := &e.Layers[0]
		l.Capacity, l.Rate = int((quarters+3)/4), matrix.Float(quarters)/4
		l.WindResponse = 0
		p := mustCompile(t, e)
		pool := p.NewGPUPool(1, 16384)
		h, _ := pool.Acquire()
		g := h.GPUStream(0)
		if g == nil || g.HistoryCapacity() != tickRate || cap(pool.sim.live) != 0 || h.Sprites(0) != nil {
			t.Fatal("expected only one second of GPU birth records")
		}
		total := func(ticks uint64) uint64 { return ticks * quarters / (4 * tickRate) }
		for tick := uint64(1); tick <= (1<<32)*4*tickRate/quarters+tickRate; tick++ {
			h.Step(Tick, matrix.Vec3Zero())
			next := total(tick)
			live := next - total(max(tick, tickRate)-tickRate)
			if g.NextSerial != next || uint64(g.Live) != live || h.Dropped(0) != 0 {
				t.Fatalf("rate %v tick %d: serial %d/%d, live %d/%d, dropped %d",
					l.Rate, tick, g.NextSerial, next, g.Live, live, h.Dropped(0))
			}
			if next >= 1<<32 {
				old, _ := g.History()
				if old[0].First != uint32(next-live) {
					t.Fatalf("rate %v tick %d: incorrect oldest birth after rollover", l.Rate, tick)
				}
			}
		}
		generation := g.Generation
		h.Restart()
		h.Step(Tick, matrix.Vec3Zero())
		if g.Generation == generation || g.NextSerial != total(1) || uint64(g.Live) != total(1) {
			t.Fatal("restart retained births or fractional carry")
		}
	}
}

func TestGPUMultiMillionBurst(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Capacity, l.Rate = MaxParticles, MaxParticles
	l.Emission.Bursts = []Burst{{Count: MaxParticles}}
	p := mustCompile(t, e)
	h, _ := p.NewGPUPool(1, 1).Acquire()
	for range tickRate {
		h.Step(Tick, matrix.Vec3Zero())
	}
	if h.Live(0) != MaxParticles || h.Dropped(0) != MaxParticles || p.layers[0].peak() != 2*MaxParticles {
		t.Fatalf("live %d dropped %d peak %d", h.Live(0), h.Dropped(0), p.layers[0].peak())
	}
	h.Step(Tick, matrix.Vec3Zero())
	if h.Live(0) != MaxParticles/tickRate || h.Dropped(0) != MaxParticles {
		t.Fatal("burst did not retire or left a backlog")
	}
}

// Host scheduling only. The Vulkan integration measures dispatch and draw.
func BenchmarkGPUScheduleMillion(b *testing.B) { benchmarkGPUSchedule(b, 1_000_000) }
func BenchmarkGPUSchedule4M(b *testing.B)      { benchmarkGPUSchedule(b, 4_194_304) }

func benchmarkGPUSchedule(b *testing.B, count int) {
	e := fixture()
	l := &e.Layers[0]
	l.Rate, l.Capacity = matrix.Float(count), count
	pool := mustCompile(b, e).NewGPUPool(1, 1)
	h, _ := pool.Acquire()
	for range 60 {
		h.Step(Tick, matrix.Vec3Zero())
	}
	if h.Live(0) != l.Capacity || cap(pool.sim.live) != 0 {
		b.Fatal("expected a full GPU stream without CPU scratch storage")
	}
	b.ReportAllocs()
	for b.Loop() {
		h.Step(Tick, matrix.Vec3Zero())
	}
}
