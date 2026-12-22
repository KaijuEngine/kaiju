package gilab

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestCorrectionOpposingLinks(t *testing.T) {
	// Equal numbers of openings and closures have zero net count, yet
	// carry different colors. Wrap the ring and alias both virtual IDs.
	s, _ := newSurface(settings{scene: 2, size: .4}, 4)
	var tile predictiveTile
	tile.replay, tile.reused = 29, transportWindow
	tile.links[29], tile.links[28] = 1, 2
	donors := []int32{3, 2}
	var mask correctionMask
	mask.mark(0, false)
	mask.mark(31, true)
	s.faces[s.origins[0].face].rho = vec{1, .5, .25}
	var p surfacePatch
	p.history[0], p.history[1] = vec{1, 2, 3}, vec{4, 5, 6}
	want := p.history
	for b := 2; b <= bounces; b++ {
		s.values[3][b-1] = vec{256 * scalar(b), 0, 256}
		s.values[2][b-1] = vec{0, 256, 256}
		p.history[b] = vec{1, .25, 2}
		want[b] = vec{1 + scalar(b), 0, 2}
	}
	var a correctionCache
	a.correct(s, donors, &p, &tile, mask, 0)
	if p.history[2] != (vec{1, .25, 2}) {
		t.Fatal("changed a fully refreshed layer")
	}
	a.correct(s, donors, &p, &tile, mask, .5)
	if p.history != want {
		t.Fatalf("incorrect retained RGB correction, got %v want %v", p.history, want)
	}
}

func TestCorrectionMotion(t *testing.T) {
	o, cam := (studyConfig{scene: 2}).pose(0)
	o.size = .4
	s, c := newSurface(o, 4)
	b, base := newSurface(o, 4)
	s.camera, b.camera = cam, cam
	c.enableCorrection(s)
	base.enableVisibility(b)
	v := c.visibilityState()
	if !c.correctionEnabled() || c.visibilityEnabled() || cacheBytes(s, c)-cacheBytes(b, base) != 8*len(v.samples) {
		t.Fatal("incorrect mode or mask storage")
	}
	hits := motionHits(s.world)
	c.discover(s, hits, false)
	base.discover(b, hits, false)
	for range 48 {
		c.advance(s, -1)
		base.advance(b, -1)
	}
	var opened, closed, repaired bool
	for j := 0; j <= 8; j++ {
		a := movingShutter(o.scene, -1+scalar(j)/4)
		s.shutter, s.transport.shutter, b.shutter, b.transport.shutter = a, a, a, a
		c.advance(s, -1)
		base.advance(b, -1)
		if c.traced != base.traced || c.predictive.predicted != base.predictive.predicted || c.directEvaluations() != base.directEvaluations() {
			t.Fatalf("work changed at step %d", j)
		}
		for i := range c.gathered {
			p := &c.slots[i]
			if _, ok := c.correctionChange(p.id); !ok {
				continue
			}
			m := v.correction.masks[i]
			if m.opened&m.closed != 0 || (m.opened|m.closed)>>c.predictive.tiles[i].reused != 0 {
				t.Fatalf("invalid changed paths %+v", m)
			}
			opened = opened || m.opened != 0
			closed = closed || m.closed != 0
			if m.opened|m.closed != 0 {
				repaired = repaired || p.history[2] != base.slots[i].history[2]
			}
			for _, layer := range p.history {
				for _, x := range layer {
					if !(x >= 0) || matrix.IsInf(x, 0) {
						t.Fatal("invalid lighting")
					}
				}
			}
		}
	}
	if !opened || !closed || !repaired {
		t.Fatal("motion did not exercise both correction directions")
	}
	a := movingShutter(o.scene, -1)
	s.shutter, s.transport.shutter = a, a
	c.advance(s, -1)
	for i := range c.gathered {
		if _, ok := c.correctionChange(c.slots[i].id); ok {
			t.Fatal("reported a repair during a shutter jump")
		}
	}
	c.discover(s, hits, false)
	if _, ok := c.correctionChange(c.slots[0].id); ok {
		t.Fatal("stale correction after rediscovery")
	}
	s.light.power = vec{}
	s.transport.light = s.light
	c.advance(s, -1)
	for _, p := range c.slots {
		if p.history != (layers{}) {
			t.Fatal("power loss retained lighting")
		}
	}
}

func TestCorrectionFallback(t *testing.T) {
	s, c := newSurface(settings{scene: 2, size: .4, columns: 6}, 4)
	c.enableCorrection(s)
	if !c.correctionEnabled() || c.localized.bytes() != 0 {
		t.Fatal("fragmented topology allocated regional storage")
	}
	if _, ok := c.correctionChange(0); ok {
		t.Fatal("fallback showed a correction")
	}
}
