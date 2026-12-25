// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"math"
	"slices"
	"testing"
)

func orientPatch(a, b, c patchPoint) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func sampleHull(p patch) patch {
	if len(p) <= 1 {
		return p
	}
	// Occupancy and per-pixel counts still need the original slice, including duplicates.
	p = slices.Clone(p)
	slices.SortFunc(p, func(a, b patchPoint) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	p = slices.Compact(p)
	if len(p) <= 2 {
		return p
	}
	hull := make(patch, 0, len(p)+1)
	for side := range 2 {
		start := len(hull)
		for i := range p {
			if side == 1 {
				i = len(p) - 1 - i
			}
			q := p[i]
			for len(hull) >= start+2 && orientPatch(hull[len(hull)-2], hull[len(hull)-1], q) <= 0 {
				hull = hull[:len(hull)-1]
			}
			hull = append(hull, q)
		}
		hull = hull[:len(hull)-1]
	}
	return hull
}

// A contact separates a convex set only if the actual finite segment
// reaches it and there are samples on both sides. A tangent at a corner
// counts conservatively. Collinear samples need a separate tie check.
func separatesSamples(hull patch, cut Cut) bool {
	a := patchPoint{float64(cut.A[0]), float64(cut.A[1])}
	b := patchPoint{float64(cut.B[0]), float64(cut.B[1])}
	prev := hull[len(hull)-1]
	var left, right bool
	for _, p := range hull {
		if orientPatch(prev, p, a) < 0 && orientPatch(prev, p, b) < 0 {
			return false
		}
		d := orientPatch(a, b, p)
		left = left || d < 0
		right = right || d > 0
		prev = p
	}
	return left && right
}

func TestFiniteContact(t *testing.T) {
	samples := patch{{0, 0}, {1, 0}, {0, .375}, {1, .375}, {.2, .25}, {1, .375}}
	before := slices.Clone(samples)
	h := sampleHull(samples)
	if !slices.Equal(samples, before) {
		t.Fatal("hull construction changed source pixels")
	}
	if len(h) != 4 {
		t.Fatal(h)
	}
	var c Cut
	c.A[0] = .5
	c.B[0] = .5
	c.A[1] = .4
	c.B[1] = 1
	if separatesSamples(h, c) {
		t.Fatal("cut extended across opening")
	}
	c.A[1] = .2
	if !separatesSamples(h, c) {
		t.Fatal("partial cut missed")
	}
	if !separatesSamples(patch{{0, .3}, {1, .3}}, c) {
		t.Fatal("linear support crossed")
	}
}

func finiteDemand(t *testing.T, parts []Placement, l Layout, cuts map[Cell][]Cut) {
	type node struct {
		p     patch
		depth int
	}
	initial := map[Cell]patch{}
	nocturneDemand(t, parts, l, func(h demandHit) { initial[h.Cell] = append(initial[h.Cell], h.Local) })
	budget := 1 << 28
	counts := [6]int{}
	unresolved := [6]int{}
	pages, regions, ties, ops := 0, 0, 0, 0
	for cell, ps := range initial {
		chords := cuts[cell]
		// A tie cannot silently acquire a side from floating point roundoff.
		for _, pt := range ps {
			for _, c := range chords {
				a := patchPoint{float64(c.A[0]), float64(c.A[1])}
				b := patchPoint{float64(c.B[0]), float64(c.B[1])}
				if pt[0] < min(a[0], b[0])-1e-6 || pt[0] > max(a[0], b[0])+1e-6 || pt[1] < min(a[1], b[1])-1e-6 || pt[1] > max(a[1], b[1])+1e-6 {
					continue
				}
				if math.Abs(orientPatch(a, b, pt)) <= 1e-6*math.Hypot(b[0]-a[0], b[1]-a[1]) {
					ties++
					break
				}
			}
		}
		queue := []node{{ps, 0}}
		for len(queue) > 0 {
			item := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			p, level := item.p, item.depth
			if len(chords) == 0 {
				regions++
				continue
			}
			h := sampleHull(p)
			budget -= len(h) * len(chords)
			if budget < 0 {
				t.Fatal("finite comparison work limit")
			}
			planes := 0
			signs := make([]uint8, len(p))
			for _, c := range chords {
				if !separatesSamples(h, c) {
					continue
				}
				planes++
				if planes > 3 {
					break
				}
				a := patchPoint{float64(c.A[0]), float64(c.A[1])}
				b := patchPoint{float64(c.B[0]), float64(c.B[1])}
				for i, q := range p {
					if orientPatch(a, b, q) > 0 {
						signs[i] |= 1 << (planes - 1)
					}
				}
			}
			if planes <= 3 {
				distinct := [8]bool{}
				for _, sig := range signs {
					if !distinct[sig] {
						regions++
						distinct[sig] = true
					}
				}
				ops += len(p) * planes
				continue
			}
			counts[level]++
			unresolved[level] += len(p)
			if level == len(counts)-1 {
				continue
			}
			pages++
			var children [4]patch
			scale := 1 << (level + 1)
			for _, q := range p {
				x := min(scale-1, int(q[0]*float64(scale)))
				y := min(scale-1, int(q[1]*float64(scale)))
				i := x&1 + 2*(y&1)
				children[i] = append(children[i], q)
			}
			for _, child := range children {
				if len(child) > 0 {
					queue = append(queue, node{child, level + 1})
				}
			}
		}
	}
	t.Logf("finite: %d observed cells, %d pages, %d regions, %d ties, %d plane evaluations, unsatisfied cells %v, pixels %v", len(initial), pages, regions, ties, ops, counts, unresolved)
}
