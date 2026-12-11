package ui

import (
	"testing"
	"weak"

	"kaijuengine.com/matrix"
)

func TestCSSPixelSnappingUsesSharedEdges(t *testing.T) {
	// The boxes meet at 25.5 CSS px. Chromium paints that boundary at
	// x=26 on DPR 1 and x=52 on DPR 2.
	a, aw := snapCSSBox(-13, 25.5, 51.5)
	b, bw := snapCSSBox(12.75, 26, 51.5)
	left := (51.5-aw)/2 + a
	right := (51.5+bw)/2 + b
	if left != 0 || left+aw != 26 || right-bw != 26 || right != 52 {
		t.Fatalf("CSS edges [%g,%g], [%g,%g]", left, left+aw, right-bw, right)
	}
}

func TestCSSPositionedDescendantsShareStackingContext(t *testing.T) {
	var man Manager
	panel := func() *UI {
		u := testLayoutUI(10, 10)
		u.man = weak.Make(&man)
		u.ToPanel().EnableCSSPaint()
		return u
	}
	root, guide, plot, bar := panel(), panel(), panel(), panel()
	root.ToPanel().AddChild(guide)
	root.ToPanel().AddChild(plot)
	plot.ToPanel().AddChild(bar)
	guide.layout.SetPositioning(PositioningAbsolute)
	bar.layout.SetPositioning(PositioningRelative)
	entries := root.collectCSSPaint(nil, 0)
	if len(entries) != 3 || entries[0].ui != guide || entries[0].phase != 1 ||
		entries[1].ui != plot || entries[1].phase != 0 || entries[2].ui != bar || entries[2].phase != 1 {
		t.Fatalf("expected guide and nested bar in tree order at the same paint phase, got %v", entries)
	}
	plot.layout.SetPositioning(PositioningRelative)
	plot.ToPanel().SetCSSZIndex(0)
	entries = root.collectCSSPaint(entries[:0], 0)
	if len(entries) != 2 || !entries[1].context {
		t.Fatalf("explicit stacking context should contain its descendants: %v", entries)
	}
}

func TestCSSInlineInkWithOddLeading(t *testing.T) {
	var man Manager
	u := testLayoutUI(55, 17)
	u.man = weak.Make(&man)
	p := u.ToPanel()
	p.EnableCSSPaint()
	p.SetCSSDisplay(CSSDisplayInline)
	p.SetInlineMetrics(17, 4, -3, "baseline", "start")
	model := u.PaintModel()
	// 17px line-height around a 20px font box gives -2px above the
	// baseline and -1px below. Negative leading expands the paint bounds.
	if model[5] != 20 || model[13] != .5 {
		t.Fatalf("inline paint height %g, center %g", model[5], model[13])
	}
}

func TestNESScaleOriginTopLeft(t *testing.T) {
	u := testLayoutUI(16, 16)
	var man Manager
	u.man = weak.Make(&man)
	u.Entity().Transform.SetPosition(matrix.Vec3{18, -28, 0})
	u.ToPanel().SetPaintOrigin(matrix.Vec2{0, 0})
	u.ToPanel().SetPaintScale(matrix.Vec2{2, 2})
	m := matrix.Mat4Identity()
	m.Scale(matrix.Vec3{16, 16, 1})
	m.Translate(matrix.Vec3{18, -28, 0})
	out := u.applyPaintTransform(m)
	if out[0] != 32 || out[5] != 32 || out[12] != 26 || out[13] != -36 {
		t.Fatalf("wrong transformed bounds: scale %v,%v center %v,%v", out[0], out[5], out[12], out[13])
	}
	if u.Layout().PixelSize() != (matrix.Vec2{16, 16}) {
		t.Fatal("paint scale changed flow")
	}
	if again := u.applyPaintTransform(m); again != out {
		t.Fatal("transform compounded")
	}
}
