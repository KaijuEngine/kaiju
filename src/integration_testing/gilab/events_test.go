package gilab

import (
	"slices"
	"testing"
)

// Three patches in a chain. A duplicate link must not double the work,
// and the second hop can only see light published after the first.
func TestEventsPropagation(t *testing.T) {
	s, c := newSurface(settings{size: .5}, 4)
	c.enableEvents(s)
	for i := range 3 {
		c.request(i)
		s.covered[i] = false
		c.spatial.donor[i] = int32(i)
	}
	c.predictive.tiles[1].remember(0)
	c.predictive.tiles[1].remember(0)
	c.predictive.tiles[2].remember(1)
	c.adaptive.previous = s.light
	c.adaptive.moving = true
	e := c.events
	step := func() {
		t.Helper()
		e.begin(c, s, 3)
		for i := range c.slots {
			e.detect(i, &c.slots[i])
		}
		e.dispatch()
	}
	c.slots[0].fresh[0] = vec{1, 0, 0}
	step()
	if e.sent != 1 || e.woken != 2 || !e.awake(0) || !e.awake(1) || e.awake(2) {
		t.Fatal("duplicate or nonlocal notification")
	}
	c.slots[0].history[0] = c.slots[0].fresh[0]
	c.slots[1].history[1] = vec{0, .001, 0}
	step()
	if e.sent != 0 || e.woken != 0 {
		t.Fatal("subthreshold update was sent")
	}
	c.slots[1].history[1][1] += .002
	step()
	if e.sent != 1 || e.woken != 1 || !e.awake(2) {
		t.Fatal("accumulated change did not reach the dependent patch")
	}
	step()
	if e.sent != 0 || e.woken != 0 {
		t.Fatal("sent the same change twice")
	}
	c.slots[1].history[1] = vec{}
	step()
	if !e.awake(2) {
		t.Fatal("ignored loss of light")
	}
	c.slots[0].fresh[0] = vec{}
	step()
	if !e.awake(1) {
		t.Fatal("ignored darkened source")
	}
	// A remapped donor must stop sending on the obsolete edge.
	c.spatial.donor[0] = 2
	c.evicted = 1
	step()
	if e.awake(1) {
		t.Fatal("retained stale subscription")
	}
	c.adaptive.moving = false
	step()
	if e.active || e.awake(0) || e.woken != 0 {
		t.Fatal("stale queue after motion stopped")
	}
}

func TestEventsMotion(t *testing.T) {
	o, cam := (studyConfig{scene: 2}).pose(0)
	o.size = .4
	s, c := newSurface(o, 4)
	b, h := newSurface(o, 4)
	s.camera, b.camera = cam, cam
	c.enableEvents(s)
	h.enableHold(b)
	if cacheBytes(s, c)-cacheBytes(b, h) != c.events.bytes() {
		t.Fatal("event storage not reported")
	}
	hits := motionHits(s.world)
	c.discover(s, hits, false)
	h.discover(b, hits, false)
	monitor(s, c)
	for range 128 {
		c.advance(s, -1)
		h.advance(b, -1)
		if c.events.active || c.traced != h.traced || c.hold.held != h.hold.held || !slices.Equal(b.values, s.values) {
			t.Fatalf("stationary control diverged at %d", c.frame)
		}
	}
	var held, woken int
	previous := make([]bool, s.count)
	for k := range 70 {
		advanceMotion(s, c, o, 16+k%8)
		e := c.events
		if !e.active {
			clear(previous)
			continue
		}
		held += c.hold.held
		woken += e.woken
		var awake, skipped int
		for i := range c.gathered {
			id := c.slots[i].id
			if e.awake(i) {
				awake++
				if c.batchSize(i) == 0 {
					t.Fatal("ignored notification")
				}
			}
			skip := c.hold.tiles[i].skipped
			if skip {
				skipped++
				if previous[id] {
					t.Fatal("missed watchdog refresh")
				}
				if s.values[id][0] != c.slots[i].fresh[0] {
					t.Fatal("stale direct light")
				}
			}
			previous[id] = skip
		}
		if awake != e.woken || skipped != c.hold.held || c.directEvaluations() != c.diagnostics.directSamples {
			t.Fatalf("inconsistent event or direct counts at frame %d", c.frame)
		}
	}
	if held == 0 || woken == 0 {
		t.Fatal("missing savings or notifications")
	}
	s.camera = preset(1)
	c.discover(s, motionHits(s.world), false)
	if c.events.active {
		t.Fatal("subscriptions survived camera discovery")
	}
	advanceMotion(s, c, o, 0)
	if c.events.active || c.hold.held != 0 {
		t.Fatal("large jump used old lighting")
	}
	s.light.power = vec{}
	s.transport.light = s.light
	c.advance(s, -1)
	for _, v := range s.values {
		if v != (layers{}) {
			t.Fatal("energy after lamp off")
		}
	}
}
