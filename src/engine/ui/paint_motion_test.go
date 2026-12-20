package ui

import (
	"testing"
	"weak"

	"kaijuengine.com/matrix"
)

func TestRotatedOverflowHitMatchesClipPlanes(t *testing.T) {
	var man Manager
	clip, child := testLayoutUI(100, 40), testLayoutUI(180, 80)
	for _, u := range []*UI{clip, child} {
		u.man = weak.Make(&man)
		u.ToPanel().EnableCSSPaint()
	}
	clip.ToPanel().AddChild(child)
	clip.ToPanel().SetOverflow(OverflowHidden)
	const c = .7071067811865476
	clip.ToPanel().SetCSSAffine([6]float64{c, c, -c, c, 0, 0}, true)
	m := clip.PaintModel()
	record := child.obliqueAncestorClip()
	if record == nil || record.Count != 2 {
		t.Fatal("missing two rotated clip axes")
	}
	for _, tc := range []struct {
		x, y matrix.Float
		hit  bool
	}{{0, 0, true}, {.49, .49, true}, {.51, .1, false}, {0, .8, false}} {
		p := matrix.Vec2{m[12] + tc.x*m[0] + tc.y*m[4], m[13] + tc.x*m[1] + tc.y*m[5]}
		if got := child.PaintContainsPoint(p); got != tc.hit {
			t.Errorf("local (%g,%g) hit %v", tc.x, tc.y, got)
		}
		inside := true
		for _, axis := range record.Axes {
			inside = inside && matrix.Abs(axis[0]*p[0]+axis[1]*p[1]+axis[2]) <= axis[3]
		}
		if inside != tc.hit {
			t.Fatal("GPU clip differs from hit testing", tc)
		}
	}
	clip.ToPanel().SetCSSAffine([6]float64{1, 0, 0, 1, 20, 0}, true)
	if child.obliqueAncestorClip() != nil {
		t.Fatal("axis-aligned clip used shader planes")
	}
}
