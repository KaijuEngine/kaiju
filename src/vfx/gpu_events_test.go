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
	for _, mode := range []string{"mixed", "trigger", "variable", "wind", "chain"} {
		t.Run(mode, func(t *testing.T) {
			a, b := src, dst
			var c []Layer
			switch mode {
			case "mixed":
				b.Rate = 10
			case "trigger":
				b.Events = append(b.Events, Event{On: "trigger", Name: "ping", Count: 1})
			case "variable":
				a.Lifetime[0] *= .5
			case "wind":
				b.WindResponse = 1
			case "chain":
				c = append(c, receiver("third", Event{On: "birth", Source: b.Name, Count: 1}))
			}
			p := mustCompile(t, NewEffect(mode, append([]Layer{a, b}, c...)...))
			if p.HasGPULayers(1, 1) {
				t.Fatal("ineligible graph must stay together on CPU")
			}
		})
	}
}
