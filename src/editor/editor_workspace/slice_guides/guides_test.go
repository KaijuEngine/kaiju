package slice_guides

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestSourceGuideHitAndMove(t *testing.T) {
	g := Guides{At: matrix.Vec2{15, 22}, Size: matrix.Vec2{60, 30}, Extent: matrix.Vec2{300, 90}, Insets: [4]matrix.Float{5, 12, 7, 15}}
	for i, want := range []matrix.Float{37, 255, 91, 90} {
		at, span := g.Line(i, 2)
		mid := at.Add(span.Scale(.5))
		if mid[1-i%2] != want || g.Hit(mid, 1) != i || g.Move(i, mid) != g.Insets {
			t.Fatalf("side %d at %v", i, mid)
		}
	}
	if g.Hit(matrix.Vec2{-100, 37}, 1) != -1 {
		t.Fatal("outside source")
	}
	if got := g.Move(3, matrix.Vec2{325, 0}); got[3] != 48 {
		t.Fatalf("crossed opposite edge: %v", got)
	}
	if got := g.Move(2, matrix.Vec2{0, 91.7}); got[2] != 7 {
		t.Fatal(got)
	}
}
