package vfx

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestGPUEvents(t *testing.T) {
	for _, event := range []string{"birth", "death"} {
		t.Run(event, func(t *testing.T) {
			src := spatialPoint("parent")
			src.Emission = Emission{}
			src.Capacity, src.Rate = 53, 1200
			src.Lifetime = matrix.Vec2{2.75 * Tick, 2.75 * Tick}
			dst := receiver("child", Event{On: event, Source: src.Name, Count: 3, InheritVelocity: .5})
			dst.EventBudget, dst.Capacity = 50, 77
			dst.Lifetime = matrix.Vec2{4.25 * Tick, 4.25 * Tick}
			// Forward reference exercises topological ordering on every tick.
			p := mustCompile(t, NewEffect("events", dst, src))
			gpu, _ := p.NewGPUPool(1, 1).AcquireSeeded(13)
			cpu, _ := p.NewPool(1).AcquireSeeded(13)
			g := gpu.GPUStream(0)
			if g == nil || !g.Plan.Event || g.Parent == nil || gpu.GPUStream(1) == nil ||
				gpu.GPUStream(1).Plan.Event || cap(gpu.slot.streams[0].events.pending) != 0 {
				t.Fatal("expected two GPU streams without a CPU event queue")
			}
			for tick := range 50 {
				if tick == 23 {
					gpu.Stop()
					cpu.Stop()
				}
				if tick == 30 {
					if !gpu.Finished() || gpu.Dropped(0) == 0 || gpu.Dropped(1) == 0 {
						t.Fatal("expected both layers to saturate and drain")
					}
					gpu.Restart()
					cpu.Restart()
				}
				origin := matrix.Vec3{matrix.Float(tick), 2, -1}
				gpu.Step(Tick, origin)
				cpu.Step(Tick, origin)
				for j := range 2 {
					if gpu.Live(j) != cpu.Live(j) || gpu.Dropped(j) != cpu.Dropped(j) {
						t.Fatalf("tick %d layer %d: GPU live %d dropped %d, CPU live %d dropped %d",
							tick, j, gpu.Live(j), gpu.Dropped(j), cpu.Live(j), cpu.Dropped(j))
					}
				}
			}
			if n := testing.AllocsPerRun(100, func() { gpu.Step(Tick, matrix.Vec3{}) }); n != 0 {
				t.Fatalf("allocated %g times per tick", n)
			}
		})
	}
}

func TestGPUEventFallback(t *testing.T) {
	src := spatialPoint("source")
	src.Capacity = 64
	dst := receiver("secondary", Event{On: "death", Source: src.Name, Count: 2})
	p := mustCompile(t, NewEffect("pair", src, dst))
	if !p.HasGPULayers(32, 1) || p.HasGPULayers(33, 1) || p.HasGPULayers(1, dst.Capacity+1) {
		t.Fatal("selection must reserve both streams as a single unit")
	}
	for _, mode := range []string{"distance", "collision", "variable", "wind", "chain"} {
		t.Run(mode, func(t *testing.T) {
			a, b := src, dst
			var c []Layer
			switch mode {
			case "distance":
				b.Events = []Event{{On: "distance", Source: a.Name, Count: 2, Threshold: 1}}
			case "collision":
				a.Collision = Collision{Shape: "plane", Response: "bounce"}
			case "variable":
				a.Lifetime[0] *= .5
			case "wind":
				a.WindResponse = 1
			case "chain":
				c = append(c, receiver("third", Event{On: "birth", Source: b.Name, Count: 1}))
				b.Motion = []Motion{{Type: "drag", Strength: .5}}
			}
			p := mustCompile(t, NewEffect(mode, append([]Layer{a, b}, c...)...))
			if p.HasGPULayers(1, 1) {
				t.Fatal("ineligible graph must stay together on CPU")
			}
		})
	}
}

func TestGPUEventHistoryBudget(t *testing.T) {
	// 4,080 ticks each for source and receiver, plus 8,160 source ticks
	// retained by the receiver. The stream count would allow 32 leases.
	src := spatialPoint("source")
	dst := receiver("secondary", Event{On: "death", Source: src.Name, Count: 1})
	src.Lifetime = matrix.Vec2{68, 68}
	dst.Lifetime = src.Lifetime
	p := mustCompile(t, NewEffect("long", dst, src))
	if !p.HasGPULayers(16, 1) || p.HasGPULayers(17, 1) {
		t.Fatal("ancestor windows must count against the pool history limit")
	}
	// Reject only the long graph, leaving a separate trigger available.
	trigger := receiver("pulse", Event{On: "trigger", Name: "go", Count: 1})
	p = mustCompile(t, NewEffect("mixed", dst, trigger, src))
	h, _ := p.NewGPUPool(17, 1).Acquire()
	g := h.GPUStream(1)
	if g == nil || h.GPUStream(0) != nil || h.GPUStream(2) != nil ||
		g.EventTicks() != 0 || g.PackEvents(nil) != 0 {
		t.Fatal("failed to isolate components")
	}
	h.Trigger("go")
	h.Step(Tick, matrix.Vec3{})
	if g.Live != 1 {
		t.Fatal("trigger lost")
	}
}

func TestGPUEventGraph(t *testing.T) {
	a := spatialPoint("A")
	a.Capacity, a.Rate = 125, 421
	a.Lifetime = matrix.Vec2{2.75 * Tick, 2.75 * Tick}
	b := receiver("B", Event{On: "threshold", Source: "A", Count: 3, Threshold: .6},
		Event{On: "birth", Source: "A", Count: 2}, Event{On: "trigger", Name: "extra", Count: 8})
	b.Capacity, b.EventBudget, b.Rate = 121, 21, 62
	c := receiver("C", Event{On: "death", Source: "A", Count: 1})
	d := receiver("D", Event{On: "death", Source: "B", Count: 2}, Event{On: "birth", Source: "C", Count: 2})
	for _, l := range []*Layer{&b, &c, &d} {
		l.Lifetime = matrix.Vec2{4 * Tick, 4 * Tick}
	}
	plan := mustCompile(t, NewEffect("graph", d, c, b, a))
	if plan.HasGPULayers(17, 1) || !plan.HasGPULayers(16, 1) {
		t.Fatal("partial graph admitted or fitting graph rejected")
	}
	pool := plan.NewGPUPool(1, 1)
	h, _ := pool.Acquire()
	cpu, _ := plan.NewPool(1).Acquire()
	for i, req := range plan.GPULayers(1, 1) {
		g := h.GPUStream(i)
		if g == nil || g.EventTicks() != req.EventTicks || g.Plan.Event != (i != 3) || cap(h.slot.streams[i].events.pending) != 0 {
			t.Fatalf("layer %d: unexpected graph reservation", i)
		}
	}
	g := h.GPUStream(0)
	if g == nil || len(g.Parent.graph.nodes) != 4 {
		t.Fatal("diamond should retain each ancestor once")
	}
	buf := make([]GPUTick, g.EventTicks())
	for tick := range 100 {
		if tick == 40 {
			h.Stop()
			cpu.Stop()
		}
		if tick == 60 {
			if !h.Finished() {
				t.Fatal("graph failed to drain")
			}
			h.Restart()
			cpu.Restart()
		}
		if tick%4 == 0 {
			for range 3 {
				if h.Trigger("extra") != cpu.Trigger("extra") {
					t.Fatal("trigger mismatch")
				}
			}
		}
		h.Step(Tick, matrix.Vec3{})
		cpu.Step(Tick, matrix.Vec3{})
		for i := range 4 {
			if h.Live(i) != cpu.Live(i) || h.Dropped(i) != cpu.Dropped(i) {
				t.Fatalf("tick %d layer %d: GPU live %d dropped %d CPU live %d dropped %d", tick, i, h.Live(i), h.Dropped(i), cpu.Live(i), cpu.Dropped(i))
			}
		}
	}
	if n := testing.AllocsPerRun(100, func() { h.Trigger("extra"); h.Step(Tick, matrix.Vec3{}); g.PackEvents(buf) }); n != 0 {
		t.Fatalf("allocated %g times per graph tick", n)
	}
}
