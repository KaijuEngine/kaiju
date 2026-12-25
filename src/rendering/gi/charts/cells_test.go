// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"kaijuengine.com/matrix"
	"testing"
)

func checkSavedCells(t *testing.T, l Layout, parts []Placement) {
	t.Helper()
	r, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	edges, err := Boundaries(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	physical, err := Footprints(l, r.Segments)
	if err != nil {
		t.Fatal(err)
	}
	all, err := Footprints(l, r.Segments, edges)
	if err != nil {
		t.Fatal(err)
	}
	for name, m := range map[string]map[Cell][]Cut{"physical": physical, "combined": all} {
		count, maxPieces, both := 0, 0, 0
		for _, cuts := range m {
			maxPieces = max(maxPieces, len(cuts))
			b, ok := Separate(cuts)
			if ok {
				count++
				var mask int
				for _, corner := range []matrix.Vec2{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					if side, valid := b.Side(corner); valid {
						mask |= 1 << side
					}
				}
				if mask == 3 {
					both++
				}
			}
		}
		t.Logf("%s: %d touched, %d complete parallel splits (%d with taps either side), %d unresolved, max %d pieces", name, len(m), count, both, len(m)-count, maxPieces)
	}
}

func TestCellCases(t *testing.T) {
	diagonal := Cut{matrix.Vec2{0, 0}, matrix.Vec2{1, 1}}
	b, ok := Separate([]Cut{diagonal})
	if !ok {
		t.Fatal("diagonal")
	}
	if _, valid := b.Side(matrix.Vec2{.5, .5}); valid {
		t.Fatal("tie")
	}
	if _, valid := Separate([]Cut{diagonal, {matrix.Vec2{0, 1}, matrix.Vec2{1, 0}}}); valid {
		t.Fatal("corner")
	}
	if _, valid := Separate([]Cut{{matrix.Vec2{0, .5}, matrix.Vec2{.5, .5}}}); valid {
		t.Fatal("end")
	}
	if _, valid := Separate([]Cut{{matrix.Vec2{0, .5}, matrix.Vec2{.49999, .5}}, {matrix.Vec2{.5, .5}, matrix.Vec2{1, .5}}}); valid {
		t.Fatal("gap")
	}
}
