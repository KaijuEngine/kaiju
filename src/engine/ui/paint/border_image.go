package paint

import (
	"fmt"
	"image"
	"math"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// Metric distinguishes numeric border factors, source/destination percentages,
// pixel lengths, and auto. Sides are CSS top/right/bottom/left order.
type Metric struct {
	Value float32
	Unit  string
}
type BorderImage struct {
	Source                        *image.NRGBA
	Slice, Width, Outset          [4]Metric
	Fill                          bool
	Repeat                        [2]string
	Sprite                        SpriteBorder
	HasSlice, HasWidth, HasRepeat bool
}

func DefaultBorderImage() BorderImage {
	b := BorderImage{Repeat: [2]string{"stretch", "stretch"}}
	for i := range 4 {
		b.Slice[i] = Metric{100, "%"}
		b.Width[i] = Metric{1, ""}
	}
	return b
}

// borderTile maps a destination pixel center into the slice and returns the
// fraction of that pixel covered by tiles. Space distributes equal gaps at
// both ends as well as between whole tiles (CSS Backgrounds and Borders section 5.6).
func borderTile(p, span, sourceSpan, tile float64, mode string) (position, coverage float64) {
	if span <= 0 || sourceSpan <= 0 {
		return 0, 0
	}
	if tile <= 0 || mode == "stretch" || mode == "" {
		return p / span * sourceSpan, 1
	}
	switch mode {
	case "round":
		tile = span / math.Max(1, math.Round(span/tile))
	case "repeat":
		p += (tile - span) / 2
	case "mirror":
		return (tile - math.Abs(math.Mod(p, 2*tile)-tile)) / tile * sourceSpan, 1
	case "space":
		count := math.Floor(span / tile)
		if count == 0 {
			return 0, 0
		}
		gap := (span - count*tile) / (count + 1)
		if gap > 0 {
			period := tile + gap
			covered := func(x float64) float64 {
				x = max(0, min(span, x)-gap)
				return math.Floor(x/period)*tile + min(math.Mod(x, period), tile)
			}
			coverage = max(0, min(1, covered(p+.5)-covered(p-.5)))
			local := math.Mod(math.Mod(p-gap, period)+period, period)
			if local > tile+gap/2 {
				local = 0
			}
			return min(local/tile, 1) * sourceSpan, coverage
		}
	}
	p = math.Mod(math.Mod(p, tile)+tile, tile)
	return p / tile * sourceSpan, 1
}

func RasterBorderImage(b BorderImage, width, height float32, border matrix.Vec4) (*image.NRGBA, error) {
	if b.Source == nil {
		return nil, fmt.Errorf("border image has no source")
	}
	b = b.resolved()
	w, h := b.SourceSize()
	sw, sh := float64(w), float64(h)
	bw := [4]float64{float64(border.Top()), float64(border.Right()), float64(border.Bottom()), float64(border.Left())}
	resolve := func(m Metric, basis, factor float64) float64 {
		switch m.Unit {
		case "%":
			return float64(m.Value) * basis / 100
		case "px":
			return float64(m.Value)
		default:
			return float64(m.Value) * factor
		}
	}
	var outset, slice, used [4]float64
	for i := range 4 {
		outset[i] = resolve(b.Outset[i], 0, bw[i])
		basis := sw
		if i%2 == 0 {
			basis = sh
		}
		slice[i] = math.Min(basis, resolve(b.Slice[i], basis, 1))
	}
	areaW, areaH := float64(width)+outset[1]+outset[3], float64(height)+outset[0]+outset[2]
	for i := range 4 {
		basis := areaW
		if i%2 == 0 {
			basis = areaH
		}
		used[i] = resolve(b.Width[i], basis, bw[i])
		if b.Width[i].Unit == "auto" {
			used[i] = slice[i]
		}
	}
	bounds := image.Rect(int(math.Floor(-outset[3])), int(math.Floor(-outset[0])), int(math.Ceil(float64(width)+outset[1])), int(math.Ceil(float64(height)+outset[2])))
	if bounds.Dx() > 4096 || bounds.Dy() > 4096 || int64(bounds.Dx())*int64(bounds.Dy()) > 4<<20 || bounds.Empty() {
		return nil, fmt.Errorf("border raster dimensions exceed limit: %v", bounds)
	}
	// CSS-only distribution keywords and overlapping CSS cuts keep their
	// original raster path. Regular sprite borders share the world layout.
	legacy := func(mode string) bool { return mode == "round" || mode == "space" }
	if b.Sprite.Texture != "" && !legacy(b.Repeat[0]) && !legacy(b.Repeat[1]) && slice[0]+slice[2] <= sh && slice[3]+slice[1] <= sw {
		d := visual2d.Borders{X: b.Repeat[0], Y: b.Repeat[1], Fill: b.Fill}
		var widths [4]matrix.Float
		for i := range widths {
			widths[i] = matrix.Float(used[i])
			d.Insets[i] = matrix.Float(slice[i])
		}
		layout, err := d.LayoutWithWidths(b.Sprite.Frame, matrix.Vec2{matrix.Float(areaW), matrix.Float(areaH)}, widths)
		if err != nil {
			return nil, err
		}
		return RasterSprite(b.Source, layout, bounds, matrix.Vec2{matrix.Float(outset[3]), matrix.Float(outset[0])}, matrix.Vec2{1, 1}), nil
	}
	factor := 1.0
	if sum := used[1] + used[3]; sum > 0 {
		factor = math.Min(factor, areaW/sum)
	}
	if sum := used[0] + used[2]; sum > 0 {
		factor = math.Min(factor, areaH/sum)
	}
	for i := range used {
		used[i] *= factor
	}
	out := image.NewNRGBA(bounds)
	dx := [4]float64{-outset[3], -outset[3] + used[3], float64(width) + outset[1] - used[1], float64(width) + outset[1]}
	dy := [4]float64{-outset[0], -outset[0] + used[0], float64(height) + outset[2] - used[2], float64(height) + outset[2]}
	sx := [4]float64{0, slice[3], sw - slice[1], sw}
	sy := [4]float64{0, slice[0], sh - slice[2], sh}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			px, py := float64(x)+.5, float64(y)+.5
			col, row := 1, 1
			if px < dx[1] {
				col = 0
			} else if px >= dx[2] {
				col = 2
			}
			if py < dy[1] {
				row = 0
			} else if py >= dy[2] {
				row = 2
			}
			if col == 1 && row == 1 && !b.Fill {
				continue
			}
			destW, destH := dx[col+1]-dx[col], dy[row+1]-dy[row]
			srcW, srcH := sx[col+1]-sx[col], sy[row+1]-sy[row]
			if destW <= 0 || destH <= 0 || srcW <= 0 || srcH <= 0 {
				continue
			}
			mx, coverageX := (px-dx[col])/destW*srcW, 1.0
			my, coverageY := (py-dy[row])/destH*srcH, 1.0
			if col == 1 {
				mx, coverageX = borderTile(px-dx[col], destW, srcW, srcW*destH/srcH, b.Repeat[0])
			}
			if row == 1 {
				my, coverageY = borderTile(py-dy[row], destH, srcH, srcH*destW/srcW, b.Repeat[1])
			}
			if coverageX == 0 || coverageY == 0 {
				continue
			}
			ix := int(math.Min(sx[col+1]-1, math.Floor(sx[col]+mx)))
			iy := int(math.Min(sy[row+1]-1, math.Floor(sy[row]+my)))
			if b.Sprite.Texture != "" {
				f := b.Sprite.Frame
				ix -= int(f.Trim[0])
				iy -= int(f.Trim[1])
				if ix < 0 || iy < 0 || ix >= int(f.Source[2]) || iy >= int(f.Source[3]) {
					continue
				}
				ix += int(f.Source[0])
				iy += int(f.Source[1])
			}
			c := b.Source.NRGBAAt(ix+b.Source.Rect.Min.X, iy+b.Source.Rect.Min.Y)
			c.A = uint8(math.Round(float64(c.A) * coverageX * coverageY))
			out.SetNRGBA(x, y, c)
		}
	}
	return out, nil
}
