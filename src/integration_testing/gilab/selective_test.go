package gilab

import (
	"io"
	"slices"
	"testing"
)

func TestSelectiveBatches(t *testing.T) {
	for _, count := range []int{1, 2, 4, 8, 16, 32} {
		c := &surfaceCache{slots: []surfacePatch{{age: 12}}, seen: []bool{true}}
		var tile predictiveTile
		for i := range transportWindow {
			tile.remember(i)
		}
		// A stable tile covers all learned directions before the scheduled
		// refresh. A sudden lighting change overrides the same schedule.
		seen := make(map[int]bool)
		for frame := 0; frame <= transportWindow/count; frame++ {
			c.frame = frame
			tile.reused, tile.fallback = 0, false
			c.selectBatch(0, &tile, count)
			if frame == transportWindow/count {
				if !tile.fallback || tile.reused != 0 {
					t.Fatal("no periodic refresh")
				}
				break
			}
			if tile.fallback || tile.reused != count {
				t.Fatal("stable tile missed reuse")
			}
			for j := range tile.reused {
				id := int(tile.links[(tile.replay+uint32(j))%transportWindow]) - 1
				seen[id] = true
			}
		}
		if len(seen) != transportWindow {
			t.Fatal("incomplete rotation")
		}
		c.frame = 0
		tile.fallback = false
		c.slots[0].fresh[0] = vec{1, 1, 1}
		c.selectBatch(0, &tile, count)
		if !tile.fallback || tile.reused != 0 {
			t.Fatal("ignored local lighting change")
		}
	}
}

func TestSelectiveRelighting(t *testing.T) {
	o := settings{scene: 0, size: .4}
	s, c := newSurface(o, 4)
	c.enableSelective(s)
	d := monitor(s, c)
	c.discover(s, nil, true)
	for range 24 {
		c.advance(s, -1)
	}
	for frame := range 20 {
		if frame == 6 {
			s.camera = preset(1)
			c.discover(s, nil, true)
		}
		s.opts.step += .2
		s.light = s.opts.emitter()
		s.transport.light = s.light
		c.advance(s, -1)
		a := c.predictive
		if a.predicted == 0 || a.fallbacks == 0 || a.predicted+c.traced != c.gathered*c.rays {
			t.Fatal("expected a mix of cached and fresh tiles")
		}
		shared := 0
		for i := range c.gathered {
			p, tile := &c.slots[i], &a.tiles[i]
			if tile.reused != 0 && (tile.fallback || tile.reused != c.rays) {
				t.Fatal("partial reuse")
			}
			for j, r := range d.samples[i*c.rays : (i+1)*c.rays] {
				if r.shared {
					shared++
				}
				start, dir := c.direction(s, p.id, j, c.rays)
				if s.patch(s.trace(start, dir, 100))+1 != r.donor {
					t.Fatal("incorrect replayed intersection")
				}
			}
		}
		if d.directSamples != c.gathered*4+a.predicted+c.traced-d.escapes-shared {
			t.Fatal("direct evaluation mismatch")
		}
	}
	// A power cycle interrupts a moving lamp, including its live window.
	lit := s.light
	s.light.power, s.transport.light.power = vec{}, vec{}
	c.advance(s, -1)
	if c.traced != 0 || c.predictive.predicted != 0 || c.predictive.fallbacks != 0 || c.clamp {
		t.Fatal("stale work in darkness")
	}
	s.light, s.transport.light = lit, lit
	c.advance(s, -1)
	if c.predictive.predicted != 0 || c.clamp || c.traced != c.gathered*c.rays {
		t.Fatal("power restoration must start with fresh samples")
	}
}

func TestSelectivePowerCycleMatchesSpatial(t *testing.T) {
	o := settings{size: .4}
	s, c := newSurface(o, 4)
	base, b := newSurface(o, 4)
	c.enableSelective(s)
	b.enableSpatial(base)
	c.discover(s, nil, true)
	b.discover(base, nil, true)
	lit := s.light
	for i := range 72 {
		l := lit
		if i >= 32 && i < 48 {
			l.power = vec{}
		}
		s.light, s.transport.light, base.light, base.transport.light = l, l, l, l
		c.advance(s, -1)
		b.advance(base, -1)
		if c.traced != b.traced || !slices.Equal(s.values, base.values) {
			t.Fatalf("spatial mismatch at %d", i)
		}
	}
}

func TestBrightnessOverrides(t *testing.T) {
	for _, opts := range []MeasureOptions{{Selective: true, Bounds: "unknown"}, {Bounds: "on"}} {
		if MeasureWithOptions(io.Discard, "replay", opts) == nil {
			t.Fatal("accepted invalid bounds")
		}
	}
	for _, policy := range []string{"spatial", "predictive", "selective"} {
		for _, bounds := range []boundsMode{boundsAuto, boundsOff, boundsOn} {
			o := settings{size: .4}
			s, c := newSurface(o, 4)
			enableQualityMode(t, s, c, policy)
			c.bounds = bounds
			c.discover(s, nil, true)
			for i := range 10 {
				if i == 3 {
					s.opts.step = 4
					s.light = s.opts.emitter()
					s.transport.light = s.light
				}
				c.advance(s, -1)
				want := (bounds == boundsOn || (bounds == boundsAuto && policy != "spatial")) && i >= 3 && i < 3+bounces
				if c.clamp != want {
					t.Fatalf("%s %s at %d: bounds=%v, expected %v", policy, bounds, i, c.clamp, want)
				}
			}
		}
	}
}
