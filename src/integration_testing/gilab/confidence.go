package gilab

import (
	"time"

	"kaijuengine.com/matrix"
)

func (c *surfaceCache) enableConfidence(s *solution) {
	c.enableTemporal(s)
	start := time.Now()
	c.temporal.confidence = make([]scalar, cap(c.slots))
	c.temporal.flux = make([]fluxPair, len(c.pipeline.blocks))
	s.buildTime += time.Since(start)
}

// The direct prepass has finished but the old field is still intact.
// A moving blocker can remove a large part of the light reaching a room.
// Use the change across the resident pool as a common signal when a
// receiver has too few reliable directions. This is a single-light proxy,
// not a measurement of total radiant flux.
type fluxPair struct{ old, now scalar }

func (a *temporalCache) observeBlock(slots []surfacePatch, block int) {
	var f fluxPair
	for i := range slots {
		f.old += luminance(slots[i].history[0])
		f.now += luminance(slots[i].fresh[0])
	}
	a.flux[block] = f
}

// Combine block totals in fixed order, independent of worker count.
// Normalizing by the brighter field and a dark floor bounds the response
// on both disappearance and reappearance. Use this correction only when
// visibility is changing. A moving beam alone can cross differently
// colored surfaces without changing the source's overall visibility.
func (a *temporalCache) reduce(count int, movingBlocker bool) {
	a.drift = 0
	if movingBlocker {
		var old, now scalar
		for _, f := range a.flux[:(count+63)/64] {
			old += f.old
			now += f.now
		}
		a.drift = (now - old) / (max(old, now) + scalar(count)*.0005)
	}
}

// Two independent tests of a signed luminance change. Opposing signs
// lower agreement. A single dominant sample gets less support than two
// comparable changes. Small denominators suppress noise near black.
type confidenceEvidence struct{ sum, sq, absolute scalar }

func (e *confidenceEvidence) add(y scalar) {
	e.sum += y
	e.sq += y * y
	e.absolute += matrix.Abs(y)
}

func (e confidenceEvidence) weight() scalar {
	agreement := matrix.Abs(e.sum) / (.001 + e.absolute)
	support := min(1, e.sum*e.sum/(.000001+2*e.sq))
	return (agreement + support) * .5
}

func (a *temporalCache) reconstruct(i int, p *surfacePatch, t *adaptiveTile, prev *layers, change vec, paired bool, drift scalar) {
	// Downweight surprises large relative to the previous resolved bounce.
	// Temporal halves the incoming correction in publish. Restore up to
	// the entire correction for a coherent batch, preserving its RGB hue.
	conf := scalar(0)
	if paired {
		prior := luminance(prev[1]) + .002
		conf = (.25 + .75*a.confidence[i]) * prior / (prior + .2*matrix.Abs(luminance(change)))
	}
	a.confidence[i] = conf
	change.ScaleAssign(2 * conf)
	if drift == 0 {
		a.publish(p, t, prev, change)
		return
	}
	// As confidence falls, let the shared signal move the first-bounce
	// prior. Later bounces also read one-frame-old donors. Correct that
	// delay after blending, without changing the sampled direct field.
	var predicted layers
	predicted[1] = prev[1].Scale(1 + drift*(1-conf))
	history := min(2, max(.05, 1+1.5*drift))
	for n := 2; n <= bounces; n++ {
		predicted[n] = prev[n].Scale(history)
	}
	a.publish(p, t, &predicted, change)
	for n := 2; n <= bounces; n++ {
		p.history[n].ScaleAssign(1 + .75*drift)
	}
}
