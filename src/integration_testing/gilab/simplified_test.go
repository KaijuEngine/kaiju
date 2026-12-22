package gilab

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSimplifiedStorage(t *testing.T) {
	for _, columns := range []int{0, 6} {
		o := settings{scene: 2, size: .4, columns: columns}
		s, c := newSurface(o, 4)
		c.enableSimplified(s)
		l := c.localized
		n := len(l.regions)
		if !c.simplifiedEnabled() || c.recoveryEnabled() || l.guided != nil ||
			l.drift != nil || c.temporal.confidence != nil || len(l.simplified.filters) != n {
			t.Fatal("unexpected auxiliary receiver state or mode")
		}
		base, ref := newSurface(o, 4)
		ref.enableTemporal(base)
		if cacheBytes(s, c)-cacheBytes(base, ref) != l.bytes() {
			t.Fatal("incorrect regional storage accounting")
		}
		if columns == 0 {
			ref.enableRecovery(base)
			if n == 0 || cacheBytes(s, c) >= cacheBytes(base, ref) {
				t.Fatal("expected a smaller regional predictor")
			}
			continue
		}
		if l.bytes() != 0 {
			t.Fatal("fragmented geometry should use Temporal")
		}
		hits := motionHits(s.world)
		c.discover(s, hits, false)
		ref.discover(base, hits, false)
		for j := range 16 {
			advanceMotion(s, c, o, max(0, j-12))
			advanceMotion(base, ref, o, max(0, j-12))
			if !slices.Equal(s.values, base.values) || c.recovering() {
				t.Fatal("fallback diverged from Temporal")
			}
		}
	}
}

func TestSimplifiedStop(t *testing.T) {
	o, cam := (studyConfig{scene: 2}).pose(0)
	o.size = .4
	o = motionPose(o, 0)
	s, c := newSurface(o, 4)
	s.camera = cam
	c.enableSimplified(s)
	hits := motionHits(s.world)
	c.discover(s, hits, false)
	for range 32 {
		c.advance(s, -1)
	}
	id := c.slots[0].id
	if _, ok := c.simplifiedChange(id); ok {
		t.Fatal("stationary startup advertised a forecast")
	}
	for j := 1; j <= 5; j++ {
		advanceMotion(s, c, o, j)
	}
	d, ok := c.simplifiedChange(id)
	if !ok || matrix.Abs(d) > 1 || c.recovering() {
		t.Fatal("missing or unbounded moving prediction")
	}
	// A single rebase followed by four normal batches. The old signal
	// remains available to the inspector only during that window.
	strength := min(1, 4*matrix.Abs(d))
	for j := 1; j <= bounces; j++ {
		c.advance(s, -1)
		v, ok := c.recoveryChange(id)
		if j == bounces {
			if ok || c.recovering() {
				t.Fatal("stale adjustment after relighting")
			}
			break
		}
		if !ok || v != strength || c.recoveryState().step != j {
			t.Fatal("recovery lost the last regional change")
		}
		tile := c.adaptive.tiles[c.lookup[id]-1]
		for b := 1; b <= bounces; b++ {
			batches := scalar(2)
			if b == 1 {
				batches = 6
			}
			want := scalar(tile.rays) * (batches*(1-.75*strength) + scalar(j))
			if matrix.Abs(tile.weight[b]-want) > .00001 {
				t.Fatalf("step %d bounce %d weight %g, want %g", j, b, tile.weight[b], want)
			}
		}
	}
	advanceMotion(s, c, o, 6)
	c.advance(s, -1)
	if !c.recovering() {
		t.Fatal("second stop did not rearm")
	}
	c.discover(s, hits, false)
	if c.recovering() || c.localized.ready || c.recoveryState().last != 0 {
		t.Fatal("rediscovery retained stale history")
	}
}
