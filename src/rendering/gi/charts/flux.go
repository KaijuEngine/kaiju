// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import "math"

// A step in radiance anywhere inside an interval (for instance a moving
// shadow) exposes the difference between actual projected mass on that side
// and its fraction of the interval. Split where that difference is largest.
// Restrict every split to one already visible run. No regrouping across
// faces or holes, extrapolation, world-state input or signed coefficients.
const maxFluxCuts = 24
const fluxCutThreshold = 1.0 / 8192

type fluxCut struct {
	error       float64
	left, right uint32
}

// Reused per worker. A 1024-word row includes any added children.
type fluxScratch [1024]fluxCut

func fluxCandidate(w []float64, word uint32) fluxCut {
	start, count := int(word&16383), int((word>>14)&63)+1
	if count < 2 {
		return fluxCut{}
	}
	members := w[start : start+count]
	total := 0.
	for _, v := range members {
		total += v
	}
	mean := total / float64(count)
	var best fluxCut
	sum := 0.
	for i, v := range members[:count-1] {
		sum += v
		n := i + 1
		err := math.Abs(sum - float64(n)*mean)
		if err <= max(best.error, fluxCutThreshold) {
			continue
		}
		// Re-sum the final suffix below. Prefix subtraction close to a
		// unit mass could otherwise round a tiny child to zero.
		best = fluxCut{error: err, left: intervalWord(start, n, sum)}
	}
	if best.error > 0 {
		n := int((best.left>>14)&63) + 1
		sum = 0
		for _, v := range members[n:] {
			sum += v
		}
		best.right = intervalWord(start+n, count-n, sum)
		if best.left == 0 || best.right == 0 {
			return fluxCut{}
		}
	}
	return best
}

func (cuts *fluxScratch) refine(w []float64, dst []uint32) {
	n := 0
	for n < len(dst) && dst[n] != 0 {
		cuts[n] = fluxCandidate(w, dst[n])
		n++
	}
	for range min(maxFluxCuts, len(dst)-n) {
		best := -1
		gain := fluxCutThreshold
		for i := range n {
			if cuts[i].error > gain {
				best, gain = i, cuts[i].error
			}
		}
		if best < 0 {
			break
		}
		c := cuts[best]
		copy(dst[best+2:n+1], dst[best+1:n])
		copy(cuts[best+2:n+1], cuts[best+1:n])
		dst[best], dst[best+1] = c.left, c.right
		cuts[best], cuts[best+1] = fluxCandidate(w, c.left), fluxCandidate(w, c.right)
		n++
	}
}
