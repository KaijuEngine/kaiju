package vfx

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestProceduralValidation(t *testing.T) {
	for _, bad := range []Motion{
		{Type: "attract", Radius: -1}, {Type: "repel", Center: matrix.Vec3{0, 0, matrix.Inf(1)}},
		{Type: "flock"}, {Type: "flock", Radius: 1, Center: matrix.Vec3Right()},
		{Type: "curl"}, {Type: "curl", Frequency: 1, Speed: matrix.NaN()},
		{Type: "oscillate", Frequency: 2}, {Type: "oscillate", Frequency: 31, Axis: matrix.Vec3Up()},
		{Type: "oscillate", Frequency: 2, Axis: matrix.Vec3Up(), Seed: 4},
		{Type: "spline", Points: []matrix.Vec3{{}}}, {Type: "spline", Points: make([]matrix.Vec3, MaxPathPoints+1)},
		{Type: "morph"}, {Type: "morph", Points: []matrix.Vec3{{}}, Strength: 2},
		{Type: "morph", Points: make([]matrix.Vec3, MaxMotionPoints+1)},
		{Type: "morph", Points: []matrix.Vec3{{0, matrix.NaN(), 0}}},
		{Type: "field", Radius: 1, Points: make([]matrix.Vec3, 9)}, {Type: "field", Points: make([]matrix.Vec3, 8)},
		{Type: "drag", Points: []matrix.Vec3{{}}}, {Type: "turbulence", Frequency: 2, Radius: 1},
	} {
		if _, err := compileMotion([]Motion{bad}); err == nil {
			t.Errorf("accepted invalid %s operation", bad.Type)
		}
	}
}

func TestProceduralForces(t *testing.T) {
	for _, tt := range []struct {
		kind         string
		radius, want matrix.Float
	}{
		{"attract", 0, 1}, {"repel", 0, -1}, {"attract", 2, .5}, {"repel", 2, -.5}, {"attract", .5, 0},
	} {
		layer := spatialPoint("pull")
		layer.Offset = matrix.Vec3{0, 1, 2}
		layer.Motion = []Motion{{Type: tt.kind, Radius: tt.radius, Strength: 60, Center: matrix.Vec3Right()}}
		h, _ := mustCompile(t, NewEffect("pull", layer)).NewPool(1).Acquire()
		h.Step(2*Tick, matrix.Vec3{3, 4, 5})
		checkPosition(t, h.Sprites(0)[0].Velocity, matrix.Vec3{tt.want, 0, 0})
	}
	layer := spatialPoint("wave")
	layer.Motion = []Motion{{Type: "oscillate", Axis: matrix.Vec3{4, 0, 0}, Frequency: 1, Strength: 1}}
	layer.Velocity = matrix.Vec3Up()
	h, _ := mustCompile(t, NewEffect("wave", layer)).NewPool(1).Acquire()
	h.Step(Tick, matrix.Vec3{})
	var amplitude matrix.Float
	for range tickRate {
		h.Step(Tick, matrix.Vec3{})
		amplitude = max(amplitude, matrix.Abs(h.Sprites(0)[0].Position[0]))
	}
	checkPosition(t, h.Sprites(0)[0].Position, matrix.Vec3Up())
	checkPosition(t, h.Sprites(0)[0].Velocity, matrix.Vec3Up())
	if amplitude < .99 || amplitude > 2.001 {
		t.Fatalf("unexpected wave displacement %v", amplitude)
	}
}

func TestProceduralGuides(t *testing.T) {
	origin := matrix.Vec3{3, 4, 5}
	layer := spatialPoint("path")
	layer.Lifetime = matrix.Vec2{5 * Tick, 5 * Tick}
	layer.Motion = []Motion{{Type: "spline", Strength: 1, Points: []matrix.Vec3{{}, {1, 1, 0}, {2, 0, 0}}}}
	plan := mustCompile(t, NewEffect("guide", layer))
	layer.Motion[0].Points[1] = matrix.Vec3{}
	h, _ := plan.NewPool(1).Acquire()
	for _, want := range []matrix.Vec3{{}, {.5, .625, 0}, {1, 1, 0}, {1.5, .625, 0}, {2, 0, 0}} {
		h.Step(Tick, origin)
		checkPosition(t, h.Sprites(0)[0].Position, origin.Add(want))
	}

	layer.Motion = []Motion{{Type: "morph", Strength: 1, Points: []matrix.Vec3{{0, 2, 0}, {2, 0, 0}}}}
	layer.Lifetime = matrix.Vec2{4.7 * Tick, 4.7 * Tick}
	// A distance event forces the event integration path and must see the
	// same particle motion as ordinary simulation.
	trail := receiver("wake", Event{On: "distance", Source: "path", Threshold: .45, Count: 1})
	h, _ = mustCompile(t, NewEffect("test", layer, trail)).NewPool(1).Acquire()
	h.Step(Tick, origin)
	point := layer.Motion[0].Points[int(h.Sprites(0)[0].Phase*2)]
	for i := 1; i <= 4; i++ {
		h.Step(Tick, origin)
		checkPosition(t, h.Sprites(0)[0].Position, origin.Add(point.Scale(matrix.Float(i)/4)))
	}
	if h.Live(1) != 4 {
		t.Fatalf("expected 4 path events, got %d", h.Live(1))
	}
}

func TestVectorField(t *testing.T) {
	pts := make([]matrix.Vec3, 8)
	for i := range pts {
		pts[i] = matrix.NewVec3(i%2, i/2%2, i/4)
	}
	p, err := compileMotion([]Motion{{Type: "field", Radius: 2, Points: pts}})
	if err != nil {
		t.Fatal(err)
	}
	for _, point := range pts {
		checkPosition(t, p[0].sampleField(point.Scale(4).Subtract(matrix.Vec3{2, 2, 2})), point)
	}
	checkPosition(t, p[0].sampleField(matrix.Vec3{1, 0, -1}), matrix.Vec3{.75, .5, .25})
	checkPosition(t, p[0].sampleField(matrix.Vec3{1, 0, 2.1}), matrix.Vec3{})
	for _, side := range []int{2, 3, 16} {
		values, err := ResampleField(pts, side)
		if err != nil || len(values) != side*side*side {
			t.Fatalf("side %d: %v", side, err)
		}
		for i, x := range values {
			want := matrix.NewVec3(i%side, i/side%side, i/(side*side)).Shrink(matrix.Float(side - 1))
			checkPosition(t, x, want)
		}
		values[0] = matrix.Vec3Up()
		if pts[0] != (matrix.Vec3{}) {
			t.Fatal("resampled grid aliases input")
		}
	}
	if _, err := ResampleField(pts[:7], 2); err == nil {
		t.Fatal("accepted incomplete grid")
	}
	for _, n := range []int{1, 17} {
		if _, err := ResampleField(pts, n); err == nil {
			t.Fatal("accepted invalid output size")
		}
	}
}

func TestCurlDivergence(t *testing.T) {
	p, err := compileMotion([]Motion{{Type: "curl", Strength: 60, Frequency: 1.3, Speed: .3, Seed: 37}})
	if err != nil {
		t.Fatal(err)
	}
	sample := func(pos matrix.Vec3) matrix.Vec3 {
		b := Sprite{Position: pos}
		p[0].curlNoise(&b, .2, 345)
		return b.Velocity
	}
	pos := matrix.Vec3{-.25, .32, 1.83}
	if sample(pos).Length() < .01 {
		t.Fatal("zero curl")
	}
	const h = .001
	var div matrix.Float
	for i := range 3 {
		var d matrix.Vec3
		d[i] = h
		div += (sample(pos.Add(d))[i] - sample(pos.Subtract(d))[i]) / (2 * h)
	}
	if matrix.Abs(div) > .002 {
		t.Fatalf("curl divergence %v", div)
	}
}

func TestFlock(t *testing.T) {
	for _, tt := range []struct{ distance, direction matrix.Float }{{.1, -1}, {.75, 1}, {2, 0}} {
		layer := spatialPoint("pair")
		layer.Capacity, layer.Emission.Bursts[0].Count = 2, 2
		layer.Motion = []Motion{{Type: "flock", Radius: 1, Strength: 60}}
		h, _ := mustCompile(t, NewEffect("pair", layer)).NewPool(1).Acquire()
		h.Step(Tick, matrix.Vec3{})
		h.slot.streams[0].sprites[1].Position[0] = tt.distance
		h.Step(Tick, matrix.Vec3{})
		pair := h.Sprites(0)
		a, b := pair[0].Velocity[0], pair[1].Velocity[0]
		if a != -b || tt.direction != 0 && a*tt.direction <= 0 || tt.direction == 0 && a != 0 {
			t.Fatalf("at distance %v got steering %v %v", tt.distance, a, b)
		}
	}
}

func TestFlockParallelReplay(t *testing.T) {
	// More than one worker tile group. Unstable neighbor selection or
	// reading other jobs' live sprites makes these streams diverge.
	l := spatialPoint("flock")
	l.Capacity = tilesPerJob*tileSize + 101
	l.Emission.Bursts[0].Count = l.Capacity
	l.Radius = 4
	l.Spread = matrix.Vec3One()
	l.Motion = []Motion{{Type: "flock", Radius: 1, Strength: 1}, {Type: "curl", Strength: .4, Frequency: .5}}
	plan := mustCompile(t, NewEffect("birds", l))
	p := plan.NewPool(1)
	p.SetThreads(startWorkers(t))
	a, _ := p.Acquire()
	b, _ := plan.NewPool(1).Acquire()
	for range 4 {
		a.Step(Tick, matrix.Vec3{})
		b.Step(Tick, matrix.Vec3{})
		if !slices.Equal(a.Sprites(0), b.Sprites(0)) {
			t.Fatal("parallel flock diverged")
		}
	}
}

func BenchmarkSilkwing(b *testing.B) {
	plan, err := CompilePreset("silkwing")
	if err != nil {
		b.Fatal(err)
	}
	p, _ := plan.NewPool(1).Acquire()
	for range 180 {
		p.Step(Tick, matrix.Vec3{})
	}
	b.ReportAllocs()
	for b.Loop() {
		p.Step(Tick, matrix.Vec3{})
	}
}

func TestProceduralPool(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Radius = .5
	l.Motion = []Motion{
		{Type: "curl", Strength: 3, Frequency: .72},
		{Type: "oscillate", Strength: .1, Frequency: 2, Axis: matrix.Vec3Up()},
		{Type: "flock", Strength: 1, Radius: 1},
		{Type: "field", Strength: .4, Radius: 2, Points: make([]matrix.Vec3, 8)},
		{Type: "attract", Strength: 1}, {Type: "repel", Strength: .1},
		{Type: "spline", Strength: .01, Points: []matrix.Vec3{{}, {1, 0, 0}}},
		{Type: "morph", Strength: .4, Points: []matrix.Vec3{{}, {0, 0, 1}}},
	}
	for _, op := range l.Motion {
		single := fixture()
		single.Layers[0].Motion = []Motion{op}
		single.Layers[0].WindResponse = 0
		player, _ := mustCompile(t, single).NewGPUPool(1, 1).Acquire()
		if g := player.GPUStream(0); g == nil || g.Plan.Analytical || !g.Plan.Procedural || g.Plan.Flock != (op.Type == "flock") {
			t.Fatalf("wrong GPU path for %s", op.Type)
		}
	}
	p := mustCompile(t, e).NewPool(2)
	a, _ := p.Acquire()
	b, _ := p.Acquire()
	play := func() {
		a.Step(Tick, matrix.Vec3{})
		b.Step(Tick, matrix.Vec3{2, 3, 4})
	}
	for range 120 {
		play()
	}
	want := slices.Clone(a.Sprites(0))
	a.Restart()
	if n := testing.AllocsPerRun(119, play); n != 0 {
		t.Fatalf("%v allocations per tick", n)
	}
	if len(want) == 0 || !slices.Equal(want, a.Sprites(0)) {
		t.Fatal("procedural replay mismatch")
	}
}
