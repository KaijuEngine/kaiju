package gilab

import "testing"

func TestHoldSchedule(t *testing.T) {
	s, c := newSurface(settings{size: .5}, 4)
	c.enableHold(s)
	c.request(0)
	c.slots[0].age = 24
	c.seen[0] = true
	c.adaptive.tiles[0].weight[1] = 192
	c.predictive.tiles[0].stored = 4
	c.spatial.tiles[0].period = 4
	if got := c.hold.bytes(); got != 3*cap(c.slots)+(cap(c.slots)+63)/64 {
		t.Fatalf("hold state used %d bytes for %d slots", got, cap(c.slots))
	}
	// No receiver needs to know which donors are behind the stored links.
	c.lookup, c.spatial.donor = nil, nil
	check := func(frame, count, picked int, want bool) {
		t.Helper()
		c.frame = frame
		if got := c.shouldHold(0, picked, count); got != want {
			t.Fatalf("frame %d: held %t, want %t", frame, got, want)
		}
	}
	check(252, 4, -1, false) // No previous sample.
	check(256, 1, -1, true)  // Timestamp wrapped.
	check(260, 4, -1, false) // Held updates must not postpone the deadline.
	c.adaptive.tiles[0].weight[1] = 191
	check(264, 1, -1, false) // Confidence is checked against the previous four rays.
	c.adaptive.tiles[0].weight[1] = 96
	check(268, 4, -1, true)
	c.spatial.tiles[0].period = 1
	check(269, 1, -1, false) // Edge reclassified.
	check(270, 1, -1, true)
	check(271, 1, -1, false)
	check(272, 1, 0, false)
	c.raw = true
	check(273, 1, -1, false)
	c.raw = false
	c.hold.invalidate()
	check(274, 1, -1, false)
	c.predictive.tiles[0].stored = 0
	check(275, 1, -1, false)
	c.predictive.tiles[0].stored = 1
	c.adaptive.tiles[0].weight[1] = 95
	check(276, 1, -1, false)
	c.seen[0] = false
	check(277, 1, -1, true)
	c.slots[0].age = 23
	check(278, 1, -1, false)
	check(279, 1, -1, false)
}
