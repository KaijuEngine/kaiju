// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"io"
	"testing"

	"kaijuengine.com/matrix"
)

func TestFinitePartitionGuard(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	for _, z := range []matrix.Float{-1, 5e-6} {
		parts := []Placement{
			{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, []uint32{0, 1, 2}},
			{[]matrix.Vec3{{.4, .01, z}, {.4, .25, z}, {.4, .13, 1}}, []uint32{0, 1, 2}},
		}
		l, _ := contactFixture(t, parts)
		a, err := BuildFinitePieceAtlas(parts, l)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.WritePrepared(io.Discard); err != nil {
			t.Fatal(err)
		}
		support := newVisibleSupport(t, parts, l)
		left, right := matrix.Vec3{.38, .13, 0}, matrix.Vec3{.42, .13, 0}
		i, j := a.owner(0, left, nil), a.owner(0, right, nil)
		if i == cacheUnknown || j == cacheUnknown || i == j || a.owner(0, matrix.Vec3{.4, .13, 0}, nil) != cacheUnknown ||
			!secondaryBlocked(support, 0, left, right) || secondaryBlocked(support, 0, left, a.Regions.Anchors[i]) || secondaryBlocked(support, 0, right, a.Regions.Anchors[j]) {
			t.Fatal("actual divider lost", z, i, j)
		}
		// Same plane, far outside the finite triangle. The old surface
		// contact rejects this point even though the segment is clear.
		p := matrix.Vec3{.4, .35, 0}
		k := a.owner(0, p, nil)
		if k == cacheUnknown || secondaryBlocked(support, 0, p, a.Regions.Anchors[k]) {
			t.Fatal("finite endpoint unsupported", z, k)
		}
		if z < 0 {
			old, err := BuildExposedPieceAtlas(parts, l)
			if err != nil || old.owner(0, p, nil) != cacheUnknown {
				t.Fatal("changed control", err)
			}
		}
	}
}

func TestFinitePartitionDepth(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, []uint32{0, 1, 2}}}
	// Monotonically ordered dividers can exhaust a linear sequence of
	// negative/positive plane tests even with just nine separate contacts.
	for i := range 24 {
		x := matrix.Float(i+1)/32 + .1
		parts = append(parts, Placement{[]matrix.Vec3{{x, -1, -1}, {x, 1, -1}, {x, 0, 2}}, []uint32{0, 1, 2}})
	}
	l, _ := contactFixture(t, parts)
	a, err := BuildFinitePieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	if a.DepthExhausted != 0 || !a.Regions.validPreparedTree() {
		t.Fatal("invalid depth or layout", a.DepthExhausted)
	}
	seen := map[uint32]bool{}
	for i := range 25 {
		x := (matrix.Float(i)+.5)/32 + .1
		k := a.owner(0, matrix.Vec3{x, .05, 0}, nil)
		if k == cacheUnknown || seen[k] {
			t.Fatal("unsupported or shared strip", i, k)
		}
		seen[k] = true
	}
}
