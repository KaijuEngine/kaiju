package rendering

import "testing"

func TestShadowCacheCounters(t *testing.T) {
	g := new(GPUDevice)
	g.geometry.frame = 10
	change := shadowResidency{uploaded: true, evicted: true}
	e := staticShadowEntry{frame: 9, stable: maxFramesInFlight}
	e.key.view = new(RenderView)
	k := e.key
	k.matrix[12], k.matrix[14], k.projection.eye[2] = 1, 2, 3
	k.evictions++
	k.membership.AddUint64(1)
	k.refining = true
	if c := g.observeShadowCache(1, &e, &k, &change, true); c != nil {
		t.Fatal("recorded counters without timing")
	}
	g.SetGPUTimingEnabled(true)
	timer := g.timing.Load()
	timer.validBits, timer.period = 64, 1
	dst := make([]GPUFrameTiming, 1)
	run := func() {
		g.CaptureGPUTimings(dst)
		slot := &timer.slots[0]
		*slot = gpuQuerySlot{count: 1}
		timer.active = slot
		g.observeShadowCache(1, &e, &k, &change, true).Full++
		// Accumulate another view while keeping the other cascades separate.
		g.observeShadowCache(1, &e, &e.key, &shadowResidency{}, true).Cached++
		g.observeShadowCache(2, &staticShadowEntry{}, &e.key, &shadowResidency{}, true).Full++
		timer.submitted()
		timer.publish(slot)
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("shadow counters allocated %v times", n)
	}
	want := [MaxCascades]ShadowCacheCounters{
		1: {Full: 1, Cached: 1, Upload: 1, Pending: 1, Membership: 1, Evictions: 1, Residency: 1, LODEye: 1, XY: 1, Depth: 1},
		2: {Full: 1, Cold: 1},
	}
	if got := dst[0].ShadowCache; got != want {
		t.Fatalf("shadow counters = %+v, want %+v", got, want)
	}
}
