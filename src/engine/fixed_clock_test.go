package engine

import (
	"testing"

	"kaijuengine.com/box3d"
	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

type fixedClockProbe struct {
	ticks   int
	step    matrix.Float
	observe func(Context)
}

func (p *fixedClockProbe) FixedUpdate(ctx Context, dt matrix.Float) {
	p.ticks++
	p.step = dt
	if p.observe != nil {
		p.observe(ctx)
	}
}

func TestFixedClockWithoutPhysics(t *testing.T) {
	h := &Host{Updater: NewUpdater(), LateUpdater: NewUpdater()}
	h.WorkGroup().Init()
	c := h.FixedClock()
	if c.FixedTimeStep() != 1.0/60 || c.MaxSubSteps() != 5 {
		t.Fatal("unexpected fixed simulation defaults")
	}
	c.SetFixedTimeStep(.125)
	h.Physics().SetMaxSubSteps(2)
	if c.MaxAccumulatedTime() != .25 || h.Physics().FixedTimeStep() != .125 {
		t.Fatal("physics and gameplay have different clock settings")
	}
	h.updateSimulation(.0625)
	if c.accumulatedTime != 0 {
		t.Fatal("accumulated time without subscribers")
	}
	e := h.NewEntity()
	p := AddComponent[fixedClockProbe](e)
	h.updateSimulation(.0625)
	if p.ticks != 0 {
		t.Fatal("unexpected partial tick")
	}
	h.updateSimulation(.0625)
	if p.ticks != 1 || p.step != .125 || h.Physics().IsActive() {
		t.Fatalf("got %d ticks at %v, physics active %v", p.ticks, p.step, h.Physics().IsActive())
	}
	h.updateSimulation(3)
	if p.ticks != 3 {
		t.Fatalf("catch-up was not limited to two ticks, total %d", p.ticks)
	}
	p.observe = func(ctx Context) { ctx.Entity.Deactivate() }
	h.updateSimulation(.25)
	if p.ticks != 4 {
		t.Fatal("deactivation should take effect before the second tick")
	}
	h.updateSimulation(.0625)
	if c.accumulatedTime != 0 {
		t.Fatal("disabled subscriber kept the clock running")
	}
}

func TestFixedClockManualStepIgnoresBacklog(t *testing.T) {
	h := &Host{Updater: NewUpdater(), LateUpdater: NewUpdater()}
	h.WorkGroup().Init()
	c := h.FixedClock()
	c.SetFixedTimeStep(.125)
	c.SetMaxSubSteps(2)
	c.SetMaxAccumulatedTime(1)
	p := AddComponent[fixedClockProbe](h.NewEntity())
	h.updateSimulation(.75)
	if p.ticks != 2 || c.accumulatedTime != .5 {
		t.Fatalf("expected two ticks with four pending, got %+v", c)
	}
	h.SetSimulationPaused(true)
	h.updateSimulation(10)
	if p.ticks != 2 {
		t.Fatal("paused simulation ran fixed callbacks")
	}
	h.StepSimulation()
	h.updateSimulation(10)
	h.updateSimulation(10)
	if p.ticks != 3 || c.accumulatedTime != .5 {
		t.Fatalf("manual step consumed pending ticks: count %d, clock %+v", p.ticks, c)
	}
	h.SetSimulationPaused(false)
	h.updateSimulation(0)
	if p.ticks != 5 || c.accumulatedTime != .25 {
		t.Fatal("resume lost pending ticks")
	}
}

func TestFixedClockSteadyStateAllocs(t *testing.T) {
	h := &Host{Updater: NewUpdater(), LateUpdater: NewUpdater()}
	h.WorkGroup().Init()
	dt := h.FixedClock().FixedTimeStep()
	check := func(phase string) {
		t.Helper()
		if got := testing.AllocsPerRun(100, func() { h.updateSimulation(dt) }); got != 0 {
			t.Fatalf("%s simulation allocated %v times per frame", phase, got)
		}
	}
	check("empty")
	e := h.NewEntity()
	p := AddComponent[fixedClockProbe](e)
	h.updateSimulation(dt)
	check("fixed")
	if p.ticks != 102 {
		t.Fatalf("expected initial, warm-up and 100 measured ticks, got %d", p.ticks)
	}
	e.Deactivate()
	h.updateSimulation(dt)
	check("disabled")
	if p.ticks != 102 {
		t.Fatal("inactive fixed component continued receiving updates")
	}
}

func TestFixedClockSharesPhysicsTicks(t *testing.T) {
	if build.Editor {
		t.Skip("editor host does not run game physics")
	}
	h := &Host{Updater: NewUpdater(), LateUpdater: NewUpdater()}
	h.WorkGroup().Init()
	h.StartPhysics()
	defer h.Physics().Destroy()
	h.FixedClock().SetFixedTimeStep(.03125)
	e := h.NewEntity()
	stageSphere(t, h.Physics(), e, box3d.DynamicBody)
	p := AddComponent[fixedClockProbe](e)
	var samples []matrix.Float
	p.observe = func(ctx Context) {
		samples = append(samples, ctx.Entity.Transform.WorldPosition().Y())
	}
	h.updateSimulation(.0625)
	if len(samples) != 2 || samples[0] != 0 || samples[1] >= 0 || e.Transform.WorldPosition().Y() >= samples[1] {
		t.Fatalf("expected FixedUpdate before each world step, got %v, final position %v", samples, e.Transform.WorldPosition())
	}
	h.updateSimulation(.015625)
	h.Physics().Destroy()
	h.updateSimulation(.015625)
	if p.ticks != 3 {
		t.Fatal("destroying physics interrupted gameplay clock")
	}
}
