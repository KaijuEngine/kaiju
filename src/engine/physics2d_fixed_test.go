package engine

import (
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/systems/physics2d"
	"kaijuengine.com/matrix"
)

func TestPhysics2DFixedClock(t *testing.T) {
	h := &Host{Updater: NewUpdater(), LateUpdater: NewUpdater()}
	h.WorkGroup().Init()
	h.FixedClock().SetFixedTimeStep(.125)
	cfg := physics2d.DefaultSettings()
	cfg.Kind = "kinematic"
	cfg.Velocity = matrix.Vec2{1, 0}
	b, err := h.Physics2D().Add("moving", cfg, []physics2d.Contour{{Closed: true, Points: []matrix.Vec2{{0, 0}, {1, 0}, {1, 1}}}})
	if err != nil {
		t.Fatal(err)
	}
	h.updateSimulation(.25)
	if build.Editor {
		if h.Physics2D().Stats().Ticks != 0 {
			t.Fatal("simulated in editor")
		}
		return
	}
	if b.Position[0] != .25 || h.Physics().IsActive() {
		t.Fatal("standalone XY tick", b.Position)
	}
	p := AddComponent[fixedClockProbe](h.NewEntity())
	p.observe = func(Context) { b.Velocity[0] = 2 }
	h.SetSimulationPaused(true)
	h.updateSimulation(2)
	if b.Position[0] != .25 {
		t.Fatal("simulated while paused")
	}
	h.StepSimulation()
	h.updateSimulation(2)
	if p.ticks != 1 || b.Position[0] != .5 {
		t.Fatal("fixed update must precede physics", b.Position)
	}
	h.StartPhysics()
	defer h.Physics().Destroy()
	h.SetSimulationPaused(false)
	h.updateSimulation(.25)
	if p.ticks != 3 || b.Position[0] != 1 || h.Physics2D().Stats().Ticks != 5 {
		t.Fatal("shared clock", b.Position, h.Physics2D().Stats())
	}
}
