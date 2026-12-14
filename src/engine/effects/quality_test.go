package effects

import (
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func TestAdaptiveGPUFeedback(t *testing.T) {
	q := qualityController{target: 10 * time.Millisecond, percent: 100, floor: 30}
	s := rendering.GPUFrameTiming{Supported: true, Duration: 12 * time.Millisecond}
	advance := func(n int) {
		for range n {
			s.Sequence++
			q.observe(s)
		}
	}
	advance(2)
	for range 100 {
		q.observe(s)
	}
	if q.percent != 100 {
		t.Fatal("reused timestamp caused quality loss")
	}
	advance(1)
	if q.percent != 75 {
		t.Fatal("no response to overload")
	}
	advance(10)
	if q.percent != 75 {
		t.Fatal("reacted to old in-flight measurements")
	}
	advance(100)
	if q.percent != 30 {
		t.Fatal("quality floor not respected")
	}
	s.Duration = 9 * time.Millisecond
	advance(100)
	if q.percent != 30 {
		t.Fatal("no headroom for recovery")
	}
	s.Duration = 5 * time.Millisecond
	s.Dropped = 1
	advance(100)
	s.Dropped = 0
	s.Supported = false
	advance(100)
	s.Supported = true
	advance(23)
	if q.percent != 30 {
		t.Fatal("incomplete samples counted towards recovery")
	}
	advance(1)
	if q.percent != 35 {
		t.Fatal("expected gradual recovery")
	}
	advance(600)
	if q.percent != 100 {
		t.Fatal("quality did not recover")
	}
}

func TestBudgetedPool(t *testing.T) {
	for _, b := range []Budget{{MaxDrawPerLayer: -1}, {MaxDrawPerLayer: vfx.MaxParticles + 1}, {MinPercent: 101}, {MinPercent: -1}, {TargetGPUFrame: -1}} {
		if _, err := ReserveBudgeted(nil, nil, 1, b); err == nil {
			t.Fatalf("accepted invalid budget %+v", b)
		}
	}
	l := vfx.Sparks("Quality")
	l.Capacity, l.Rate, l.Lifetime, l.Emission = 32768, 32768, matrix.Vec2{1, 1}, vfx.Emission{}
	l.Appearance.Blend = "additive"
	plan, err := vfx.Compile(vfx.NewEffect("Test", l))
	if err != nil {
		t.Fatal(err)
	}
	p := reserveBindings(plan, 2, 1)
	g := new(rendering.GPUDevice)
	p.configureBudget(g, plan, Budget{MaxDrawPerLayer: 16384, TargetGPUFrame: time.Millisecond})
	defer p.Close()
	a, _ := p.Acquire()
	b, _ := p.Acquire()
	if p.QualityPercent() != 100 || p.quality.floor != 25 {
		t.Fatal("invalid initial quality")
	}
	if n := testing.AllocsPerRun(100, func() {
		a.Step(vfx.Tick, matrix.Vec3Zero())
		b.Step(vfx.Tick, matrix.Vec3Zero())
		p.quality.percent = 50
		p.applyQuality()
		p.update(vfx.Tick)
	}); n != 0 {
		t.Fatalf("budgeted update allocated %g times", n)
	}
	for _, h := range []Playback{a, b} {
		batch := &p.slots[h.player.Index()].batches[0]
		if live, dropped := h.LayerStats(0); live != 32768 || dropped != 0 || batch.DrawCapacity() != 16384 ||
			batch.DrawPercent != 50 || !batch.Additive {
			t.Fatal("draw limits must affect both leases without changing their simulation")
		}
	}
	p.Close()
	if p.quality.device != nil || p.quality.stop != nil {
		t.Fatal("observer leaked")
	}
}
