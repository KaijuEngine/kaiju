// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import "testing"

// Demand is a lower screen for address and update capacity only. A line
// through a contact endpoint can over-separate points within a single room.
// Conversely, the test has no knowledge of surfaces outside the observed
// projections, coplanar ownership, or a new source becoming important.
func observedFootprints(t *testing.T, parts []Placement, l Layout, cuts map[Cell][]Cut) {
	type signature [8]uint64
	type key struct {
		cell Cell
		sub  int
	}
	type sample struct {
		first    signature
		count    int
		conflict bool
	}
	var bins [5]map[key]sample
	for i := range bins {
		bins[i] = map[key]sample{}
	}
	n, uncertain, over := 0, 0, 0
	type query struct {
		cell Cell
		sig  signature
	}
	seen := map[query]uint8{}
	var totals [2]int
	var cost int
	nocturneDemand(t, parts, l, func(h demandHit) {
		n++
		chords := cuts[h.Cell]
		if len(chords) > 512 {
			over++
			return
		}
		cost += len(chords)
		if cost > 1<<27 {
			t.Fatal("projection work budget")
		}
		var s signature
		near := false
		for j, c := range chords {
			x, y := float64(c.A[0]), float64(c.A[1])
			a, b := float64(c.B[1])-y, x-float64(c.B[0])
			d := a*(h.Local[0]-x) + b*(h.Local[1]-y)
			if d > 0 {
				s[j>>6] |= 1 << (j & 63)
			}
			near = near || d*d < 1e-12*(a*a+b*b)
		}
		if near {
			uncertain++
		}
		view := 0
		if h.View != 0 {
			view = 1
		}
		q := query{h.Cell, s}
		if seen[q]&(1<<view) == 0 {
			totals[view]++
			seen[q] |= 1 << view
		}
		if len(seen) > 131072 {
			t.Fatal("demand overflow")
		}
		for i, m := range bins {
			res := 1 << i
			x := min(res-1, int(h.Local[0]*float64(res)))
			y := min(res-1, int(h.Local[1]*float64(res)))
			k := key{h.Cell, y*res + x}
			v, exist := m[k]
			if !exist {
				v.first = s
			}
			v.conflict = v.conflict || v.first != s
			v.count++
			m[k] = v
			if len(m) > 1<<20 {
				t.Fatal("demand bin capacity")
			}
		}
	})
	t.Logf("observed: %d pixels, %d eye, %d lamp, %d combined domains, %d near-line, %d excess chords", n, totals[0], totals[1], len(seen), uncertain, over)
	if n == 0 || len(seen) == 0 || over != 0 {
		t.Fatal("invalid observed support")
	}
	for i, m := range bins {
		mixed, pixels := 0, 0
		for _, v := range m {
			if v.conflict {
				mixed++
				pixels += v.count
			}
		}
		t.Logf("observed %dx%d: %d occupied, %d mixed, %d affected pixels", 1<<i, 1<<i, len(m), mixed, pixels)
	}
}
