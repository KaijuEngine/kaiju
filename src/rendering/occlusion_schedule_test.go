package rendering

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func TestCurrentDepthModes(t *testing.T) {
	for mode, enabled := range map[string]bool{"": false, "0": false, "1": true, "adaptive": true, "unknown": false} {
		t.Setenv("KAIJU_HIZ_CURRENT", mode)
		if currentDepthEnabled() != enabled {
			t.Fatalf("current depth mode %q", mode)
		}
	}
	var p gpuDepthPyramid
	var stats StaticInstanceStats
	f := &p.frames[0]
	p.trackSplit(f, []*staticInstanceFrame{{}}, &stats)
	if len(f.feedback.streams) != 0 || stats != (StaticInstanceStats{DepthSplits: 1}) {
		t.Fatal("forced split collected adaptive samples or failed to count work")
	}
}

func depthCounters(visible, rejected uint32) *staticInstanceFrame {
	s := &staticInstanceFrame{}
	b := &s.batch
	b.GroupsY = 1
	b.Words = make([]uint32, 16)
	b.Words[3], b.Words[4] = 10, 1
	b.Words[b.CommandOffset(0)+1] = visible
	b.Words[b.RejectionOffset(0)] = rejected
	return s
}

func TestOcclusionSchedule(t *testing.T) {
	p := gpuDepthPyramid{adaptive: true}
	k := depthKey{view: &RenderView{}, width: 1280, height: 720}
	f := &p.frames[0]
	f.key, f.submitted = k, true
	var stats StaticInstanceStats
	s := &p.schedule
	sample := func(streams ...*staticInstanceFrame) {
		t.Helper()
		if s.bypass(k) {
			t.Fatal("unexpected bypass")
		}
		p.trackSplit(f, streams, &stats)
		s.consume(f)
	}
	// One tiny fully occluded chunk should carry little weight.
	for range 2 {
		sample(depthCounters(0, 1), depthCounters(99, 0))
	}
	if s.poor != 2 {
		t.Fatal("expected an aggregate across all eligible instances")
	}
	sample(depthCounters(90, 10))
	if s.poor != 0 {
		t.Fatal("moderate rejection should break the streak")
	}
	// An outstanding split should not be mistaken for a probe.
	prev := &p.frames[1]
	prev.key, prev.submitted = k, true
	p.trackSplit(prev, []*staticInstanceFrame{depthCounters(0, 100)}, &stats)
	for range 3 {
		sample(depthCounters(0, 0))
	}
	s.consume(prev)
	for _, rejected := range []uint32{19, 20} {
		for range 30 {
			k.camera[12]++
			if !s.bypass(k) {
				t.Fatal("premature probe while moving")
			}
		}
		sample(depthCounters(100-rejected, rejected))
	}
	if s.cooling || s.bypass(k) || stats.DepthProbes != 2 {
		t.Fatal("high rejection did not resume ordinary current-frame splits")
	}
	for range 3 {
		sample(depthCounters(99, 1))
	}
	k.width++
	if s.bypass(k) || s.cooling {
		t.Fatal("resized view inherited the cooldown")
	}
}

func TestOcclusionScheduleCut(t *testing.T) {
	p := gpuDepthPyramid{adaptive: true}
	cam := cameras.NewStandardCamera(3840, 2160, 3840, 2160, matrix.Vec3Backward())
	view := newRenderView(RenderViewOptions{Camera: cameras.NewSnapshotCamera(cam)}, 0)
	k, ok := rasterDepthKey(newRenderViewFrame(view), 3840, 2160, false)
	if !ok {
		t.Fatal("missing initial camera key")
	}
	s := &p.schedule
	s.bypass(k)
	s.skip, s.cooling = probeDelay, true
	if !s.bypass(k) {
		t.Fatal("expected cooldown before the cut")
	}
	previous := depthFrame{key: k, submitted: true}
	previous.feedback.streams = []*staticInstanceFrame{depthCounters(100, 0)}
	view.ResetTemporalHistory()
	k, ok = rasterDepthKey(newRenderViewFrame(view), 3840, 2160, false)
	if !ok || s.bypass(k) || s.cooling || s.skip != 0 {
		t.Fatal("new shot inherited the old visibility prediction")
	}
	s.consume(&previous)
	if s.poor != 0 || len(previous.feedback.streams) != 0 {
		t.Fatal("late feedback from the previous shot leaked across the cut")
	}
}

func TestOcclusionScheduleFences(t *testing.T) {
	g := &GPUDevice{}
	p := &g.geometry.depthPyramid
	p.adaptive = true
	k := depthKey{view: &RenderView{}, width: 1280, height: 720}
	f := &p.frames[0]
	f.key = k
	p.schedule.bypass(k)
	var stats StaticInstanceStats
	streams := []*staticInstanceFrame{depthCounters(100, 0)}
	p.trackSplit(f, streams, &stats)
	f.recorded = true
	p.beginFrame(g)
	if p.schedule.poor != 0 {
		t.Fatal("counted unsubmitted split")
	}
	p.trackSplit(f, streams, &stats)
	f.recorded = true
	p.submitted(g)
	streams[0].batch.Words = nil
	p.beginFrame(g)
	if p.schedule.poor != 0 {
		t.Fatal("counted retired stream")
	}
	streams[0] = depthCounters(100, 0)
	tick := func() {
		p.beginFrame(g)
		var frame StaticInstanceStats
		if p.schedule.bypass(k) {
			frame.DepthBypasses++
		} else {
			p.trackSplit(f, streams, &frame)
			f.recorded = true
		}
		p.submitted(g)
		p.invalidate() // page streaming must not discard the counts
		k.view.geometry.occlusion.add(&frame)
	}
	start := k.view.OcclusionTotals()
	for range 34 {
		tick()
	}
	want := OcclusionTotals{Frames: 34, DepthSplits: 4, DepthBypasses: 30, DepthProbes: 1}
	if got := k.view.OcclusionTotals().Since(start); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if n := testing.AllocsPerRun(100, func() {
		for range 31 {
			tick()
		}
	}); n != 0 {
		t.Fatalf("adaptive probe cycle allocated %g times", n)
	}
}
