package gilab

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSpatialDonorResolution(t *testing.T) {
	s, c := newSurface(settings{scene: 6, size: .2, closed: true}, 4)
	c.enableSpatial(s)
	check := func() {
		t.Helper()
		merged := 0
		for id, alias := range c.spatial.donor {
			a, b := s.origins[id], s.origins[alias]
			if a.face != b.face || c.spatial.donor[alias] != alias {
				t.Fatal("cross-face or chained donor mapping")
			}
			if id != int(alias) {
				merged++
				if s.covered[id] || s.covered[alias] || c.seen[id] || c.seen[alias] {
					t.Fatal("covered or visible patch merged")
				}
			}
		}
		if merged == 0 || c.spatial.merged != merged {
			t.Fatal("invalid merged address count")
		}
	}
	check()
	// A narrow visible sliver can fall between discovery samples.
	// A resident shared donor still has to reach the display resolve.
	for id, alias := range c.spatial.donor {
		if int(alias) != id {
			c.request(int(alias))
			c.slots[0].age = 1
			c.slots[0].display = plaster
			if got := c.estimate(s, s.origins[id]); got != plaster {
				t.Fatalf("missing fine patch recovered %v, expected %v", got, plaster)
			}
			c.lookup[alias] = 0
			c.slots = c.slots[:0]
			break
		}
	}
	old := slices.Clone(c.spatial.donor)
	c.discover(s, nil, true)
	check()
	if slices.Equal(old, c.spatial.donor) {
		t.Fatal("new view failed to promote visible fine patches")
	}
	for range 12 {
		c.advance(s, -1)
	}
	for id, h := range s.origins {
		if s.faces[h.face].name == "Far wall" && s.values[id] != (layers{}) {
			t.Fatal("indirect lighting crossed the closed partition")
		}
	}
}

func TestSpatialBatches(t *testing.T) {
	o := settings{scene: 1, size: .4}
	s, c := newSurface(o, 4)
	plain, control := newSurface(o, 4)
	c.enableSpatial(s)
	control.initSpatial(plain, false)
	d := monitor(s, c)
	c.discover(s, nil, true)
	control.discover(plain, nil, true)
	var reused int
	last := make([]int, s.count)
	next := make([]uint32, s.count)
	for frame := 1; frame <= 40; frame++ {
		old := slices.Clone(s.values)
		c.advance(s, -1)
		control.advance(plain, -1)
		if !slices.Equal(s.values, plain.values) {
			t.Fatal("SIMD or diagnostics changed the spatial result")
		}
		rays, sampled := 0, 0
		for i := range c.gathered {
			p, tile := &c.slots[i], c.spatial.tiles[i]
			n := c.batchSize(i)
			if n == 0 {
				reused++
				if frame <= 8 || frame-last[p.id] >= 4 || old[p.id] != s.values[p.id] || d.tiles[p.id].received != 0 {
					t.Fatal("invalid reuse, stale batch or starved tile")
				}
				continue
			}
			last[p.id] = frame
			if p.age == 1 {
				next[p.id] = 0
			}
			if tile.first != next[p.id] {
				t.Fatal("repeated or skipped a sample")
			}
			next[p.id] += uint32(n)
			sampled++
			rays += n
			fresh := luminance(p.fresh.sum(bounces, false).Subtract(p.fresh[0]))
			if matrix.Abs(fresh-d.tiles[p.id].received) > 2e-6 {
				t.Fatal("invalid sample energy")
			}
			for k := range n {
				start, dir := c.direction(s, p.id, k, n)
				if d.samples[i*c.rays+k].donor != s.patch(s.trace(start, dir, 100))+1 {
					t.Fatal("inspector could not replay a ray")
				}
			}
		}
		if c.traced != rays || sampled != c.sampledTiles() || sampled+c.spatial.reused != c.gathered {
			t.Fatal("sample counts disagree")
		}
	}
	if reused == 0 {
		t.Fatal("no work skipped")
	}
	s.opts.step++
	s.light = s.opts.emitter()
	s.transport.light = s.light
	for range bounces {
		c.advance(s, -1)
		if c.spatial.reused != 0 {
			t.Fatal("stale lighting after lamp move")
		}
	}
	s.light.power, s.transport.light.power = vec{}, vec{}
	c.advance(s, -1)
	if c.traced != 0 || c.sampledTiles() != 0 || d.positive != 0 {
		t.Fatal("work persisted in darkness")
	}
	for _, v := range s.values {
		if v != (layers{}) {
			t.Fatal("stale illumination in darkness")
		}
	}
}

func TestSpatialControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(556, 680)
	if l.cache.spatial == nil || l.cache.adaptive == nil {
		t.Fatal("failed to enable spatial updates")
	}
	click(850, 620)
	if len(l.cache.hits) != cap(l.cache.slots)*8 {
		t.Fatal("wrong request buffer capacity")
	}
	click(840, 680)
	click(489, 80)
	for range 18 {
		l.Poll()
	}
	if !l.study.spatial || l.study.mode != rateMap || l.study.c.spatial.reused == 0 {
		t.Fatal("study did not inherit spatial updates")
	}
	click(782, 80)
	if l.study.spatial || !l.study.adaptive || !l.study.previousConfig.spatial {
		t.Fatal("missing comparison curve")
	}
	click(70, 30)
	click(680, 680)
	if l.cache.spatial != nil || l.cache.adaptive != nil || l.transport.accel.packets != nil {
		t.Fatal("did not restore fixed solver")
	}
}
