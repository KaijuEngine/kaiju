package gilab

import (
	"slices"
	"testing"
)

func TestRecoveryPrior(t *testing.T) {
	var a recoveryCache
	for _, test := range []struct{ change, first, higher scalar }{
		{0, 24, 8}, {-.125, 15, 5}, {.125, 15, 5}, {1, 6, 2}, {-1, 6, 2},
	} {
		tile := adaptiveTile{rays: 4, variance: .5}
		tile.weight[0] = 11
		a.start(&regionFilter{change: test.change}, &tile)
		if tile.rays != 4 || tile.variance != .5 || tile.weight[0] != 11 || tile.weight[1] != test.first {
			t.Fatalf("unexpected prior at %v: %+v", test.change, tile)
		}
		for _, w := range tile.weight[2:] {
			if w != test.higher {
				t.Fatalf("higher-bounce weight %v, want %v", w, test.higher)
			}
		}
	}
}

func TestRecoveryWindow(t *testing.T) {
	o, cam := (studyConfig{scene: 2}).pose(0)
	o.size = .4
	o = motionPose(o, 0)
	s, c := newSurface(o, 4)
	base, ref := newSurface(o, 4)
	s.camera, base.camera = cam, cam
	c.enableRecovery(s)
	ref.enableCorrection(base)
	hits := motionHits(s.world)
	c.discover(s, hits, false)
	ref.discover(base, hits, false)
	for range 32 {
		c.advance(s, -1)
		ref.advance(base, -1)
	}
	if c.recovering() || cacheBytes(s, c) != cacheBytes(base, ref) {
		t.Fatal("stationary startup triggered recovery or added tile storage")
	}
	// No sweep flag. Trigger from the observed lighting change alone.
	for i := 1; i <= 5; i++ {
		advanceMotion(s, c, o, i)
		advanceMotion(base, ref, o, i)
		if c.recovering() || !slices.Equal(s.values, base.values) {
			t.Fatal("recovery changed uninterrupted motion")
		}
	}
	var first scalar
	for j := 1; j <= bounces; j++ {
		c.advance(s, -1)
		ref.advance(base, -1)
		if j == bounces {
			if c.recovering() {
				t.Fatal("window outlived relighting")
			}
			break
		}
		if c.recoveryState().step != j || c.traced != ref.traced || c.predictive.predicted != ref.predictive.predicted || c.directEvaluations() != ref.directEvaluations() {
			t.Fatalf("incorrect sampling or recovery step at stop %d", j)
		}
		if j == 1 {
			first = c.adaptive.tiles[0].weight[1]
			if slices.Equal(s.values, base.values) {
				t.Fatal("no response at stop")
			}
		} else if c.adaptive.tiles[0].weight[1] != first+scalar((j-1)*4) {
			t.Fatal("prior was reset more than once")
		}
	}
	advanceMotion(s, c, o, 6)
	c.advance(s, -1)
	if !c.recovering() {
		t.Fatal("second stop did not rearm")
	}
	advanceMotion(s, c, o, 5)
	if c.recovering() {
		t.Fatal("reversal retained the stop")
	}
	c.advance(s, -1)
	if c.recoveryState().step != 1 {
		t.Fatal("pause did not restart from the new pose")
	}
	c.discover(s, hits, false)
	c.advance(s, -1)
	if c.recovering() {
		t.Fatal("rediscovery retained stale recovery")
	}
	advanceMotion(s, c, o, 6)
	advanceMotion(s, c, o, motionSteps)
	c.advance(s, -1)
	if c.recovering() {
		t.Fatal("large jump reused the previous forecast")
	}
	advanceMotion(s, c, o, motionSteps-1)
	s.light.power = vec{}
	s.transport.light = s.light
	c.advance(s, -1)
	if c.recovering() || c.recoveryState().last != 0 {
		t.Fatal("lamp power change retained recovery")
	}
}

func TestRecoveryFallback(t *testing.T) {
	s, c := newSurface(settings{scene: 2, size: .4, columns: 6}, 4)
	c.enableRecovery(s)
	if !c.recoveryEnabled() || c.localized.bytes() != 0 {
		t.Fatal("fragmented map allocated receiver storage")
	}
	if _, ok := c.recoveryChange(0); ok {
		t.Fatal("advertised a recovery signal without a map")
	}
}
