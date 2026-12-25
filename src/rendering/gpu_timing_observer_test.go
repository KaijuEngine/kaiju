// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import "testing"

func TestGPUTimingStream(t *testing.T) {
	g := new(GPUDevice)
	var seen []GPUFrameTiming
	consume := func(f GPUFrameTiming) {
		if f != g.GPUTiming() {
			t.Fatal("callback preceded publication")
		}
		seen = append(seen, f)
	}
	if g.StreamGPUTimings(consume) {
		t.Fatal("stream enabled without timing")
	}
	g.SetGPUTimingEnabled(true)
	timer := g.timing.Load()
	timer.validBits, timer.period = 64, 1
	dst := make([]GPUFrameTiming, 1)
	g.CaptureGPUTimings(dst)
	slot := &timer.slots[0]
	timer.active = slot
	slot.count = 1
	timer.submitted()
	if !g.StreamGPUTimings(consume) || g.StreamGPUTimings(func(GPUFrameTiming) {}) {
		t.Fatal("stream registration")
	}
	timer.values[1] = 10
	timer.publish(slot)
	timer.values[1] = 30
	timer.publish(slot)
	timer.values[0] = 31
	timer.publish(slot) // reversed timestamp rejected
	if !g.StreamGPUTimings(nil) {
		t.Fatal("stop")
	}
	timer.values[1] = 35
	timer.publish(slot)
	if len(seen) != 2 || seen[0] != dst[0] || seen[0].Sequence != 1 || seen[1].Sequence != 2 ||
		seen[1].Duration != 30 || g.GPUTiming().Sequence != 3 {
		t.Fatal("missed, altered or extra delivery")
	}
	g.SetGPUTimingEnabled(false)
	if g.StreamGPUTimings(consume) {
		t.Fatal("accepted inactive timer")
	}
}
