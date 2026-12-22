package gilab

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestTemporalBlend(t *testing.T) {
	r := rng(631)
	for j := range 128 {
		var dst, prev, fresh layers
		for b := range dst {
			for k := range 3 {
				dst[b][k], prev[b][k], fresh[b][k] = r.next(), r.next(), r.next()
			}
		}
		mix, alpha := r.next(), r.next()
		if j < 4 {
			mix, alpha = scalar(j%2), scalar(j/2)
		}
		want := dst
		blendHigherGo(&want, &prev, &fresh, mix, alpha)
		blendHigher(&dst, &prev, &fresh, mix, alpha)
		if dst != want {
			t.Fatalf("temporal blend mismatch on trial %d", j)
		}
	}
}

func TestTemporalPairedDonors(t *testing.T) {
	s, c := newSurface(settings{size: .5}, 4)
	c.enableTemporal(s)
	c.request(0)
	c.request(1)
	c.temporal.active = true
	c.spatial.donor[1] = 1
	p := &c.slots[1]
	p.history[0] = vec{2, 3, 1}
	p.fresh[0] = vec{4, 1, 1}
	q := &c.predictive.tiles[0]
	// Two identical links and two escapes. Verify both signs, reflectance
	// and normalization by the full batch. Never read the next ring entry.
	q.reused = 4
	q.replay = 31
	q.links[31], q.links[0], q.links[3] = 2, 2, 2
	c.replayBatch(s, 0, q, nil, vec{.25, .5, 1}, .25)
	if got := c.temporal.change[0]; got != (vec{.25, -.5, 0}) {
		t.Fatalf("wrong paired difference %v", got)
	}
	p.fresh[0] = p.history[0]
	c.replayBatch(s, 0, q, nil, vec{.25, .5, 1}, .25)
	if c.temporal.change[0] != (vec{}) {
		t.Fatal("constant illumination must clear the previous correction")
	}
}

func TestTemporalPrediction(t *testing.T) {
	var a temporalCache
	a.configure(.33)
	if a.mix != 1 || a.first <= a.higher || a.higher < 0 {
		t.Fatal("invalid fast history weights")
	}
	var p surfacePatch
	p.age = 50
	var tile adaptiveTile
	tile.rays = 4
	var prior layers
	for b := 1; b <= bounces; b++ {
		prior[b] = vec{1, 1, 1}
		p.fresh[b] = vec{1, 1, 1}
	}
	p.fresh[0] = vec{2, 1, 0}
	a.publish(&p, &tile, &prior, vec{.4, -.4, -20})
	if p.history[0] != p.fresh[0] || p.history[1][0] <= 1 || p.history[1][1] >= 1 || p.history[1][2] < 0 {
		t.Fatalf("prediction did not track the light %v", p.history)
	}
	for b := 2; b <= bounces; b++ {
		if p.history[b] != prior[b] {
			t.Fatal("injected the first-bounce change into a later bounce")
		}
	}
	if tile.weight[2] >= tile.weight[1] {
		t.Fatal("higher bounces must respond sooner")
	}
	a.configure(.01)
	if a.first < 5 || a.higher < 5 || a.mix >= .1 {
		t.Fatal("slow motion should favor history")
	}
}

func TestTemporalMotion(t *testing.T) {
	o, cam := (studyConfig{scene: 2}).pose(0)
	o.size = .4
	s, c := newSurface(o, 4)
	b, base := newSurface(o, 4)
	s.camera, b.camera = cam, cam
	c.enableTemporal(s)
	base.enableHold(b)
	if cacheBytes(s, c)-cacheBytes(b, base) != storage(c.temporal.change) {
		t.Fatal("missing prediction scratch storage")
	}
	hits := motionHits(s.world)
	c.discover(s, hits, false)
	base.discover(b, hits, false)
	for range 48 {
		c.advance(s, -1)
		base.advance(b, -1)
	}
	checkPipelineState(t, base, c)
	different := false
	for j := range 40 {
		step := 17 + j%4
		advanceMotion(s, c, o, step)
		advanceMotion(b, base, o, step)
		if !c.temporal.active || c.traced != base.traced || c.predictive.predicted != base.predictive.predicted || c.directEvaluations() != base.directEvaluations() || len(c.slots) != len(base.slots) {
			t.Fatalf("transport work changed on moving frame %d", j)
		}
		for i := range c.slots {
			p, q := &c.slots[i], &base.slots[i]
			if p.id != q.id || p.history[0] != q.history[0] || c.predictive.tiles[i] != base.predictive.tiles[i] {
				t.Fatalf("direction or direct lighting changed on tile %d", i)
			}
			different = different || p.history[1] != q.history[1]
			for _, layer := range p.history {
				for _, v := range layer {
					if v < 0 || matrix.IsNaN(v) || matrix.IsInf(v, 0) {
						t.Fatalf("invalid radiance %v", v)
					}
				}
			}
		}
	}
	if !different {
		t.Fatal("prediction did not affect lighting")
	}
	for _, step := range []int{20, 0} {
		advanceMotion(s, c, o, step)
		if c.temporal.active {
			t.Fatal("stop or jump retained prediction")
		}
	}
	c.raw = true
	advanceMotion(s, c, o, 1)
	if c.temporal.active {
		t.Fatal("raw used prediction")
	}
	c.raw = false
	advanceMotion(s, c, o, 2)
	if !c.temporal.active {
		t.Fatal("motion did not resume")
	}
	c.discover(s, hits, false)
	if c.temporal.active {
		t.Fatal("discovery retained prediction")
	}
	s.light.power = vec{}
	s.transport.light = s.light
	c.advance(s, -1)
	if c.temporal.active || c.traced != 0 {
		t.Fatal("power loss retained transport")
	}
	for _, p := range c.slots {
		if p.history != (layers{}) {
			t.Fatal("lamp off retained radiance")
		}
	}
}
