package engine

import "testing"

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
