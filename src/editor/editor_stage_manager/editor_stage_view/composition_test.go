package editor_stage_view

import (
	"image"
	"image/color"
	"testing"

	"kaijuengine.com/editor/composition"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
)

func TestCompositionAffineHandles(t *testing.T) {
	s := composeSprite{origin: matrix.Vec2{1, -1}, u: matrix.Vec2{-2, 2}, v: matrix.Vec2{2, 1}, pivot: matrix.Vec2{1, -2}, bounds: composition.Box{Min: matrix.Vec2{-1, -1}, Max: matrix.Vec2{3, 2}}}
	if s.intersects(composition.Box{Min: matrix.Vec2{-1, -1}, Max: matrix.Vec2{-.7, -.7}}) {
		t.Error("AABB false positive")
	}
	if !s.intersects(composition.Box{Min: matrix.Vec2{.4, -1}, Max: matrix.Vec2{1, 0}}) {
		t.Error("missed intersection")
	}
	for i, p := range s.corners() {
		if s.world(s.local(p)).Distance(p) > .0001 {
			t.Fatal("world/local conversion")
		}
		opposite := s.corners()[(i+2)%4]
		end := opposite.Add(p.Subtract(opposite).Scale(1.5))
		scale, offset := s.resize(i, end, false)
		if scale.Distance(matrix.Vec2{1.5, 1.5}) > .001 || s.pivot.Add(offset).Add(opposite.Subtract(s.pivot).Scale(1.5)).Distance(opposite) > .001 {
			t.Fatalf("handle %d changed anchor: %v %v", i, scale, offset)
		}
	}
}
func TestCompositionAlphaAndPivot(t *testing.T) {
	f := visual2d.Frame{Source: matrix.Vec4i{4, 5, 4, 2}, Trim: matrix.Vec2i{2, 4}, Size: matrix.Vec2i{8, 8}}
	mask := image.NewAlpha(image.Rect(0, 0, 16, 16))
	mask.SetAlpha(4, 5, color.Alpha{A: 255})
	for _, tc := range []struct {
		x, y   bool
		point  matrix.Vec2
		opaque bool
	}{
		{false, false, matrix.Vec2{2.5, -4.5}, true},
		{true, false, matrix.Vec2{-5.5, -4.5}, false},
		{true, true, matrix.Vec2{-2.5, 4.5}, true},
	} {
		q, err := f.Quad(matrix.Vec2i{16, 16}, 1, tc.x, tc.y)
		if err != nil {
			t.Fatal(err)
		}
		p := sprite.Part{Quad: q}
		uv, ok := p.Sample(tc.point)
		if !ok || spriteOpaque(mask, uv) != tc.opaque {
			t.Fatal("lost trim, atlas offset or flip", tc, uv)
		}
	}
}
