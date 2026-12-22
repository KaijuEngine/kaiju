package gilab

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestConfidenceEvidence(t *testing.T) {
	var single, positive, negative, opposed confidenceEvidence
	single.add(.5)
	positive, opposed = single, single
	positive.add(.5)
	opposed.add(-.5)
	negative.add(-.5)
	negative.add(-.5)
	if opposed.weight() != 0 || !(0 < single.weight() && single.weight() < positive.weight() && positive.weight() <= 1) || positive.weight() != negative.weight() {
		t.Fatal("expected coherent changes of either sign to outweigh a lone or contradictory sample")
	}
}

func TestConfidenceField(t *testing.T) {
	var slots [65]surfacePatch
	slots[0].history[0] = vec{2, 2, 2}
	slots[64].fresh[0] = vec{1, 1, 1}
	a := temporalCache{flux: make([]fluxPair, 3)}
	a.flux[2].now = 99 // unused capacity left over from a larger view
	a.observeBlock(slots[64:], 1)
	a.observeBlock(slots[:64], 0)
	a.reduce(len(slots), true)
	if !(a.drift > -.5 && a.drift < -.49) {
		t.Fatalf("unexpected field change %v", a.drift)
	}
	a.reduce(len(slots), false)
	if a.drift != 0 {
		t.Fatal("lamp motion alone retained blocker correction")
	}
}

func TestConfidenceShutterReplay(t *testing.T) {
	o, cam := (studyConfig{scene: 2}).pose(0)
	o.size = .4
	s, c := newSurface(o, 4)
	b, base := newSurface(o, 4)
	s.camera, b.camera = cam, cam
	c.enableConfidence(s)
	base.enableTemporal(b)
	if cacheBytes(s, c)-cacheBytes(b, base) != storage(c.temporal.confidence)+storage(c.temporal.flux) {
		t.Fatal("missing confidence storage")
	}
	hits := motionHits(s.world)
	c.discover(s, hits, false)
	base.discover(b, hits, false)
	for range 48 {
		c.advance(s, -1)
		base.advance(b, -1)
	}
	checkPipelineState(t, base, c)
	var blocked, clear, wrapped int
	for j := 0; j <= 16; j++ {
		a := movingShutter(o.scene, -1+scalar(j)/8)
		s.shutter, s.transport.shutter, b.shutter, b.transport.shutter = a, a, a, a
		c.advance(s, -1)
		base.advance(b, -1)
		if !c.temporal.active || c.traced != base.traced || c.predictive.predicted != base.predictive.predicted || c.directEvaluations() != base.directEvaluations() || len(c.slots) != len(base.slots) {
			t.Fatalf("incorrect work on fixed-light frame %d", j)
		}
		for i := 0; i < c.gathered; i++ {
			p, q := &c.slots[i], &base.slots[i]
			plan := &c.predictive.tiles[i]
			if p.id != q.id || p.history[0] != q.history[0] || *plan != base.predictive.tiles[i] {
				t.Fatalf("tile %d changed transport", i)
			}
			if w := c.temporal.confidence[i]; !(0 <= w && w <= 1) {
				t.Fatalf("invalid confidence %v", w)
			}
			for _, layer := range p.history {
				for _, v := range layer {
					if !(v >= 0) || matrix.IsInf(v, 0) {
						t.Fatal("invalid radiance")
					}
				}
			}
			// Compare each fully replayed batch against tracing the original
			// directions again. Blocked links must keep the backing surface ID.
			if plan.reused != c.rays {
				continue
			}
			for k := range c.rays {
				start, d := c.direction(s, p.id, k, c.rays)
				hit := s.transport.trace(start, d, 100)
				donor := s.transport.patch(hit)
				seq := plan.replay + uint32(k)
				if int(plan.links[seq%transportWindow])-1 != donor {
					t.Fatal("replay lost backing surface")
				}
				if donor < 0 || s.covered[donor] {
					continue
				}
				if seq >= transportWindow {
					wrapped++
				}
				want := int32(c.spatial.donor[donor])
				if a.blocksHit(start, d, &s.faces[hit.face]) {
					want = -1
					blocked++
				} else {
					clear++
				}
				if got := c.hits[i*c.rays+k]; got != want {
					t.Fatalf("replayed donor %d, expected %d", got, want)
				}
			}
		}
	}
	if blocked == 0 || clear == 0 || wrapped == 0 {
		t.Fatalf("insufficient replay coverage %d/%d/%d", blocked, clear, wrapped)
	}
}
