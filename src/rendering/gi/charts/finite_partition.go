// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import "errors"

type finiteContact struct {
	prism cachePrism
	hull  cachePoly
	cuts  uint8
}

// Partition by actual padded prism facets. In particular, a point within
// the contact band but beyond the finite triangle's edge can be supported
// if the entire piece lies outside the corresponding side plane.
func (b *cacheBuilder) finiteSplit(p *cachePoly, obstacles []cachePrism, depth int) (uint32, error) {
	if p.n < 3 {
		return cacheUnknown, nil
	}
	if len(obstacles) == 0 {
		return b.split(p, nil, 0, depth)
	}
	var local [8]finiteContact
	active := local[:0]
	for _, prism := range obstacles {
		h := *p
		var cuts uint8
		for k, l := range prism {
			b.work -= p.n + h.n
			if b.work < 0 {
				return 0, errors.New("charts: finite prism clipping budget")
			}
			for _, v := range p.points[:p.n] {
				if l.value(v) > 0 {
					cuts |= 1 << k
					break
				}
			}
			h = h.clip(l, true)
			if h.n < 3 {
				break
			}
		}
		if h.n < 3 {
			continue
		}
		if cuts == 0 {
			return cacheUnknown, nil
		} // entirely in this prism
		active = append(active, finiteContact{prism, h, cuts})
	}
	if len(active) == 0 {
		return b.split(p, nil, 0, depth)
	}
	if depth == cacheMaxDepth {
		b.pieces.depthExhausted++
		return cacheUnknown, nil
	}
	// The fixed 16-step reader penalizes a chain of cuts at one edge.
	// Prefer cuts that divide the active contacts evenly without slicing
	// other footprints. Sampling affects only order, never acceptance.
	best, which, plane := int(^uint(0)>>1), 0, 0
	for i := 0; i < len(active); i += (len(active) + 7) / 8 {
		for k, l := range active[i].prism {
			if active[i].cuts&(1<<k) == 0 {
				continue
			}
			left, right := 1, 0
			for j := range active {
				if i == j {
					continue
				}
				h := &active[j].hull
				b.work -= h.n
				if b.work < 0 {
					return 0, errors.New("charts: finite prism ordering budget")
				}
				in, out := false, false
				for _, v := range h.points[:h.n] {
					d := l.value(v)
					in, out = in || d <= 0, out || d > 0
				}
				if in {
					left++
				}
				if out {
					right++
				}
			}
			score := 4*max(left, right) + (left + right - len(active))
			if score < best {
				best, which, plane = score, i, k
			}
		}
	}
	chosen := active[which].prism
	l := chosen[plane]
	in, out := p.clip(l, true), p.clip(l, false)
	// Only the negative half still needs the selected prism. That half
	// satisfies the selected plane by construction, so disable just that
	// plane to prevent a roundoff-induced repeat cut.
	var scratch [8]cachePrism
	next := scratch[:0]
	chosen[plane] = cacheLine{0, 0, -1}
	next = append(next, chosen)
	for i := range active {
		if i != which {
			next = append(next, active[i].prism)
		}
	}
	left, err := b.finiteSplit(&in, next, depth+1)
	if err != nil {
		return 0, err
	}
	right, err := b.finiteSplit(&out, next[1:], depth+1)
	if err != nil {
		return 0, err
	}
	return b.branch(l, left, right)
}
