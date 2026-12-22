package gilab

import (
	"math/bits"
	"time"

	"kaijuengine.com/matrix"
)

// Bit k refers to direction k of this update's replay, never a pool slot.
// Each receiver writes both words during gather. No path history is copied.
type correctionMask struct {
	opened, closed uint32
}

type correctionCache struct {
	masks    []correctionMask
	recovery *recoveryCache
}

func (m *correctionMask) mark(k int, blocked bool) {
	if blocked {
		m.closed |= 1 << k
	} else {
		m.opened |= 1 << k
	}
}

func (c *surfaceCache) enableCorrection(s *solution) {
	c.enableVisibility(s)
	start := time.Now()
	v := c.visibilityState()
	v.correction = &correctionCache{masks: make([]correctionMask, len(v.samples))}
	s.buildTime += time.Since(start)
}

func (c *surfaceCache) correctionEnabled() bool {
	v := c.visibilityState()
	return v != nil && v.correction != nil && v.correction.recovery == nil
}

func (c *surfaceCache) correctionChange(id int) (scalar, bool) {
	v := c.visibilityState()
	if v == nil || v.correction == nil || !c.temporal.active || !c.localized.ready || id < 0 || id >= len(c.lookup) {
		return 0, false
	}
	// The pipeline bypasses prediction for shifts of one width or more.
	// The stored response is shift / (1 + shift).
	if c.temporal.response >= .5 {
		return 0, false
	}
	i := c.lookup[id] - 1
	if i < 0 || i >= c.gathered || c.slots[i].id != id || !v.samples[i].replayed || c.slots[i].age <= bounces+1 {
		return 0, false
	}
	n := c.predictive.tiles[i].reused
	if n == 0 {
		return 0, false
	}
	m := v.correction.masks[i]
	return scalar(bits.OnesCount32(m.opened)-bits.OnesCount32(m.closed)) / scalar(n), true
}

func (a *correctionCache) filter(f, next fluxPair, late scalar, tr *temporalCache) regionFilter {
	one := visibilityRatio(f, 0, .001)
	// Leave part of the moving-edge response to the local RGB correction.
	drift := visibilityRatio(next, .65*late, .00035)
	first := drift + .75*(one-drift)
	mix := .8 * tr.mix
	// Refresh quiet regions slowly, shortening history on measured changes.
	alpha := min(1, .55+.5*matrix.Abs(first)) / (1 + tr.first)
	higher := min(1, .44+.5*matrix.Abs(drift)) / (1 + tr.higher)
	return makeRegionFilter(alpha, mix, .38, first, higher, 1+.75*drift, drift)
}

func (a *correctionCache) publish(c *surfaceCache, s *solution, i int, p *surfacePatch, t *adaptiveTile, tile *predictiveTile, change vec) {
	l := c.localized
	r := &l.guided.filters[l.region[p.id]]
	prev := &s.values[p.id]
	paired := tile.reused == t.rays && tile.reused > 0
	if paired {
		prior := luminance(prev[1]) + .002
		// Suppress outliers relative to the local signal with a single RGB gain.
		change.ScaleAssign(prior / (prior + .075*matrix.Abs(luminance(change))))
	}
	r.publishFirst(c.temporal, p, t, prev, change, paired)
	correctionBlend(&p.history, prev, &p.fresh, r.old, r.resolved, r.fresh)
	if paired {
		m := a.masks[i]
		if m.opened|m.closed != 0 {
			// r.fresh includes the regional gain. Undo only the refresh fraction.
			a.correct(s, c.spatial.donor, p, tile, m, 1-1/r.weight)
		}
	}
}

// Read the immutable previous resolved field. Requests may append to the
// slot pool concurrently, so no slot lookup is allowed during publication.
// Only the retained fraction needs repair. Fresh rays already saw the screen.
func (a *correctionCache) correct(s *solution, donors []int32, p *surfacePatch, tile *predictiveTile, m correctionMask, retained scalar) {
	var delta layers
	for changed := m.opened | m.closed; changed != 0; changed &= changed - 1 {
		k := bits.TrailingZeros32(changed)
		id := int(tile.links[(tile.replay+uint32(k))%transportWindow]) - 1
		src := &s.values[donors[id]]
		sign := scalar(1)
		if m.closed&(1<<k) != 0 {
			sign = -1
		}
		for b := 2; b <= bounces; b++ {
			for j := range 3 {
				delta[b][j] += sign * src[b-1][j]
			}
		}
	}
	rho := s.faces[s.origins[p.id].face].rho.Scale(.25 * retained / scalar(tile.reused))
	for b := 2; b <= bounces; b++ {
		for j := range 3 {
			p.history[b][j] = max(0, p.history[b][j]+delta[b][j]*rho[j])
		}
	}
}
