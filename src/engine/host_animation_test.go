package engine

import "testing"

func TestPoseFollowersSampleCurrentTick(t *testing.T) {
	h := &Host{Updater: NewUpdater(), LateUpdater: NewUpdater()}
	h.Physics().SetFixedTimeStep(.25)
	pose, seen := 0, 0
	var seconds float64
	cancel := h.AddPoseFollower(func(dt float64) { seen = pose; seconds += dt })
	h.LateUpdater.AddUpdate(func(float64) { pose++ })
	h.SetSimulationPaused(true)
	h.updateSimulation(1)
	if seconds != 0 {
		t.Fatal("paused pose advanced")
	}
	h.StepSimulation()
	h.updateSimulation(1)
	if seen != 1 || seconds != .25 {
		t.Fatal("late pose or time not sampled", seen, seconds)
	}
	h.SetSimulationPaused(false)
	if n := testing.AllocsPerRun(100, func() { h.updateSimulation(.01) }); n != 0 {
		t.Fatalf("%g allocations", n)
	}
	cancel()
	h.updateSimulation(.01)
	if seen != pose-1 || len(h.poseFollowers) != 0 {
		t.Fatal("cancelled follower still registered")
	}
}

func TestAnimationPhase(t *testing.T) {
	h := &Host{Updater: NewUpdater(), LateUpdater: NewUpdater()}
	h.Physics().SetFixedTimeStep(.25)
	order := ""
	var seconds float64
	cancel := h.AddAnimationUpdate(func(dt float64) { order += "A"; seconds += dt })
	h.AddAnimationUpdate(func(dt float64) { order += "B" })
	h.Updater.AddUpdate(func(dt float64) { order += "G" })
	h.SetSimulationPaused(true)
	h.updateSimulation(1)
	if order != "" {
		t.Fatal("animation advanced during pause")
	}
	h.StepSimulation()
	h.updateSimulation(1)
	if order != "ABG" || seconds != .25 {
		t.Fatal(order, seconds)
	}
	cancel()
	cancel()
	h.SetSimulationPaused(false)
	h.updateSimulation(1)
	if order != "ABGBG" || len(h.animations) != 1 {
		t.Fatal(order, len(h.animations))
	}
}
