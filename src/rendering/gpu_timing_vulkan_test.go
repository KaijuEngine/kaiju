package rendering

import (
	"testing"
	"time"

	vk "kaijuengine.com/rendering/vulkan"
)

func TestGPUTimingObservers(t *testing.T) {
	g := new(GPUDevice)
	a, b := g.ObserveGPUTiming(), g.ObserveGPUTiming()
	a()
	a()
	if !g.timing.Load().requested() {
		t.Fatal("second observer lost its samples")
	}
	g.SetGPUTimingEnabled(true)
	b()
	if !g.timing.Load().requested() {
		t.Fatal("observer disabled application timestamps")
	}
	g.SetGPUTimingEnabled(false)
	if g.timing.Load().requested() {
		t.Fatal("timestamps still requested")
	}
}

func TestGPUTimingDisabled(t *testing.T) {
	g := new(GPUDevice)
	g.SetGPUTimingEnabled(false)
	if g.timing.Load() != nil {
		t.Fatal("disabled timing allocated timer storage")
	}
	g.recycleGPUTiming(0)
	g.beginGPUTiming(nil, "disabled").end()
	if got := g.GPUTiming(); got != (GPUFrameTiming{}) {
		t.Fatalf("unexpected disabled timing: %+v", got)
	}

	// An unsupported graphics queue must continue to render without querying
	// Vulkan, even after the application requests timestamps.
	g.PhysicalDevice.QueueFamilies = []GPUQueueFamily{mapQueueFamily(vk.QueueFamilyProperties{}, 0)}
	g.PhysicalDevice.QueueFamilies[0].IsGraphics = true
	g.PhysicalDevice.Properties.Limits.TimestampPeriod = 1
	g.SetGPUTimingEnabled(true)
	g.recycleGPUTiming(0)
	g.beginGPUTiming(nil, "unsupported").end()
	if g.GPUTiming().Supported {
		t.Fatal("unsupported timestamps were enabled")
	}
	g.destroyGPUTiming()
}

func TestGPUTimingSlotReuse(t *testing.T) {
	g := new(GPUDevice)
	g.SetGPUTimingEnabled(true)
	timer := g.timing.Load()
	slot := &timer.slots[1]
	timer.active = slot
	slot.count = maxTimedPasses
	g.beginGPUTiming(nil, "over budget").end()
	if slot.dropped != 1 || slot.count != maxTimedPasses {
		t.Fatal("timestamp overflow did not preserve recorded pairs")
	}
	g.SetGPUTimingEnabled(false)
	g.recycleGPUTiming(0)
	if timer.active != nil || slot.count != maxTimedPasses {
		t.Fatal("reset another in-flight slot")
	}
	g.recycleGPUTiming(1)
	if *slot != (gpuQuerySlot{}) {
		t.Fatal("disabled slot retained stale passes")
	}
}

func TestGPUTimingWrapAndOverlap(t *testing.T) {
	g := new(GPUDevice)
	g.SetGPUTimingEnabled(true)
	timer := g.timing.Load()
	timer.period = 1.5
	timer.validBits = mapQueueFamily(vk.QueueFamilyProperties{TimestampValidBits: 36}, 0).TimestampValidBits
	slot := &timer.slots[1]
	slot.count, slot.dropped = 2, 3
	slot.cpu = RenderCPUTiming{Record: time.Millisecond, Present: time.Microsecond}
	slot.names[0], slot.names[1] = "opaque", "shadow"
	// A shadow recorded second was submitted first. It starts four ticks
	// before the counter wraps and finishes halfway through the opaque pass.
	copy(timer.values[:], []uint64{2, 10, (1 << 36) - 4, 6})
	timer.publish(slot)
	got := g.GPUTiming()
	if !got.Supported || got.Sequence != 1 || got.Count != 2 || got.Dropped != 3 || got.Duration != 21*time.Nanosecond || got.CPU != slot.cpu {
		t.Fatalf("unexpected frame: %+v", got)
	}
	if got.Passes[0] != (GPUPassTiming{"opaque", 12 * time.Nanosecond}) || got.Passes[1] != (GPUPassTiming{"shadow", 15 * time.Nanosecond}) {
		t.Fatalf("unexpected pass intervals: %+v", got.Passes[:2])
	}
	timer.validBits = 64
	slot.count = 1
	timer.values[0], timer.values[1] = ^uint64(0)-4, 3
	timer.publish(slot)
	got = g.GPUTiming()
	if got.Sequence != 2 || got.Duration != 12*time.Nanosecond || got.Passes[1] != (GPUPassTiming{}) {
		t.Fatalf("unexpected second frame: %+v", got)
	}
	timer.values[1] = timer.values[0] - 1
	timer.publish(slot)
	if g.GPUTiming() != got {
		t.Fatal("published invalid timestamp pair")
	}
}

func TestGPUTimingSnapshotAllocations(t *testing.T) {
	g := new(GPUDevice)
	g.SetGPUTimingEnabled(true)
	timer := g.timing.Load()
	timer.validBits, timer.period = 64, 1
	slot := &timer.slots[0]
	slot.count = 1
	timer.values[1] = 100
	if n := testing.AllocsPerRun(200, func() { timer.publish(slot); _ = g.GPUTiming() }); n != 0 {
		t.Fatalf("timestamp snapshot allocated %v times", n)
	}
}

func TestGPUCaptureKeepsSubmittedFrames(t *testing.T) {
	g := new(GPUDevice)
	g.SetGPUTimingEnabled(true)
	timer := g.timing.Load()
	timer.validBits, timer.period = 64, 1
	dst := make([]GPUFrameTiming, 2)
	run := func() {
		g.CaptureGPUTimings(dst)
		for i := range dst {
			timer.active = &timer.slots[i]
			*timer.active = gpuQuerySlot{count: 1, pages: 32 * (i + 1), dispatches: i + 5, full: i}
			timer.submitted()
		}
		if timer.capture != nil || timer.active != nil || dst[0].Sequence != 0 || dst[1].Sequence != 0 {
			t.Fatal("unfenced capture published or still active")
		}
		for i := range dst {
			timer.values[1] = uint64(i + 3)
			timer.publish(&timer.slots[i])
			if timer.slots[i].output != nil {
				t.Fatal("retained published output")
			}
		}
		if dst[1] != g.GPUTiming() || dst[1].Sequence != dst[0].Sequence+1 ||
			dst[0].Duration != 3 || dst[0].ShadowPagesUpdated != 32 || dst[1].Duration != 4 ||
			dst[1].ShadowDispatches != 6 || dst[1].FullCascades != 1 {
			t.Fatal("lost per-submission measurements")
		}
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("capture allocated %g times", n)
	}
}
