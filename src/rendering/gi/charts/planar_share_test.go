// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestPlanarSweptClearance(t *testing.T) {
	floor := contactFace{p: [3]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}}
	hull := []contactPoint{{0, .25, 0}, {.5, .25, 0}, {.25, .5, 0}}
	rim := contactFace{p: [3]matrix.Vec3{{0, 0, 0}, {0, .75, 0}, {0, .25, -.5}}}
	check := func(label string, g contactFace, clear bool) {
		t.Helper()
		if planarSeparated([]contactFace{floor, g}, 0, 0, hull, true) != clear {
			t.Fatal(label)
		}
	}
	check("outer rim", rim, true)
	rim.p[2][2] = 1e-7
	check("divider", rim, false)
	for i := range rim.p {
		rim.p[i][0] = .25
	}
	rim.p[2][2] = -.5
	check("interior touch", rim, false)
	rim.p[0][2], rim.p[1][2], rim.p[2][2] = 8e-6, 8e-6, .1
	check("displaced divider", rim, false)
	for i := range rim.p {
		rim.p[i][1] += 1
	}
	check("beyond finite edge", rim, true)
}

func TestPlanarCommonEdge(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}}, []uint32{0, 1, 2, 0, 2, 3}}}
	l, _ := contactFixture(t, parts)
	a, err := BuildSeparatedPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	for row, alias := range a.shared {
		if alias == 0 || int(alias) == row+1 {
			continue
		}
		if a.shared[alias-1] != alias {
			t.Fatal("transitive alias", row, alias)
		}
		lhs, err := a.packetSamples(geo, row)
		if err != nil {
			t.Fatal(err)
		}
		rhs, err := a.packetSamples(geo, int(alias-1))
		if err != nil || lhs != rhs {
			t.Fatal("shared edge has different samples", err)
		}
		count++
	}
	// Five on-edge knots and both off-diagonals in the four straddling cells.
	if count != 13 {
		t.Fatal("shared knot count", count)
	}
}
