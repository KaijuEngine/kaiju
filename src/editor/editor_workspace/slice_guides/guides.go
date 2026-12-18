// Package slice_guides maps the four CSS-ordered source insets to canvas lines.
// The same source dimensions and hit geometry drive UI Studio and Sprite Studio.
package slice_guides

import "kaijuengine.com/matrix"

type Guides struct {
	Size       matrix.Vec2
	Insets     [4]matrix.Float
	At, Extent matrix.Vec2
}

func (g Guides) Line(i int, thickness matrix.Float) (matrix.Vec2, matrix.Vec2) {
	axis := 1 - i%2
	t := g.Insets[i] / g.Size[axis]
	if i == 1 || i == 2 {
		t = 1 - t
	}
	at, span := g.At, g.Extent
	at[axis] += span[axis]*t - thickness/2
	span[axis] = thickness
	return at, span
}

func (g Guides) Hit(p matrix.Vec2, dpi matrix.Float) int {
	if g.Extent[0] <= 0 || g.Extent[1] <= 0 {
		return -1
	}
	best, distance := -1, 7*dpi
	for i := range 4 {
		at, span := g.Line(i, 0)
		axis := 1 - i%2
		offset := p.Subtract(at)
		if offset[1-axis] < -6*dpi || offset[1-axis] > span[1-axis]+6*dpi {
			continue
		}
		if d := matrix.Abs(offset[axis]); d <= distance && (best < 0 || d < distance) {
			best, distance = i, d
		}
	}
	return best
}

// Move clamps the pointer against the opposite edge, snapping in source pixels
// rather than display pixels. Other insets can retain fractional CSS values.
func (g Guides) Move(i int, p matrix.Vec2) [4]matrix.Float {
	axis := 1 - i%2
	if g.Extent[axis] <= 0 {
		return g.Insets
	}
	t := (p[axis] - g.At[axis]) / g.Extent[axis]
	if i == 1 || i == 2 {
		t = 1 - t
	}
	g.Insets[i] = matrix.Clamp(matrix.Round(t*g.Size[axis]), 0, max(0, g.Size[axis]-g.Insets[(i+2)%4]))
	return g.Insets
}
