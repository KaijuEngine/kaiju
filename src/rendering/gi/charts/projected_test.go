// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestClosestSupport(t *testing.T) {
	p := cachePoly{n: 3}
	copy(p.points[:], []cacheUV{{0, 0}, {2, 0}, {0, 2}})
	for _, pair := range [][2]cacheUV{
		{{.5, .25}, {.5, .25}},
		{{2, 2}, {1, 1}},
		{{3, -1}, {2, 0}},
		{{-1, .75}, {0, .75}},
	} {
		x, _, ok := closestSupport(&p, pair[0])
		if !ok || x != pair[1] {
			t.Fatal(pair, x, ok)
		}
	}
	p.points[2] = cacheUV{1, 0}
	if _, _, ok := closestSupport(&p, cacheUV{}); ok {
		t.Fatal("accepted zero-area support")
	}
}

func TestProjectedPieceOwnership(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	// A finite perpendicular blocker ends well before the edge of the
	// large receiver. Include both sides of the tip and its extension.
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 0}, {2, 0, 0}, {0, 2, 0}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{.49, .25, 0}, {.49, .87, 0}, {.49, .4, .6}}, []uint32{0, 1, 2}},
	}
	l, _ := contactFixture(t, parts)
	geo, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildProjectedPieceAtlas(parts, l)
	if err != nil || a.Unrepresented != 0 {
		t.Fatal("projected coverage", err, a.Unrepresented)
	}
	a.MatchRing()
	if a.PreparePrivateFans(parts, l, len(a.Taps)-1) == nil {
		t.Fatal("accepted undersized pool")
	}
	if err := a.PreparePrivateFans(parts, l, 48000); err != nil {
		t.Fatal(err)
	}
	var left, right bool
	for i, q := range a.Queries {
		p, _ := panelPoint(geo[q.Face], q)
		k := a.owner(q.Face, p, nil)
		if k == cacheUnknown {
			t.Fatal("lost certified sample", i, p)
		}
		if i >= len(a.Taps)-a.nFan {
			continue
		}
		r := a.Rects[k]
		x, y := int(a.Taps[i])%a.Width, int(a.Taps[i])/a.Width
		if x < r.X || x >= r.X+r.W || y < r.Y || y >= r.Y+r.H {
			t.Fatal("crossed a cut", i, k, p)
		}
		if q.Face == 0 && p[1] > .25 && p[1] < .87 {
			left = left || p[0] < .49
			right = right || p[0] > .49
		}
	}
	if !left || !right {
		t.Fatal("missing side of blocker")
	}
}
