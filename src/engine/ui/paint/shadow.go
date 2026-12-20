// Package paint compiles CSS effects into alpha-preserving images for GPU upload.
package paint

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"kaijuengine.com/matrix"
)

type Shadow struct {
	CurrentColor bool
	X, Y, Spread float32
	Color        matrix.Color
	Inset        bool
}
type rect struct{ x0, y0, x1, y1 float64 }

func (r rect) area(x, y int) float64 {
	return math.Max(0, math.Min(float64(x+1), r.x1)-math.Max(float64(x), r.x0)) * math.Max(0, math.Min(float64(y+1), r.y1)-math.Max(float64(y), r.y0))
}
func (r rect) pixels() image.Rectangle {
	if r.x1 <= r.x0 || r.y1 <= r.y0 {
		return image.Rectangle{}
	}
	return image.Rect(int(math.Floor(r.x0)), int(math.Floor(r.y0)), int(math.Ceil(r.x1)), int(math.Ceil(r.y1)))
}

func intersect(a, b rect) rect {
	return rect{math.Max(a.x0, b.x0), math.Max(a.y0, b.y0), math.Min(a.x1, b.x1), math.Min(a.y1, b.y1)}
}

// RasterShadows paints back-to-front. Bounds are CSS box-local coordinates,
// Y down. The border interior excludes outer ink even for transparent owners.
// This rectangular zero-blur path intentionally does not approximate blur.
func RasterShadows(shadows []Shadow, width, height float32, border matrix.Vec4, inset bool) (*image.NRGBA, error) {
	box := rect{0, 0, float64(width), float64(height)}
	padding := rect{float64(border.Left()), float64(border.Top()), float64(width - float32(border.Right())), float64(height - float32(border.Bottom()))}
	bounds := image.Rectangle{}
	for _, s := range shadows {
		if s.Inset != inset {
			continue
		}
		r := box
		if inset {
			r = padding
		} else {
			r = rect{float64(s.X - s.Spread), float64(s.Y - s.Spread), float64(width + s.X + s.Spread), float64(height + s.Y + s.Spread)}
		}
		if math.IsNaN(r.x0+r.y0+r.x1+r.y1) || math.IsInf(r.x0+r.y0+r.x1+r.y1, 0) || math.Abs(r.x0)+math.Abs(r.y0)+math.Abs(r.x1)+math.Abs(r.y1) > 1e7 {
			return nil, fmt.Errorf("shadow bounds are nonfinite or excessive")
		}
		ir := r.pixels()
		if !ir.Empty() {
			bounds = bounds.Union(ir)
		}
	}
	if bounds.Dx() > 4096 || bounds.Dy() > 4096 || int64(bounds.Dx())*int64(bounds.Dy()) > 4<<20 {
		return nil, fmt.Errorf("shadow raster exceeds 4096px / 16MiB limit: %v", bounds)
	}
	out := image.NewNRGBA(bounds)
	for i := len(shadows) - 1; i >= 0; i-- {
		s := shadows[i]
		if s.Inset != inset {
			continue
		}
		r := rect{float64(s.X - s.Spread), float64(s.Y - s.Spread), float64(width + s.X + s.Spread), float64(height + s.Y + s.Spread)}
		if inset {
			r = rect{padding.x0 + float64(s.X+s.Spread), padding.y0 + float64(s.Y+s.Spread), padding.x1 + float64(s.X-s.Spread), padding.y1 + float64(s.Y-s.Spread)}
		}
		// Restrict each shadow to its own footprint. Pixel art can have
		// hundreds of disjoint 2x2 tiles in one declaration.
		ink, hole := r, intersect(r, box)
		if inset {
			ink, hole = padding, intersect(padding, r)
		}
		region := ink.pixels().Intersect(bounds)
		for y := region.Min.Y; y < region.Max.Y; y++ {
			for x := region.Min.X; x < region.Max.X; x++ {
				coverage := ink.area(x, y) - hole.area(x, y)
				alpha := math.Max(0, math.Min(1, coverage*float64(s.Color.A())))
				if alpha == 0 {
					continue
				}
				dst := out.NRGBAAt(x, y)
				da := float64(dst.A) / 255
				a := alpha + da*(1-alpha)
				channel := func(src float32, d uint8) uint8 {
					return uint8(math.Round(math.Max(0, math.Min(255, (float64(src)*alpha+float64(d)/255*da*(1-alpha))/a*255))))
				}
				out.SetNRGBA(x, y, color.NRGBA{channel(s.Color.R(), dst.R), channel(s.Color.G(), dst.G), channel(s.Color.B(), dst.B), uint8(math.Round(a * 255))})
			}
		}
	}
	return out, nil
}
