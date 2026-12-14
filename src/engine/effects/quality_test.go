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

func TestCinematicLightingBudget(t *testing.T) {
	base := vfx.Smoke("Fog")
	base.Appearance.Cinematic = vfx.Cinematic{Lighting: "lit", Volume: true}
	e := vfx.NewEffect("Lit smoke", base)
	for _, priority := range []string{"background", "high", "critical"} {
		l := base.Clone(priority)
		l.QualityPriority = priority
		e.Add(l)
	}
	e.Add(vfx.Sparks("Unlit"))
	plan, err := vfx.Compile(e)
	if err != nil {
		t.Fatal(err)
	}
	p := reserveBindings(plan, 2, 0)
	defer p.Close()
	for i := range p.slots {
		for j := range plan.Layers() {
			p.slots[i].batches[j].Surface = effectSurface(plan.Cinematic(j), false)
		}
	}
	device := new(rendering.GPUDevice)
	p.configureBudget(device, plan, Budget{TargetGPUFrame: time.Millisecond})
	if p.quality.device != device {
		t.Fatal("CPU-simulated fog did not subscribe to the GPU budget")
	}
	a, _ := p.Acquire()
	b, _ := p.Acquire()
	if n := testing.AllocsPerRun(100, func() {
		p.quality.percent = 50
		p.applyQuality()
		a.Step(vfx.Tick, matrix.Vec3{})
		b.Step(vfx.Tick, matrix.Vec3{})
	}); n != 0 {
		t.Fatalf("adaptive lighting allocated %v times", n)
	}
	for _, h := range []Playback{a, b} {
		for i, want := range []int{50, 25, 75, 100, 0} {
			if h.LayerLightingPercent(i) != want || h.LayerQualityPercent(i) != 100 {
				t.Fatalf("wrong lighting tier or changed CPU density: %s %d", plan.LayerName(i), h.LayerLightingPercent(i))
			}
		}
	}
	p.quality.percent = 100
	p.applyQuality()
	if b.LayerLightingPercent(0) != 100 {
		t.Fatal("lighting quality did not recover")
	}
	a.Close()
	if a.LayerLightingPercent(0) != 0 || b.LayerLightingPercent(-1) != 0 {
		t.Fatal("stale or invalid layer reported lighting")
	}
}

func TestBudgetedPool(t *testing.T) {
	for _, b := range []Budget{
		{MaxDrawPerLayer: -1}, {MaxDrawPerLayer: vfx.MaxParticles + 1}, {MinPercent: 101},
		{MinPercent: -1}, {TargetGPUFrame: -1}, {FixedPercent: -1}, {FixedPercent: 101},
		{FixedPercent: 35, MinPercent: 50}, {FixedPercent: 50, TargetGPUFrame: time.Millisecond},
		{TargetCoverage: -1}, {TargetCoverage: matrix.NaN()}, {TargetCoverage: matrix.Inf(1)},
	} {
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

func TestLayerQualityPriorities(t *testing.T) {
	base := vfx.Sparks("Default")
	base.Capacity, base.Rate, base.Lifetime, base.Emission = 32768, 32768, matrix.Vec2{1, 1}, vfx.Emission{}
	e := vfx.NewEffect("Priority", base)
	for _, priority := range []string{"background", "high", "critical", "normal"} {
		l := base.Clone(priority)
		l.QualityPriority = priority
		e.Add(l)
	}
	small := base.Clone("CPU")
	small.Capacity, small.Rate = 100, 100
	e.Add(small)
	plan, err := vfx.Compile(e)
	if err != nil {
		t.Fatal(err)
	}
	p := reserveBindings(plan, 2, 16384)
	defer p.Close()
	p.configureBudget(nil, plan, Budget{MaxDrawPerLayer: 4096, FixedPercent: 75})
	a, _ := p.Acquire()
	b, _ := p.Acquire()
	check := func(want [6]int) {
		t.Helper()
		for _, h := range []Playback{a, b} {
			for i, w := range want {
				if got := h.LayerQualityPercent(i); got != w {
					t.Fatalf("%s got %d%%, want %d%%", plan.LayerName(i), got, w)
				}
				batch := &p.slots[h.player.Index()].batches[i]
				if i < 5 && (batch.DrawCapacity() != 4096 || !h.GPULayer(i)) {
					t.Fatal("layer priority changed a hard limit")
				}
			}
		}
	}
	if p.QualityPercent() != 75 || p.quality.device != nil || p.quality.stop != nil {
		t.Fatal("fixed density must not start a GPU observer")
	}
	check([6]int{75, 50, 100, 100, 75, 100})
	p.quality.percent = 50
	p.applyQuality()
	check([6]int{50, 25, 75, 100, 50, 100})
	p.configureBudget(nil, plan, Budget{MaxDrawPerLayer: 4096, TargetCoverage: .5, FixedPercent: 35, MinPercent: 35})
	for i, priority := range []string{"normal", "background", "high", "critical", "normal"} {
		d := p.slots[0].batches[i].Density
		if d == nil || d.Priority != priority || d.TargetCoverage != .5 || d.MinPercent != 35 || d != p.slots[1].batches[i].Density {
			t.Fatalf("coverage settings lost for %s", priority)
		}
	}
	check([6]int{35, 35, 35, 100, 35, 100})
	p.quality.percent = 100
	p.applyQuality()
	check([6]int{100, 100, 100, 100, 100, 100})
	if a.LayerQualityPercent(-1) != 0 || a.LayerQualityPercent(plan.Layers()) != 0 {
		t.Fatal("invalid layer reported quality")
	}
	stale := a
	a.Close()
	a, _ = p.Acquire()
	if stale.LayerQualityPercent(0) != 0 || a.LayerQualityPercent(0) != 100 {
		t.Fatal("expired lease reported quality")
	}
}
