// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"slices"

	"kaijuengine.com/matrix"
)

// Boundaries returns the oriented perimeter edges of each chart, in input
// face and corner order. Other is ^uint32(0) because there is no opposing
// face in this chart. Include holes and concavities even when no other mesh
// touches them. The input must be the placements used to build layout.
func Boundaries(objects []Placement, layout Layout) ([]Contact, error) {
	// Use the same projected endpoints as the GPU stream, including its
	// roundoff clamp. The layout doesn't retain the original atlas extent.
	corners, err := Addresses(objects, layout, maxPackAxis, maxPackAxis)
	if err != nil {
		return nil, err
	}
	const absent = ^uint32(0)
	// In addition to Addresses, one uint32 per corner of the largest mesh.
	// At most three output edges per face. Sort within each placement so
	// even a high-valence fan requires only O(n log n) comparisons.
	largest := 0
	for _, m := range objects {
		largest = max(largest, len(m.Indices))
	}
	order := make([]uint32, largest)
	remaining, base := len(corners), 0
	for _, m := range objects {
		row := corners[base : base+len(m.Indices)]
		base += len(row)
		// Weld across attribute splits. Edges that merely project to the
		// same line at different depths cannot cancel one another.
		key := func(i uint32) (matrix.Vec3, matrix.Vec3, bool) {
			j := i - i%3 + (i+1)%3
			a, b := m.Positions[m.Indices[i]], m.Positions[m.Indices[j]]
			if slices.Compare(a[:], b[:]) > 0 {
				return b, a, true
			}
			return a, b, false
		}
		compare := func(i, j uint32) int {
			if d := cmp.Compare(row[i].Chart, row[j].Chart); d != 0 {
				return d
			}
			a, b, _ := key(i)
			c, d, _ := key(j)
			if s := slices.Compare(a[:], c[:]); s != 0 {
				return s
			}
			return slices.Compare(b[:], d[:])
		}
		edges := order[:len(row)]
		for i := range edges {
			edges[i] = uint32(i)
		}
		slices.SortFunc(edges, compare)
		for len(edges) > 0 {
			n := 1
			for n < len(edges) && compare(edges[0], edges[n]) == 0 {
				n++
			}
			// A non-manifold group has no unique partner. Keep all uses.
			if n == 2 {
				i, j := edges[0], edges[1]
				_, _, a := key(i)
				_, _, b := key(j)
				if a != b {
					row[i].Chart, row[j].Chart = absent, absent
					remaining -= 2
				}
			}
			edges = edges[n:]
		}
	}
	out := make([]Contact, 0, remaining)
	for i, a := range corners {
		if a.Chart != absent {
			b := corners[i-i%3+(i+1)%3]
			out = append(out, Contact{Chart: a.Chart, Face: uint32(i / 3), Other: absent, A: a.Texel, B: b.Texel})
		}
	}
	return out, nil
}
