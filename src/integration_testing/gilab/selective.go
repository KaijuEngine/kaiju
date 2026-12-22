package gilab

import "kaijuengine.com/matrix"

// The zero value preserves the original policy of each experiment.
type boundsMode string

const (
	boundsAuto boundsMode = ""
	boundsOff  boundsMode = "off"
	boundsOn   boundsMode = "on"
)

func (c *surfaceCache) enableSelective(s *solution) {
	c.enablePredictive(s)
	c.predictive.selective = true
}

// Give the spatial control the same opportunity to clip during a lamp
// change as Experiment 6. Never change training or the reference tracer.
func (c *surfaceCache) prepareRelighting(s *solution, count int) {
	c.clamp = false
	if a := c.predictive; a != nil {
		a.prepare(s, c, count)
	} else if c.bounds == boundsOn && count > 0 && c.adaptive != nil {
		if c.frame > 1 && s.light != c.adaptive.previous {
			c.boundUntil = c.frame + bounces - 1
		}
		c.clamp = c.frame <= c.boundUntil
	}
}

// Rotate entire consecutive batches. Replenish at least once per circuit,
// staggering the cost across patches. Follow the same sequence when a
// receiver switches back to fresh sampling.
func (c *surfaceCache) selectBatch(index int, t *predictiveTile, count int) {
	if int(t.stored) < count {
		return
	}
	period := int(t.stored) / count
	phase := (c.frame + c.slots[index].id) % (period + 1)
	if phase == period || c.needsFresh(index) {
		t.fallback = true
		return
	}
	t.reused = count
	t.replay = t.next - uint32((period-phase)*count)
}

// Decide before inspecting any candidate direction. Rejecting paths based
// on the light they carry would bias the set of directions in the batch.
// A large change in the receiver's own direct light suggests a moving
// shadow or beam edge. Use exact hits there and on newly observed tiles.
func (c *surfaceCache) needsFresh(index int) bool {
	p := &c.slots[index]
	if p.age < 2 {
		return true
	}
	if !c.seen[p.id] {
		return false
	}
	a, b := luminance(p.fresh[0]), luminance(p.history[0])
	return matrix.Abs(a-b) > .004+.5*max(a, b)
}
