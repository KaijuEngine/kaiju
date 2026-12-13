package engine

import "testing"

func TestSimulationClock(t *testing.T) {
	h := &Host{Updater: NewUpdater(), LateUpdater: NewUpdater()}
	h.Physics().SetFixedTimeStep(0.125)
	updates := 0
	h.Updater.AddUpdate(func(dt float64) { updates++ })
	h.LateUpdater.AddUpdate(func(dt float64) { updates++ })
	h.SetSimulationPaused(true)
	// Frame callbacks are still serviced while the gameplay clock is frozen.
	called := false
	h.RunNextFrame(func() { called = true })
	h.runFrameCallbacks()
	h.updateSimulation(1.0)
	if !called || updates != 0 {
		t.Fatalf("called=%t updates=%d", called, updates)
	}
	h.StepSimulation()
	h.updateSimulation(1.0)
	h.updateSimulation(1.0)
	if paused, frame, elapsed := h.SimulationState(); !paused || frame != 1 || elapsed != 0.125 || updates != 2 {
		t.Fatalf("after fixed step: paused=%t frame=%d time=%f updates=%d", paused, frame, elapsed, updates)
	}
	h.SetSimulationPaused(false)
	h.updateSimulation(0.5)
	if paused, frame, elapsed := h.SimulationState(); paused || frame != 2 || elapsed != 0.625 || updates != 4 {
		t.Fatalf("after resume: paused=%t frame=%d time=%f updates=%d", paused, frame, elapsed, updates)
	}
}
