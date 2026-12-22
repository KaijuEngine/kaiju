package gilab

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestGuidedPacking(t *testing.T) {
	var slots [66]surfacePatch
	var mapping [66]uint8
	for i := range slots {
		slots[i].id = i
		slots[i].age = 1
		slots[i].history[0] = vec{1, 1, 1}
		slots[i].fresh[0] = vec{2, 2, 2}
		mapping[i] = uint8(i % 3)
	}
	g := newGuidedCache(3, len(slots))
	for block := range 2 {
		k := 1 - block
		g.observe(slots[:], mapping[:], k*64, min(k*64+64, len(slots)))
	}
	prev := g.samples[0]
	if prev.side != 0 || prev.region != 0 || prev.now != 2*prev.old {
		t.Fatal("incorrect paired samples")
	}
	slots[0], slots[65] = slots[65], slots[0]
	slots[1].age = 0
	g.observe(slots[:], mapping[:], 0, len(slots))
	if g.samples[65] != prev || g.samples[0].region != 2 || g.samples[1].side != 2 {
		t.Fatal("moved or cold receiver changed sample identity")
	}
}

func TestGuidedFallback(t *testing.T) {
	s, c := newSurface(settings{scene: 2, size: .4, columns: 6}, 4)
	c.enableGuided(s)
	if c.localized.guided == nil || c.localized.bytes() != 0 {
		t.Fatal("over-budget topology should use Temporal without regional buffers")
	}
}

func TestGuidedAgreement(t *testing.T) {
	var tr temporalCache
	tr.configure(.25)
	g := newGuidedCache(1, 0)
	// Same combined change under two partitions. A contradiction must
	// carry less weight than two estimates that corroborate one another.
	g.configure(0, splitFlux{fluxPair{1, 2}, fluxPair{1, 2}}, &tr)
	strong, filter := g.trust[0], g.filters[0]
	g.configure(0, splitFlux{fluxPair{1, 4}, fluxPair{1, 0}}, &tr)
	weak := g.trust[0]
	if !(strong > .9 && weak >= 0 && weak < strong && g.filters[0].change < filter.change && g.filters[0].alpha < filter.alpha) {
		t.Fatalf("unexpected trust or filter response %v/%v %+v/%+v", strong, weak, filter, g.filters[0])
	}
	for _, f := range []splitFlux{{}, {fluxPair{1, 0}, fluxPair{0, 1}}, {fluxPair{1, 1}, fluxPair{1, 1}}} {
		g.configure(0, f, &tr)
		if g.trust[0] != 0 || g.filters[0].change != 0 {
			t.Fatal("no net change should produce no correction")
		}
	}
	g.configure(0, splitFlux{fluxPair{4, 0}, fluxPair{4, 0}}, &tr)
	if g.filters[0].change >= 0 || g.filters[0].change < -1 {
		t.Fatal("invalid attenuation")
	}
}

func TestGuidedMotion(t *testing.T) {
	o, cam := (studyConfig{scene: 2}).pose(0)
	o.size = .4
	s, c := newSurface(o, 4)
	b, base := newSurface(o, 4)
	s.camera, b.camera = cam, cam
	c.enableGuided(s)
	base.enableTemporal(b)
	l := c.localized
	if cacheBytes(s, c)-cacheBytes(b, base) != l.bytes() || l.guided.bytes() == 0 {
		t.Fatal("incorrect Guided storage")
	}
	hits := motionHits(s.world)
	c.discover(s, hits, false)
	base.discover(b, hits, false)
	for range 48 {
		c.advance(s, -1)
		base.advance(b, -1)
	}
	checkPipelineState(t, base, c)
	varied := false
	for j := 0; j <= 16; j++ {
		a := movingShutter(o.scene, -1+scalar(j)/8)
		s.shutter, s.transport.shutter, b.shutter, b.transport.shutter = a, a, a, a
		c.advance(s, -1)
		base.advance(b, -1)
		if !l.ready || !c.temporal.active || c.traced != base.traced || c.predictive.predicted != base.predictive.predicted || c.directEvaluations() != base.directEvaluations() || len(c.slots) != len(base.slots) {
			t.Fatalf("incorrect work on frame %d", j)
		}
		for i := range c.gathered {
			p, q := &c.slots[i], &base.slots[i]
			if p.id != q.id || p.history[0] != q.history[0] || c.predictive.tiles[i] != base.predictive.tiles[i] {
				t.Fatalf("tile %d changed transport", i)
			}
			w := l.guided.trust[l.region[p.id]]
			if !(0 <= w && w <= 1) {
				t.Fatalf("invalid trust %v", w)
			}
			varied = varied || w > 0 && p.history[1] != q.history[1]
			for _, layer := range p.history {
				for _, v := range layer {
					if !(v >= 0) || matrix.IsInf(v, 0) {
						t.Fatal("invalid radiance")
					}
				}
			}
		}
	}
	if !varied {
		t.Fatal("regional prediction was inert")
	}
	c.discover(s, hits, false)
	if l.ready || c.temporal.active {
		t.Fatal("view change retained prediction")
	}
	s.light.power = vec{}
	s.transport.light = s.light
	c.advance(s, -1)
	for _, p := range c.slots {
		if p.history != (layers{}) {
			t.Fatal("retained radiance after power loss")
		}
	}
}

func TestGuidedBounceSeparation(t *testing.T) {
	var tr temporalCache
	tr.configure(.25)
	g := newGuidedCache(1, 0)
	// A brightening wall and its darkening neighbour can contribute
	// opposite signs at the first and second bounce.
	rise := splitFlux{fluxPair{1, 3}, fluxPair{1, 3}}
	fall := splitFlux{fluxPair{3, 0}, fluxPair{3, 0}}
	g.next[0] = rise
	g.configure(0, fall, &tr)
	a := g.filters[0]
	g.next[0] = fall
	g.configure(0, fall, &tr)
	b := g.filters[0]
	if a.old != b.old || a.resolved != b.resolved || a.fresh != b.fresh {
		t.Fatal("one-hop observation altered higher bounces")
	}
	if !(a.change > a.pairedChange && a.pairedChange > 0 && b.pairedChange < 0 && b.pairedChange > b.change && b.change >= -1) {
		t.Fatalf("paired observation must reduce the regional contribution %+v %+v", a, b)
	}
	if !(b.old >= 0 && b.resolved >= 0 && b.fresh > 0) {
		t.Fatal("extinction produced negative higher-bounce weights")
	}
}
