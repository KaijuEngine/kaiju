package motion

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestGeometryUsesDrawOrderClipAndSampledParent(t *testing.T) {
	c := New(200, 200)
	c.Rect(0, 0, 200, 200).ID("back").Order(-1)
	c.Save().ID("group").At(100, 50).Rotate(90).Scale(2, 1).Clip(0, 0, 20, 30)
	c.Rect(0, 0, 50, 50).ID("box").Glow("#F00", 20)
	c.Restore()
	c.Circle(80, 70, 10).ID("front").Animate(Track{Property: "x", From: 80, To: 160, Duration: 1})
	g, err := c.GeometryAt(nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[matrix.Vec2]string{{80, 70}: "front", {71, 61}: "box", {85, 91}: "back", {201, 70}: ""} {
		if got := g.Hit(p); got != want {
			t.Errorf("hit %v got %q want %q", p, got, want)
		}
	}
	if d, ok := g.ParentDelta("box", matrix.Vec2{3, 4}); !ok || d.Distance(matrix.Vec2{2, -3}) > .001 {
		t.Fatal(d)
	}
	lo, hi, ok := g.Bounds("group")
	if !ok || lo.Distance(matrix.Vec2{70, 50}) > .001 || hi.Distance(matrix.Vec2{100, 90}) > .001 {
		t.Fatalf("bounds %v - %v", lo, hi)
	}
	next, err := c.GeometryAt(nil, .5)
	if err != nil {
		t.Fatal(err)
	}
	if next.Hit(matrix.Vec2{80, 70}) != "box" || g.Hit(matrix.Vec2{80, 70}) != "front" {
		t.Fatal("stale or shared geometry")
	}
	ghost := g.Isolate([]string{"group"}, .4)
	img, err := ghost.Preview(t.Context(), 200, 200)
	if err != nil {
		t.Fatal(err)
	}
	if a := img.RGBAAt(80, 70).A; a == 0 || a == 255 || img.RGBAAt(130, 70).A != 0 {
		t.Fatal("expected translucent isolated group with clipping")
	}
}
