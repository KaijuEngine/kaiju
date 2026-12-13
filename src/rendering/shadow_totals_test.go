package rendering

import "testing"

func TestShadowTotalsInterval(t *testing.T) {
	var v RenderView
	publish := func(stats GeometryStats) {
		v.mutex.Lock()
		v.geometry.shadows.add(&stats)
		v.mutex.Unlock()
	}
	publish(GeometryStats{FullCascades: 1, ScrolledCascades: 2, RingCascades: 2, ShadowPatches: 3})
	start := v.ShadowTotals()
	// The main thread observes only the last frame's GeometryStats.
	// The intervening scroll and its delayed GPU feedback both count.
	publish(GeometryStats{CachedCascades: 1, ScrolledCascades: 1, FullCascades: 1,
		RingCascades: 1, ShadowPatches: 2,
		ShadowPagesReused: 2016, ShadowPagesUpdated: 1056, ShadowStaticDispatches: 21})
	publish(GeometryStats{CachedCascades: 3, ShadowPagesReused: 3072,
		ShadowStripCandidates: 1500, ShadowStripVisible: 17,
		ShadowFullCandidates: 1600, ShadowFullVisible: 404})
	want := ShadowTotals{Frames: 2, CachedCascades: 4, ScrolledCascades: 1, FullCascades: 1,
		RingCascades: 1, ShadowPatches: 2,
		ShadowPagesReused: 5088, ShadowPagesUpdated: 1056, ShadowStaticDispatches: 21,
		ShadowStripCandidates: 1500, ShadowStripVisible: 17,
		ShadowFullCandidates: 1600, ShadowFullVisible: 404}
	if got := v.ShadowTotals().Since(start); got != want {
		t.Fatalf("shadow work %+v, want %+v", got, want)
	}
	if n := testing.AllocsPerRun(100, func() {
		prev := v.ShadowTotals()
		publish(GeometryStats{CachedCascades: 3, ShadowPagesReused: 3072})
		if v.ShadowTotals().Since(prev).Frames != 1 {
			t.Fatal("missing shadow frame")
		}
	}); n != 0 {
		t.Fatalf("shadow telemetry allocated %g times", n)
	}
}
