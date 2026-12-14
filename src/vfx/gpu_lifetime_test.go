package vfx

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestGPUVariableLifetimes(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Capacity, l.Rate = 97, 630
	l.Lifetime = matrix.Vec2{1.5 * Tick, 11.5 * Tick}
	l.Emission = Emission{Duration: 13 * Tick, Loop: true, Bursts: []Burst{{Count: 77}, {Time: Tick, Count: 12}}}
	tooLong := l.Clone("Too long")
	tooLong.Lifetime[1] = (maxGPUStatefulTicks + 1) * Tick
	analytic := tooLong.Clone("Analytical")
	analytic.WindResponse = 0
	e.Add(tooLong, analytic)
	pool := mustCompile(t, e).NewGPUPool(1, 1)
	h, _ := pool.AcquireSeeded(77)
	g := h.GPUStream(0)
	if g == nil || !g.Plan.Variable || g.HistoryCapacity() != 12 || g.Plan.Analytical || h.Sprites(0) != nil ||
		h.GPUStream(1) != nil || h.GPUStream(2) == nil || !h.GPUStream(2).Plan.Analytical {
		t.Fatal("wrong backend or history capacity")
	}
	// Reference simulation with individual death times. Cross the low
	// serial boundary during a burst, exercise wrap, saturation and drain.
	for range 2 {
		g.NextSerial = 1<<32 - 51
		next := g.NextSerial
		var dropped uint64
		var deaths []int
		for tick := range 112 {
			deaths = slices.DeleteFunc(deaths, func(d int) bool { return d <= tick })
			if tick == 100 {
				h.Stop()
			}
			if tick < 100 {
				due := 10 + tick%2
				switch tick % 13 {
				case 0:
					due += 77
				case 1:
					due += 12
				}
				accepted := min(due, l.Capacity-len(deaths))
				dropped += uint64(due - accepted)
				phase := matrix.Float(noiseHash(uint32(next)^g.Seed^0xd1b54a35)>>8) / (1 << 24)
				for j := range accepted {
					duration := g.Plan.Lifetime - (g.Plan.Lifetime-g.Plan.MinLifetime)*((matrix.Float(j)+phase)/matrix.Float(accepted))
					deaths = append(deaths, tick+int(matrix.Ceil(duration)))
				}
				next += uint64(accepted)
			}
			h.Step(Tick, matrix.Vec3{})
			if g.Live != len(deaths) || g.NextSerial != next || h.Dropped(0) != dropped {
				t.Fatalf("tick %d: live/next/dropped %d/%d/%d, want %d/%d/%d", tick, g.Live, g.NextSerial, h.Dropped(0), len(deaths), next, dropped)
			}
		}
		if g.Live != 0 || dropped == 0 {
			t.Fatal("expected overflow followed by drain")
		}
		h.Restart()
	}
	if n := testing.AllocsPerRun(100, func() {
		h.Step(.25, matrix.Vec3{})
		h.Release()
		h, _ = pool.AcquireSeeded(11)
	}); n != 0 {
		t.Fatalf("%g allocations per lease", n)
	}
}

func BenchmarkGPUVariableScheduleMillion(b *testing.B) {
	e := fixture()
	l := &e.Layers[0]
	l.Rate, l.Capacity, l.Lifetime = 1_000_000, 1<<20, matrix.Vec2{.5, 1.5}
	h, _ := mustCompile(b, e).NewGPUPool(1, 1).Acquire()
	for range 90 {
		h.Step(Tick, matrix.Vec3{})
	}
	if h.GPUStream(0) == nil || h.Live(0) < 1_000_000 || h.Dropped(0) != 0 {
		b.Fatal("missing million-particle GPU stream")
	}
	b.ReportAllocs()
	for b.Loop() {
		h.Step(Tick, matrix.Vec3{})
	}
}
