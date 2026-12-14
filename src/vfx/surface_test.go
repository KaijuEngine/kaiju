package vfx

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSurfaceAreaAndReplay(t *testing.T) {
	const count = 20_000
	e := fixture()
	l := &e.Layers[0]
	l.Offset = matrix.Vec3{-1, 1, 2}
	l.Rate, l.Capacity = 0, count
	l.Emission = Emission{
		Shape: "surface", NormalSpeed: 2, Bursts: []Burst{{Count: count}},
		Triangles: []matrix.Vec3{
			// Areas 1/2 and 2, opposite winding, plus an empty face.
			{}, {1, 0, 0}, {0, 1, 0},
			{2, 0, 3}, {2, 2, 3}, {4, 0, 3},
			{1, 0, 9}, {2, 0, 9}, {3, 0, 9},
		},
	}
	plan := mustCompile(t, e)
	l.Emission.Triangles[0][2] = 10 // Compiled plan owns the geometry.
	h, _ := plan.NewGPUPool(1, 1).Acquire()
	if h.GPUStream(0) != nil {
		t.Fatal("unexpected GPU dispatch")
	}
	origin := matrix.Vec3{1, 2, 3}
	h.Step(Tick, origin)
	if h.Live(0) != count {
		t.Fatalf("live %d, want %d", h.Live(0), count)
	}
	small := 0
	var centroid matrix.Vec3
	for _, b := range h.Sprites(0) {
		p := b.Position.Subtract(origin.Add(l.Offset))
		switch p[2] {
		case 0:
			small++
			checkPosition(t, b.Velocity, matrix.Vec3{0, 1, 2})
		case 3:
			p = p.Subtract(matrix.Vec3{2, 0, 3}).Scale(.5)
			checkPosition(t, b.Velocity, matrix.Vec3{0, 1, -2})
		default:
			t.Fatalf("point off surface %v", p)
		}
		if p[0] < 0 || p[1] < 0 || p[0]+p[1] > 1.00001 {
			t.Fatalf("point outside triangle %v", p)
		}
		centroid.AddAssign(p.Scale(1.0 / count))
	}
	if small < count*19/100 || small > count*21/100 || centroid.Subtract(matrix.Vec3{1.0 / 3, 1.0 / 3}).Length() > .01 {
		t.Fatalf("unexpected area distribution: %d smaller samples, centroid %v", small, centroid)
	}
	before := slices.Clone(h.Sprites(0))
	h.Restart()
	h.Step(Tick, origin)
	if !slices.Equal(before, h.Sprites(0)) {
		t.Fatal("restart changed samples")
	}
}

func TestSurfaceSpeedBindingAndLocalSpace(t *testing.T) {
	e := parameterFixture()
	l := &e.Layers[0]
	l.Space = "local"
	l.Bindings = []Binding{{"charge", "speed"}}
	l.Emission = Emission{Shape: "surface", NormalSpeed: -2, Triangles: []matrix.Vec3{{}, {1, 0, 0}, {0, 1, 0}}}
	pool := mustCompile(t, e).NewPool(2)
	m := matrix.Mat4Identity()
	m.Rotate(matrix.Vec3{0, 90, 0})
	m.Translate(matrix.Vec3Up())
	a, _ := pool.Acquire()
	b, _ := pool.Acquire()
	if !a.SetFloat("charge", 2) {
		t.Fatal("failed to set speed")
	}
	a.StepTransform(Tick, m)
	b.StepTransform(Tick, m)
	velocity := direction(&m, matrix.Vec3{0, 1, -2})
	checkPosition(t, a.Sprites(0)[0].Velocity, velocity.Scale(2))
	checkPosition(t, b.Sprites(0)[0].Velocity, velocity)
	a.SetFloat("charge", 0)
	a.StepTransform(Tick, m)
	checkPosition(t, a.Sprites(0)[1].Velocity, matrix.Vec3{})
	l.Emission.NormalSpeed = matrix.FloatMax
	if _, err := Compile(e); err == nil {
		t.Fatal("accepted overflowing normal speed at max binding")
	}
}

func TestBoxSurface(t *testing.T) {
	const count = 12_000
	e := fixture()
	l := &e.Layers[0]
	l.Capacity, l.Rate, l.Radius = count, 0, 1.25
	l.Emission = Emission{Shape: "box", NormalSpeed: 1, Bursts: []Burst{{Count: count}}}
	h, _ := mustCompile(t, e).NewGPUPool(1, 1).Acquire()
	if h.GPUStream(0) != nil {
		t.Fatal("unexpected GPU dispatch")
	}
	h.Step(Tick, matrix.Vec3{})
	counts := make(map[matrix.Vec3]int)
	for _, b := range h.Sprites(0) {
		n := b.Velocity.Subtract(l.Velocity)
		if n.Dot(b.Position) != l.Radius || n.LengthSquared() != 1 {
			t.Fatalf("box point %v normal %v", b.Position, n)
		}
		for _, x := range b.Position {
			if matrix.Abs(x) > l.Radius {
				t.Fatalf("out of bounds %v", b.Position)
			}
		}
		counts[n]++
	}
	if len(counts) != 6 {
		t.Fatalf("missing face %v", counts)
	}
	for n, v := range counts {
		if v < 1800 || v > 2200 {
			t.Errorf("unexpected count for %v: %d", n, v)
		}
	}
}

func TestSurfaceTriggerAndZeroAllocs(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Rate = 0
	l.Events = []Event{{On: "trigger", Name: "shape", Count: 3}}
	l.Emission = Emission{Shape: "surface", Triangles: []matrix.Vec3{{}, {1, 0, 0}, {0, 1, 0}}}
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	if n := testing.AllocsPerRun(100, func() {
		h.Restart()
		h.Trigger("shape")
		h.Step(Tick, matrix.Vec3{0, 0, 5})
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
	if h.Live(0) != 3 || h.Sprites(0)[0].Position[2] != 5 {
		t.Fatalf("unexpected trigger births %v", h.Sprites(0))
	}
}

func TestSurfaceValidation(t *testing.T) {
	for _, emission := range []Emission{
		{Shape: "box"}, {Shape: "disk", NormalSpeed: 1},
		{Shape: "surface"}, {Shape: "surface", Triangles: []matrix.Vec3{{}, {}}},
		{Shape: "surface", Triangles: []matrix.Vec3{{}, {}, {}}},
		{Shape: "surface", Triangles: []matrix.Vec3{{}, {1}, {0, matrix.NaN()}}},
		{Shape: "surface", Triangles: []matrix.Vec3{{}, {1}, {0, 1}}, NormalSpeed: matrix.Inf(1)},
		{Shape: "surface", Triangles: make([]matrix.Vec3, 3*(MaxSurfaceTriangles+1))},
		{Shape: "ring", Triangles: []matrix.Vec3{{}, {1}, {0, 1}}},
	} {
		e := fixture()
		e.Layers[0].Emission = emission
		if _, err := Compile(e); err == nil {
			t.Errorf("accepted invalid %q with %d vertices", emission.Shape, len(emission.Triangles))
		}
	}
}
