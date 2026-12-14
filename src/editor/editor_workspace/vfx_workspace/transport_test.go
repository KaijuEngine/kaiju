package vfx_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

type testPreview struct {
	vfx.Player
	visible []bool
}

func (p *testPreview) SetLayerVisible(i int, visible bool) { p.visible[i] = visible }
func (p *testPreview) LayerStats(i int) (int, uint64)      { return len(p.Sprites(i)), p.Dropped(i) }
func (p *testPreview) Close()                              { p.Release() }
func (p *testPreview) LayerExecution(int) string           { return "cpu" }
func (p *testPreview) GPUEventSchedule(int) bool           { return false }
func (p *testPreview) LayerQualityPercent(int) int         { return 100 }
func (p *testPreview) LayerLightingPercent(int) int        { return 0 }

func bindPreview(t *testing.T, tr *transport, e vfx.Effect, reset bool) *testPreview {
	t.Helper()
	plan, err := vfx.Compile(e)
	if err != nil {
		t.Fatal(err)
	}
	player, _ := plan.NewPool(1).Acquire()
	b := &testPreview{player, make([]bool, plan.Layers())}
	tr.install(b, plan, reset)
	tr.setDuration(previewDuration(&e))
	return b
}

func settle(t *testing.T, tr *transport) {
	t.Helper()
	for tr.seeking() {
		before := tr.frame
		tr.update(0, matrix.Vec3{})
		if before == tr.frame {
			t.Fatal("seek stalled")
		}
	}
}

func TestTransportDeterministicScrub(t *testing.T) {
	e := vfx.NewEffect("Pulse", vfx.Spiral("A"), vfx.Shockwave("B"))
	e.Layers[0].Capacity = 32
	e.Markers = map[string]matrix.Float{"go": .5}
	e.Layers[1].Emission.At = "go"
	var tr transport
	b := bindPreview(t, &tr, e, true)
	settle(t, &tr)
	if n, dropped := tr.stats(-1); n != 32 || dropped != 32 {
		t.Fatalf("tick zero: %d live, %d dropped", n, dropped)
	}
	tr.seek(.5)
	settle(t, &tr)
	if n, _ := tr.stats(1); n != 1 || !tr.paused || tr.frame != 30 {
		t.Fatal("marker birth missing at release frame")
	}
	want := slices.Clone(b.Sprites(0))
	tr.step(-1)
	settle(t, &tr)
	if n, _ := tr.stats(1); n != 0 {
		t.Fatal("future burst visible before release")
	}
	tr.step(1)
	settle(t, &tr)
	if !slices.Equal(want, b.Sprites(0)) {
		t.Fatal("backward seek changed random stream")
	}
	tr.setDuration(500)
	tr.seek(510)
	tr.update(0, matrix.Vec3{})
	if !tr.seeking() || tr.frame > 30+maxReplayTicks || tr.seconds() != 500 {
		t.Fatal("unbounded seek")
	}
	tr.setDuration(.5)
	settle(t, &tr)
	if !slices.Equal(want, b.Sprites(0)) {
		t.Fatal("duration clamp failed to supersede the seek")
	}
}

func TestTransportMovingSource(t *testing.T) {
	trail := vfx.Shockwave("Trail")
	trail.Emission = vfx.Emission{}
	trail.RatePerUnit, trail.Capacity = 10, 64
	trail.Lifetime = matrix.Vec2{2, 2}
	e := vfx.NewEffect("Distance", trail)
	var tr transport
	b := bindPreview(t, &tr, e, true)
	tr.seek(1)
	settle(t, &tr)
	if len(b.Sprites(0)) != 0 {
		t.Fatal("stationary preview emitted distance particles")
	}
	tr.setMoving(true)
	settle(t, &tr)
	want := slices.Clone(b.Sprites(0))
	// One second travels a quarter circle, just over 1.57 units.
	if len(want) != 15 || !tr.paused || tr.frame != 60 {
		t.Fatalf("moving preview at tick %d emitted %d particles", tr.frame, len(want))
	}
	tr.seek(.25)
	settle(t, &tr)
	tr.seek(1)
	settle(t, &tr)
	if !slices.Equal(want, b.Sprites(0)) {
		t.Fatal("scrub changed the source trajectory")
	}
	b = bindPreview(t, &tr, e, false)
	settle(t, &tr)
	if !slices.Equal(want, b.Sprites(0)) {
		t.Fatal("reload changed the source trajectory")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		tr.rewind()
		for tr.seeking() {
			tr.update(0, matrix.Vec3{})
		}
	}); allocs != 0 {
		t.Fatalf("moving replay allocated %v times", allocs)
	}
	tr.setMoving(false)
	settle(t, &tr)
	if len(b.Sprites(0)) != 0 || tr.frame != 60 {
		t.Fatal("disabling motion left old distance particles at the playhead")
	}
}

func TestTransportClock(t *testing.T) {
	var tr transport
	bindPreview(t, &tr, vfx.NewEffect("Pulse", vfx.Shockwave("Ring")), true)
	tr.setDuration(4 * vfx.Tick)
	settle(t, &tr)
	tr.speed = .5
	for _, target := range []int{0, 1, 1, 2, 2, 3, 3, 0} {
		tr.update(vfx.Tick, matrix.Vec3{})
		settle(t, &tr)
		if tr.frame != target {
			t.Fatalf("expected frame %d, got %d", target, tr.frame)
		}
	}
	tr.speed, tr.loop = 2, false
	tr.update(2*vfx.Tick, matrix.Vec3{})
	settle(t, &tr)
	if !tr.paused || tr.frame != 4 {
		t.Fatal("playback did not stop at end")
	}
	tr.paused = false
	tr.update(vfx.Tick, matrix.Vec3{})
	settle(t, &tr)
	if tr.frame != 2 {
		t.Fatal("play from end did not restart")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		tr.restart()
		tr.update(vfx.Tick, matrix.Vec3{})
		tr.toggleSolo(0)
		tr.stats(-1)
	}); allocs != 0 {
		t.Fatalf("transport allocated %v times", allocs)
	}
}

func TestTransportEditAndVisibility(t *testing.T) {
	e := vfx.NewEffect("Fire", vfx.Smoke("Smoke"), vfx.Sparks("Sparks"), vfx.Shockwave("Ring"))
	e.Wind = matrix.Vec3{1, 0, 0}
	var tr transport
	b := bindPreview(t, &tr, e, true)
	tr.seek(1)
	tr.reverseWind()
	settle(t, &tr)
	tr.toggleSolo(0)
	tr.toggleSolo(2)
	tr.toggleMute(2)
	if !slices.Equal(b.visible, []bool{true, false, false}) {
		t.Fatal("solo or mute was ignored")
	}
	want := slices.Clone(b.Sprites(0))
	e.Layers[1], e.Layers[0] = e.Layers[0], e.Layers[1]
	next := bindPreview(t, &tr, e, false)
	settle(t, &tr)
	if b.Valid() || !slices.Equal(want, next.Sprites(1)) || !tr.paused || tr.seconds() != 1 ||
		!slices.Equal(next.visible, []bool{false, true, false}) {
		t.Fatal("reorder changed playback, wind, or filters")
	}
	tr.setVisible(false)
	e.Wind[0] = 3
	e.Layers[2].Name = "Blast"
	next = bindPreview(t, &tr, e, false)
	if tr.reversed || !tr.muted(2) || !tr.soloed(2) || slices.Contains(next.visible, true) {
		t.Fatal("wind edit, rename, or hidden state incorrect")
	}
	tr.setVisible(true)
	settle(t, &tr)
	if slices.Equal(want, next.Sprites(1)) || !next.visible[1] {
		t.Fatal("edited wind or restored draw ignored")
	}
	reset := bindPreview(t, &tr, e, true)
	if tr.paused || tr.seconds() != 0 || slices.Contains(reset.visible, false) {
		t.Fatal("new effect inherited prior state")
	}
	tr.close()
	tr.close()
	if reset.Valid() {
		t.Fatal("leaked preview")
	}
}

func TestPreviewDuration(t *testing.T) {
	e := vfx.NewEffect("Pulse", vfx.Shockwave("Ring"))
	e.Markers = map[string]matrix.Float{"cue": 3}
	m := &e.Layers[0].Emission
	m.At, m.Delay, m.Bursts[0].At, m.Bursts[0].Time = "cue", .3, "cue", .25
	if previewDuration(&e) != 8 {
		t.Fatal("omitted delay, marker, or particle tail")
	}
	m.Duration, m.Loop = 5, true
	if previewDuration(&e) != 9 {
		t.Fatal("loop should include a complete cycle")
	}
}
