package paint

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"kaijuengine.com/matrix"
)

type GradientStop struct {
	At    float64
	Color matrix.Color
}
type Gradient struct {
	Degrees float64
	Stops   []GradientStop
}
type GradientLayer struct {
	Gradient
	Width, Height, X, Y float64
}

func (g Gradient) sample(t float64) matrix.Color {
	a := g.Stops[0]
	if t < a.At {
		return a.Color
	}
	for _, b := range g.Stops[1:] {
		if t < b.At {
			u := float32((t - a.At) / (b.At - a.At))
			alpha := a.Color.A()*(1-u) + b.Color.A()*u
			c := matrix.Color{0, 0, 0, alpha}
			if alpha > 0 {
				for i := range 3 {
					c[i] = (a.Color[i]*a.Color.A()*(1-u) + b.Color[i]*b.Color.A()*u) / alpha
				}
			}
			return c
		}
		a = b
	}
	return a.Color
}

// RasterGradients tiles each CSS image in its own coordinate system. A CSS
// linear-gradient runs through the center and both perpendicular corner lines.
func RasterGradients(width, height int, layers []GradientLayer) (*image.NRGBA, error) {
	if width < 0 || height < 0 || int64(width)*int64(height) > 4<<20 {
		return nil, fmt.Errorf("gradient raster dimensions out of bounds")
	}
	r := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := len(layers) - 1; i >= 0; i-- {
		g := layers[i]
		if g.Width <= 0 || g.Height <= 0 || len(g.Stops) < 2 {
			continue
		}
		dx, dy := math.Sincos(g.Degrees * math.Pi / 180)
		dy = -dy
		length := math.Abs(dx*g.Width) + math.Abs(dy*g.Height)
		for y := 0; y < height; y++ {
			py := float64(y) + .5 - g.Y
			py -= g.Height*math.Floor(py/g.Height) + g.Height/2
			for x := 0; x < width; x++ {
				px := float64(x) + .5 - g.X
				px -= g.Width*math.Floor(px/g.Width) + g.Width/2
				c := g.sample(.5 + (px*dx+py*dy)/length)
				if c.A() == 0 {
					continue
				}
				d := r.NRGBAAt(x, y)
				da := float32(d.A) / 255 * (1 - c.A())
				a := c.A() + da
				channel := func(v float32, b uint8) uint8 { return uint8(math.Round(float64((v*c.A()*255 + float32(b)*da) / a))) }
				r.SetNRGBA(x, y, color.NRGBA{channel(c.R(), d.R), channel(c.G(), d.G), channel(c.B(), d.B), uint8(math.Round(float64(a) * 255))})
			}
		}
	}
	return r, nil
}
