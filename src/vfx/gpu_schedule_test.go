package vfx

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestGPUEventSchedule(t *testing.T) {
	root := spatialPoint("root")
	root.Capacity, root.Rate = 64, 120
	root.Lifetime = matrix.Vec2{2.5 * Tick, 2.5 * Tick}
	root.Emission = Emission{Delay: 2 * Tick, Duration: 9 * Tick, Bursts: []Burst{{Time: Tick, Count: 3}}}
	child := receiver("child", Event{On: "threshold", Source: "root", Threshold: .5, Count: 3},
		Event{On: "death", Source: "root", Count: 2})
	child.Capacity, child.EventBudget, child.Rate = 70, 7, 60
	child.Emission = Emission{Duration: 8 * Tick}
	child.Lifetime = matrix.Vec2{4 * Tick, 4 * Tick}
	leaf := receiver("leaf", Event{On: "birth", Source: "child", Count: 3}, Event{On: "birth", Source: "root", Count: 1})
	leaf.Capacity, leaf.EventBudget = 128, 11
	leaf.Lifetime = matrix.Vec2{6 * Tick, 6 * Tick}
	e := NewEffect("budget", leaf, child, root)
	plan := mustCompile(t, e)
	h, _ := plan.NewResidentGPUPool(1, 1).Acquire()
	ref, _ := plan.NewGPUPool(1, 1).Acquire()
	for i, req := range plan.GPULayers(1, 1) {
		g := h.GPUStream(i)
		if g == nil || req.ScheduleWords == 0 || req.ScheduleWords != len(g.Plan.Schedule) || len(ref.GPUStream(i).Plan.Schedule) != 0 {
			t.Fatalf("schedule missing for layer %d", i)
		}
	}
	for round := range 2 {
		h.Restart()
		ref.Restart()
		for i := range 32 {
			if round == 1 && i == 6 {
				h.Stop()
				ref.Stop()
			}
			h.Step(Tick, matrix.Vec3{})
			ref.Step(Tick, matrix.Vec3{})
			for j := range plan.Layers() {
				if h.Live(j) != ref.Live(j) || h.Dropped(j) != ref.Dropped(j) || h.Finished() != ref.Finished() ||
					h.GPUStream(j).NextSerial != ref.GPUStream(j).NextSerial {
					t.Fatalf("round %d tick %d layer %d live %d/%d dropped %d/%d", round, i, j, h.Live(j), ref.Live(j), h.Dropped(j), ref.Dropped(j))
				}
			}
		}
		if h.Dropped(0) == 0 || !h.Finished() {
			t.Fatal("expected budget pressure and eventual drain")
		}
	}
	if n := testing.AllocsPerRun(100, func() { h.Restart(); h.Step(8*Tick, matrix.Vec3{}) }); n != 0 {
		t.Fatalf("allocated %g times per playback", n)
	}
	for _, mode := range []string{"pressure", "fractional", "triggers", "loop", "complex"} {
		t.Run(mode, func(t *testing.T) {
			l := root
			switch mode {
			case "pressure":
				l.Capacity = 8
			case "fractional":
				l.Rate++
			case "triggers":
				l.Events = []Event{{On: "trigger", Name: "pulse", Count: 1}}
			case "loop":
				l.Emission.Loop = true
			case "complex":
				l.Emission.Duration = 0
				l.Emission.Bursts = make([]Burst, 80)
				for i := range l.Emission.Bursts {
					l.Emission.Bursts[i] = Burst{Time: matrix.Float(i*2) * Tick, Count: 1}
				}
			}
			p := mustCompile(t, NewEffect(mode, leaf, child, l))
			h, _ := p.NewResidentGPUPool(1, 1).Acquire()
			ref, _ := p.NewGPUPool(1, 1).Acquire()
			h.Step(4*Tick, matrix.Vec3One())
			ref.Step(4*Tick, matrix.Vec3One())
			if mode == "triggers" {
				h.Trigger("pulse")
				ref.Trigger("pulse")
			}
			var cp Checkpoint
			if !h.CaptureCheckpoint(&cp) {
				t.Fatal("capture fallback")
			}
			h.Step(15*Tick, matrix.Vec3Up())
			h.Stop()
			if !h.RestoreCheckpoint(&cp) {
				t.Fatal("restore fallback")
			}
			h.Step(2*Tick, matrix.Vec3{})
			ref.Step(2*Tick, matrix.Vec3{})
			for i := range p.Layers() {
				g, want := h.GPUStream(i), ref.GPUStream(i)
				if g == nil || len(g.Plan.Schedule) != 0 {
					t.Fatalf("expected host-counted GPU fallback at %d", i)
				}
				a, b := make([]GPUTick, g.EventTicks()), make([]GPUTick, want.EventTicks())
				if g.PackEvents(a) != want.PackEvents(b) || !slices.Equal(a, b) || g.NextSerial != want.NextSerial ||
					h.Live(i) != ref.Live(i) || h.Dropped(i) != ref.Dropped(i) {
					t.Fatalf("fallback layer %d diverged after restoring", i)
				}
			}
		})
	}
}
