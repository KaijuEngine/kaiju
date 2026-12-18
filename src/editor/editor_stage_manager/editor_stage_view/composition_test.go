package editor_stage_view

import (
	"image"
	"image/color"
	"testing"

	"kaijuengine.com/editor/composition"
	"kaijuengine.com/engine/systems/visual2d"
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
	f := spritePixels{frame: visual2d.Frame{Source: matrix.Vec4i{4, 5, 4, 2}, Trim: matrix.Vec2i{2, 4}}, opacity: 1}
	mask := image.NewAlpha(image.Rect(0, 0, 16, 16))
	mask.SetAlpha(4, 5, color.Alpha{A: 255})
	p := matrix.Vec2{.125, .75}
	if !f.opaque(mask, p) || f.logical(p) != (matrix.Vec2{2.5, 4.5}) {
		t.Fatal("lost atlas offset or trim")
	}
	f.flipX = true
	if f.opaque(mask, p) {
		t.Fatal("ignored X flip")
	}
	f.flipY = true
	if !f.opaque(mask, matrix.Vec2{.875, .25}) {
		t.Fatal("ignored Y flip")
	}
	f.opacity = 0
	if f.opaque(mask, matrix.Vec2{.875, .25}) {
		t.Fatal("ignored opacity")
	}
}
