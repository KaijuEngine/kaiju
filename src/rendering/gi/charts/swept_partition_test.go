// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestSweptIllConditionedContact(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	// This long, nearly collinear face intersects only the adaptive
	// lift. Its normal fails the prism conditioning test. Preserve the
	// ambiguity rather than sharing either side through the obstacle.
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 2}, {1, 0, 2}, {.5, .75, 2}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{.4, -1, 2 + 2e-6}, {.4, 1, 2 + 2e-6}, {.4, .13, 2 + 6e-6}}, []uint32{0, 1, 2}},
	}
	l, _ := contactFixture(t, parts)
	a, err := BuildSweptPieceAtlas(parts, l)
	if err != nil || a.Regions.Roots[0] != cacheUnknown {
		t.Fatal("ill-conditioned guard lost", err)
	}
}

func TestSweptContact(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	// Raise the vertical wall above the actual receiver. The middle two
	// obstacles cut only one translated plane each, at ~3.8 and 10 µm.
	for _, s := range []struct {
		lo, hi          matrix.Float
		adaptive, fixed bool
	}{{-1, 1, true, true}, {2e-6, 6e-6, true, false}, {5e-6, 1, false, true}, {.001, 1, false, false}} {
		parts := []Placement{
			{[]matrix.Vec3{{0, 0, 2}, {1, 0, 2}, {.5, .75, 2}}, []uint32{0, 1, 2}},
			{[]matrix.Vec3{{.4, .03, 2 + s.lo}, {.4, .23, 2 + s.lo}, {.4, .13, 2 + s.hi}}, []uint32{0, 1, 2}},
		}
		l, _ := contactFixture(t, parts)
		a, err := BuildSweptPieceAtlas(parts, l)
		if err != nil {
			t.Fatal(s, err)
		}
		w := newVisibleSupport(t, parts, l)
		left, right := matrix.Vec3{.38, .13, 2}, matrix.Vec3{.42, .13, 2}
		start := left.Add(matrix.Vec3{0, 0, 32 * matrix.FloatEpsilon})
		if w.tree.IsOccluded(tinybvh.Ray{Origin: start, Direction: right.Subtract(left), Limit: 1}) != s.adaptive ||
			secondaryBlocked(w, 0, right, left) != s.fixed {
			t.Fatal("unexpected fixture", s)
		}
		i, j := a.owner(0, left, nil), a.owner(0, right, nil)
		if i == cacheUnknown || j == cacheUnknown || (i != j) != (s.fixed || s.adaptive) {
			t.Fatal("incorrect separation", s, i, j)
		}
		if s.fixed || s.adaptive {
			if a.owner(0, matrix.Vec3{.4, .13, 2}, nil) != cacheUnknown || a.Regions.Anchors[i][0] >= .4 || a.Regions.Anchors[j][0] <= .4 {
				t.Fatal("unsupported seam inherited the opposite side", s)
			}
		}
	}
}

func TestSweptObliqueContact(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	// A slanted blocker crosses x=.4 on z=0 and x=.40001 at the fixed
	// height. Points between the two chords cannot reuse either side.
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{-.6, -1, -1}, {-.6, 1, -1}, {1.4, 0, 1}}, []uint32{0, 1, 2}},
	}
	l, _ := contactFixture(t, parts)
	a, err := BuildSweptPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	key := func(x matrix.Float) uint32 { return a.owner(0, matrix.Vec3{x, .13, 0}, nil) }
	left, right := key(.39997), key(.40003)
	if left == cacheUnknown || right == cacheUnknown || left == right {
		t.Fatal("lost safe sites", left, right)
	}
	for _, x := range []matrix.Float{.4, .400001, .400005, .40001} {
		if key(x) != cacheUnknown {
			t.Fatal("swept divider leaked", x)
		}
	}
}
