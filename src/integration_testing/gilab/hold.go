package gilab

import "time"

// The steady-state control reuses the last published light without
// fetching donors or storing per-bounce corrections. Track only the most
// recent fresh batch. A zero count means that we need a new measurement.
type holdTile struct {
	last, count uint8
	skipped     bool
}

type holdCache struct {
	speedResponse bool // Equal-budget control without subscriptions or ranking
	blocks        []uint8
	tiles         []holdTile
	held          int
}

func (c *surfaceCache) enableHold(s *solution) {
	c.enablePipeline(s)
	start := time.Now()
	c.hold = &holdCache{tiles: make([]holdTile, cap(c.slots)), blocks: make([]uint8, len(c.pipeline.blocks))}
	s.buildTime += time.Since(start)
}

func (h *holdCache) bytes() int { return storage(h.tiles) + storage(h.blocks) }

func (h *holdCache) invalidate() { clear(h.tiles) }

// Called on scheduled refreshes outside the relighting window. Match
// Experiment 10's age, link count, confidence and maximum interval tests.
// We deliberately omit its per-link donor residency check. If a donor
// retired, the next fresh batch will rediscover it.
func (c *surfaceCache) shouldHold(i, picked, count int) bool {
	p := &c.slots[i]
	h := &c.hold.tiles[i]
	interval := uint8(8)
	if c.spatial.tiles[i].period == 1 {
		interval = 2
	}
	// Scheduled checks are at most four updates apart. Unsigned
	// subtraction preserves the short interval across frame wrap.
	now := uint8(c.frame)
	if h.count > 0 && h.count <= c.predictive.tiles[i].stored &&
		p.age >= 24 && p.id != picked && !c.raw && now-h.last < interval &&
		(!c.seen[p.id] || c.adaptive.tiles[i].weight[1] >= max(96, 48*scalar(h.count))) {
		return true
	}
	h.last, h.count = now, uint8(count)
	return false
}
