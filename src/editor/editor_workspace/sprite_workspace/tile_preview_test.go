package sprite_workspace

import (
	"image"
	"image/color"
	"testing"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func TestTileThumbnailOrientation(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 9, 8))
	rect := image.Rect(2, 3, 5, 5)
	for y := range 2 {
		for x := range 3 {
			src.SetNRGBA(x+2, y+3, color.NRGBA{uint8(y*3 + x + 1), 0, 0, 255})
		}
	}
	tile := v.Tile{Pivot: matrix.Vec2{1.5, 1}}
	for turns := range 4 {
		for flips := range 4 {
			view := tileImage{src, rect, turns, flips&1 != 0, flips&2 != 0}
			half := matrix.Vec2{matrix.Float(view.Bounds().Dx()) / 2, matrix.Float(view.Bounds().Dy()) / 2}
			for y := range 2 {
				for x := range 3 {
					p := tile.Point(matrix.Vec2{matrix.Float(x) + .5, matrix.Float(y) + .5}, turns, view.flipX, view.flipY).Add(half)
					if got := view.At(int(p[0]), int(p[1])); got != src.At(x+2, y+3) {
						t.Errorf("turns %d flips %d pixel %d,%d: %v", turns, flips, x, y, got)
					}
				}
			}
		}
	}
}
