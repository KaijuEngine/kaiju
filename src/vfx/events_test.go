package vfx

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func receiver(name string, rules ...Event) Layer {
	l := spatialPoint(name)
	l.Emission = Emission{}
	l.Capacity = 16
	l.Events = rules
	return l
}

func TestEventOrderAndImpact(t *testing.T) {
	// Forward references, including an attachment derived from a secondary
	// particle, must resolve in this tick independent of drawing order.
	drop := spatialPoint("drop")
	drop.Attach = "anchor:cloud"
	drop.Velocity = matrix.Vec3{60, -120, 0}
	drop.Collision.Shape = "plane"
	splash := receiver("splash", Event{On: "collision", Source: "drop", Count: 1, InheritVelocity: .25})
	splash.Capacity = 1
	splash.Offset = matrix.Vec3{0, .01, 0}
	mist := receiver("mist", Event{On: "birth", Source: "splash", Count: 2})
	ring := receiver("ring", Event{On: "death", Source: "drop", Count: 1})
	other := spatialPoint("other")
	trace := spatialPoint("trace")
	trace.Attach = "particle:splash"
	trace.Emission.Delay = Tick
	p := mustCompile(t, NewEffect("storm", trace, mist, splash, ring, drop, other))
	h, _ := p.NewGPUPool(1, 1).Acquire()
	if h.GPUStream(5) == nil {
		t.Fatal("unrelated layer lost its GPU path")
	}
	for i := 1; i <= 4; i++ {
		if h.GPUStream(i) != nil {
			t.Fatalf("event layer %d on device", i)
		}
	}
	frame := matrix.Mat4Identity()
	frame.SetTranslation(matrix.Vec3{2, 1, 0})
	h.SetAnchor("cloud", frame)
	h.Step(Tick, matrix.Vec3{})
	if h.Live(4) != 1 || h.Live(2) != 0 {
		t.Fatal("premature impact")
	}
	h.Step(Tick, matrix.Vec3{})
	if h.Live(4) != 0 || h.Live(1) != 2 || h.Live(3) != 1 {
		t.Fatal("collision chain failed")
	}
	checkPosition(t, h.Sprites(2)[0].Position, matrix.Vec3{2.5, .01, 0})
	checkPosition(t, h.Sprites(2)[0].Velocity, matrix.Vec3{15, -30, 0})
	checkPosition(t, h.Sprites(3)[0].Position, matrix.Vec3{2.5, 0, 0})
	checkPosition(t, h.Sprites(1)[1].Position, h.Sprites(2)[0].Position)
	h.Restart()
	h.Step(2*Tick, matrix.Vec3{})
	older, newer := h.GPUStream(0).History()
	travel := append(slices.Clone(older), newer...)
	checkPosition(t, travel[1].Origin, matrix.Vec3{2.5, .01, 0})
}

func TestEventAgesDistancesAndRetirement(t *testing.T) {
	s := spatialPoint("source")
	s.Velocity = matrix.Vec3{90, 0, 0}
	s.Lifetime = matrix.Vec2{4 * Tick, 4 * Tick}
	trail := receiver("trail", Event{On: "distance", Source: "source", Threshold: 1, Count: 1})
	age := receiver("age", Event{On: "threshold", Source: "source", Threshold: .5, Count: 1})
	end := receiver("end", Event{On: "death", Source: "source", Count: 1})
	h, _ := mustCompile(t, NewEffect("timing", s, trail, age, end)).NewPool(1).Acquire()
	for i := 0; i < 5; i++ {
		h.Step(Tick, matrix.Vec3{})
		if (h.Live(2) == 1) != (i >= 2) || (h.Live(3) == 1) != (i == 4) {
			t.Fatalf("bad crossing at %d", i)
		}
	}
	if h.Live(1) != 4 {
		t.Fatal(h.Live(1))
	}
	for i, b := range h.Sprites(1) {
		checkPosition(t, b.Position, matrix.Vec3{matrix.Float(i + 1), 0, 0})
	}
	checkPosition(t, h.Sprites(2)[0].Position, matrix.Vec3{3, 0, 0})
	checkPosition(t, h.Sprites(3)[0].Position, matrix.Vec3{4.5, 0, 0})
	for range 181 {
		h.Step(Tick, matrix.Vec3{})
	}
	if !h.Finished() {
		t.Fatal("one-shot did not drain")
	}
}

func TestEventParallelReceiverReplay(t *testing.T) {
	// A forward reference must still feed the worker tiles in this tick.
	// Partial retirements leave holes in several tiles before the next burst.
	src := receiver("source", Event{On: "trigger", Name: "go", Count: 1})
	dst := receiver("child", Event{On: "birth", Source: "source", Count: 50003})
	dst.Capacity, dst.EventBudget = 160007, 50003
	dst.Lifetime = matrix.Vec2{3 * Tick, 5 * Tick}
	plan := mustCompile(t, NewEffect("shower", dst, src))
	if plan.UsesSpatialInputs() {
		t.Fatal("particle events alone should not require transform bindings")
	}
	pool := plan.NewPool(1)
	pool.SetThreads(startWorkers(t))
	a, _ := pool.Acquire()
	b, _ := plan.NewPool(1).Acquire()
	for i := range 9 {
		for _, h := range [...]Player{a, b} {
			h.Trigger("go")
			h.Step(Tick, matrix.Vec3{matrix.Float(i), 0, 0})
		}
		if (i == 0 && a.Live(0) != 50003) || a.Dropped(0) != b.Dropped(0) || !slices.Equal(a.Sprites(0), b.Sprites(0)) {
			t.Fatalf("parallel receiver diverged at tick %d", i)
		}
	}
	if a.Dropped(0) == 0 {
		t.Fatal("did not exercise capacity overflow")
	}
}

func TestEventImpactClipsAgeAndSplitsTravel(t *testing.T) {
	src := receiver("drop", Event{On: "trigger", Name: "rain", Count: 1})
	src.Lifetime = matrix.Vec2{2 * Tick, 2 * Tick}
	src.Offset = matrix.Vec3{0, 1, 0}
	src.Velocity = matrix.Vec3{120, -120, 0}
	src.Collision.Shape = "plane"
	trail := receiver("trail", Event{On: "distance", Source: "drop", Count: 1, Threshold: 1})
	late := receiver("late", Event{On: "threshold", Source: "drop", Count: 1, Threshold: .4})
	for _, response := range []string{"kill", "slide"} {
		src.Collision.Response = response
		h, _ := mustCompile(t, NewEffect("rain", src, trail, late)).NewPool(1).Acquire()
		if !h.Finished() {
			t.Fatal("idle trigger has scheduled work")
		}
		for range 12 {
			h.Step(Tick, matrix.Vec3{})
		}
		h.Trigger("rain")
		h.Step(2*Tick, matrix.Vec3{})
		if h.slot.streams[1].tickIndex != 14 {
			t.Fatal("idle layer clock drifted")
		}
		checkPosition(t, h.Sprites(1)[0].Position, matrix.Vec3{.707107, .292893, 0})
		if response == "kill" {
			if h.Live(1) != 1 || h.Live(2) != 0 {
				t.Fatal("emitted after particle was killed")
			}
		} else {
			checkPosition(t, h.Sprites(1)[1].Position, matrix.Vec3{1.585786, 0, 0})
			if h.Live(2) != 1 {
				t.Fatal("missing age crossing after slide")
			}
		}
	}
}

func TestEventTriggerLeaseAndBudget(t *testing.T) {
	src := receiver("release", Event{On: "trigger", Name: "cast", Count: 3})
	src.EventBudget = 4
	src.Collision.Shape = "scene"
	src.Velocity = matrix.Vec3Up()
	dst := receiver("child", Event{On: "birth", Source: "release", Count: MaxParticles})
	dst.EventBudget = 5
	plan := mustCompile(t, NewEffect("cast", src, dst))
	pool := plan.NewPool(1)
	h, _ := pool.Acquire()
	world := matrix.Vec3{1, 2, 3}
	if h.Trigger("no") || !h.Trigger("cast") || !h.Trigger("cast") || h.Finished() {
		t.Fatal("bad trigger")
	}
	h.Step(Tick/2, world)
	if h.Live(0) != 0 {
		t.Fatal("trigger not synchronized to fixed tick")
	}
	h.Step(Tick/2, world)
	if h.Live(0) != 4 || h.Live(1) != 5 || h.Dropped(0) != 2 || h.Dropped(1) != 4*MaxParticles-5 {
		t.Fatal("incorrect burst budget")
	}
	checkPosition(t, h.Sprites(1)[0].Position, world)
	h.Trigger("cast")
	h.Stop()
	h.Step(Tick, world)
	if h.Live(0) != 4 || h.Trigger("cast") {
		t.Fatal("Stop did not cancel pending trigger")
	}
	h.SetCollisionQuery(func(a, b matrix.Vec3) (Hit, bool) { return Hit{a, matrix.Vec3Down(), 0}, true })
	h.Restart()
	h.Trigger("cast")
	h.Step(2*Tick, world)
	if h.Live(0) != 0 || h.Dropped(0) != 0 {
		t.Fatal("lost scene query or stale drop counter")
	}
	h.Trigger("cast")
	h.Release()
	other, _ := pool.Acquire()
	if h.Trigger("cast") || h.SetCollisionQuery(nil) {
		t.Fatal("expired handle accepted")
	}
	other.Step(Tick, world)
	if !other.Finished() {
		t.Fatal("stale event")
	}
	other.Trigger("cast")
	other.Step(2*Tick, world)
	if other.Live(0) != 3 {
		t.Fatal("stale scene query")
	}
}

func TestEventValidationAndRecipes(t *testing.T) {
	a := spatialPoint("a")
	b := receiver("b", Event{On: "birth", Source: "a", Count: 1})
	for _, change := range []func(*Layer, *Layer){
		func(a, b *Layer) { b.Events[0].Source = "missing" },
		func(a, b *Layer) { b.Events[0].Source = "b" },
		func(a, b *Layer) { a.Attach = "layer:b" },
		func(a, b *Layer) { a.Space = "local" },
		func(a, b *Layer) { b.Space = "local" },
		func(a, b *Layer) { b.Events[0].On = "collision" },
		func(a, b *Layer) { b.Events[0].On = "threshold"; b.Events[0].Threshold = 1 },
		func(a, b *Layer) { b.Events[0].On = "distance" },
		func(a, b *Layer) { b.Events[0].Count = 0 },
		func(a, b *Layer) { b.Events[0].InheritVelocity = 2 },
		func(a, b *Layer) { b.EventBudget = 17 },
		func(a, b *Layer) { b.Events = slices.Repeat(b.Events, 17) },
		func(a, b *Layer) { b.Events[0].On = "trigger" },
		func(a, b *Layer) { b.Events[0].On = "invalid" },
	} {
		fx := NewEffect("bad", a, b)
		change(&fx.Layers[0], &fx.Layers[1])
		if _, err := Compile(fx); err == nil {
			t.Fatalf("accepted %+v", fx)
		}
	}
	raw := []byte(`{"version":1,"name":"test","recipes":{"src":{"capacity":2,"lifetime":[1,1],"rate":1,"collision":{"shape":"plane","response":"bounce","restitution":0.5},"appearance":{"shape":"glow","color":["#ffffff"],"size":[1]}}},"layers":[{"recipe":"src","name":"a","collision":{"restitution":0}},{"name":"b","recipe":"src","rate":0,"events":[{"on":"collision","source":"a","count":1}]}]}`)
	e, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if e.Layers[0].Collision.Restitution != 0 || e.Layers[1].Collision.Restitution != .5 {
		t.Fatal("recipe override leaked")
	}
	data, err := e.Encode()
	if err != nil {
		t.Fatal(err)
	}
	report, err := Validate(data)
	if err != nil || report.Layers[1].EventBudget != 2 {
		t.Fatal(report, err)
	}
}

func TestSilverRainImpacts(t *testing.T) {
	plan, err := CompilePreset("silver-rain")
	if err != nil {
		t.Fatal(err)
	}
	h, _ := plan.NewPool(1).Acquire()
	for range 30 {
		h.Step(Tick, matrix.Vec3{})
	}
	for i := 2; i < plan.Layers(); i++ {
		if h.Live(i) != 0 {
			t.Fatal("splash before first impact")
		}
	}
	if n := testing.AllocsPerRun(240, func() { h.Step(Tick, matrix.Vec3{}) }); n != 0 {
		t.Fatalf("rain allocated %g", n)
	}
	for i := range plan.Layers() {
		if h.Dropped(i) != 0 || h.Live(i) == 0 {
			t.Fatalf("%s live %d dropped %d", plan.LayerName(i), h.Live(i), h.Dropped(i))
		}
	}
}

func BenchmarkSilverRain(b *testing.B) {
	plan, err := CompilePreset("silver-rain")
	if err != nil {
		b.Fatal(err)
	}
	h, _ := plan.NewPool(1).Acquire()
	for range 120 {
		h.Step(Tick, matrix.Vec3{})
	}
	b.ReportAllocs()
	for b.Loop() {
		h.Step(Tick, matrix.Vec3{})
	}
}
