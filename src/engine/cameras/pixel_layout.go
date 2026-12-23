package cameras

import (
	"image"

	"kaijuengine.com/matrix"
)

// PixelLayout maps the logical art grid to the game area, after display
// constraints and before UI. Its zero value leaves ordinary views untouched.
type PixelLayout struct {
	Area       image.Rectangle
	Output     image.Point
	Art        image.Point
	PPU        float32
	ScreenSnap bool
}

// FitPixels picks an integer zoom, except on displays too small for 1x.
func FitPixels(width, height, refW, refH int, ppu float32, expand, screen bool) PixelLayout {
	if width <= 0 || height <= 0 || refW <= 0 || refH <= 0 || ppu <= 0 {
		return PixelLayout{}
	}
	scale := min(width/refW, height/refH)
	w, h := width, height
	if scale > 0 {
		if expand {
			refW, refH = width/scale, height/scale
		}
		w, h = refW*scale, refH*scale
	} else {
		ratio := min(float64(width)/float64(refW), float64(height)/float64(refH))
		w, h = max(1, int(float64(refW)*ratio+.5)), max(1, int(float64(refH)*ratio+.5))
	}
	x, y := (width-w)/2, (height-h)/2
	return PixelLayout{Area: image.Rect(x, y, x+w, y+h), Output: image.Pt(width, height), Art: image.Pt(refW, refH), PPU: ppu, ScreenSnap: screen}
}

func (p PixelLayout) Active() bool { return p.PPU > 0 && !p.Area.Empty() }
func (p PixelLayout) WorldSize() (float32, float32) {
	return float32(p.Art.X) / p.PPU, float32(p.Art.Y) / p.PPU
}
func (p PixelLayout) Rect() matrix.Vec4 {
	w, h := matrix.Float(p.Output.X), matrix.Float(p.Output.Y)
	return matrix.NewVec4(matrix.Float(p.Area.Min.X)/w, matrix.Float(p.Area.Min.Y)/h, matrix.Float(p.Area.Max.X)/w, matrix.Float(p.Area.Max.Y)/h)
}

// SpriteOffset aligns a projected mesh corner, including noncentral pivots.
// Only the captured drawing moves. Keep the camera origin on a reference grid.
func (p PixelLayout) SpriteOffset(cam Camera, point matrix.Vec3) matrix.Vec3 {
	delta := point.Subtract(cam.Position())
	right, up := cam.Right(), cam.Up()
	axis := func(v matrix.Float, art, screen int) matrix.Float {
		n := art
		if p.ScreenSnap && screen > art {
			n = screen
		}
		density := matrix.Float(p.PPU) * matrix.Float(n) / matrix.Float(art)
		coord := v*density + matrix.Float(n)*0.5
		return (matrix.Round(coord) - coord) / density
	}
	return right.Scale(axis(delta.Dot(right), p.Art.X, p.Area.Dx())).Add(up.Scale(axis(delta.Dot(up), p.Art.Y, p.Area.Dy())))
}

func (p PixelLayout) localPoint(pos matrix.Vec2) (matrix.Vec2, bool) {
	x, y := pos[0]-matrix.Float(p.Area.Min.X), pos[1]-matrix.Float(p.Area.Min.Y)
	w, h := matrix.Float(p.Area.Dx()), matrix.Float(p.Area.Dy())
	return matrix.NewVec2(2*x/w-1, 1-2*y/h), x >= 0 && y >= 0 && x < w && y < h
}

func LayoutOf(camera any) PixelLayout {
	if c, ok := camera.(interface{ PixelLayout() PixelLayout }); ok {
		return c.PixelLayout()
	}
	return PixelLayout{}
}

func (c *StandardCamera) PixelLayout() PixelLayout { return c.pixels }
func (c *SnapshotCamera) PixelLayout() PixelLayout { return c.pixels }

func (c *StandardCamera) SetPixelLayout(p PixelLayout) {
	if !c.isOrthographic || !p.Active() {
		return
	}
	w, h := p.WorldSize()
	if c.pixels == p && c.width == w && c.height == h {
		return
	}
	c.pixels = p
	c.sizeIsViewSize = false
	c.viewWidth, c.viewHeight = float32(p.Output.X), float32(p.Output.Y)
	c.width, c.height = w, h
	c.callUpdateProjection()
}
