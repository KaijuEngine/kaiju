package paint

import (
	"fmt"
	"image"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// Metric distinguishes numeric border factors, source/destination percentages,
// pixel lengths, and auto. Sides are CSS top/right/bottom/left order.
type Metric struct {
	Value float32
	Unit  string
}
type BorderImage struct {
	Source               *image.NRGBA
	Slice, Width, Outset [4]Metric
	Fill                 bool
	Repeat               [2]string
}

func DefaultBorderImage() BorderImage {
	b := BorderImage{Repeat: [2]string{"stretch", "stretch"}}
	for i := range 4 {
		b.Slice[i] = Metric{100, "%"}
		b.Width[i] = Metric{1, ""}
	}
	return b
}

// BackgroundSlices shares source cuts and destination widths between the
// texture editor preview and the UI rasterizer. CSS border images have
// their own explicit widths and do not use texture display scale.
func BackgroundSlices(src *image.NRGBA, ns textures.NineSlice) BorderImage {
	b := DefaultBorderImage()
	b.Source, b.Fill = src, !ns.OmitCenter
	if ns.Repeat != "" {
		b.Repeat = [2]string{ns.Repeat, ns.Repeat}
	}
	scale := ns.EffectiveDisplayScale()
	for i, n := range [4]int{ns.Top, ns.Right, ns.Bottom, ns.Left} {
		b.Slice[i] = Metric{Value: float32(n)}
		b.Width[i] = Metric{Unit: "auto"}
		if scale != 1 {
			b.Width[i] = Metric{Unit: "px", Value: float32(n) * scale}
		}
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
	sw, sh := float64(b.Source.Rect.Dx()), float64(b.Source.Rect.Dy())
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
	bounds := image.Rect(int(math.Floor(-outset[3])), int(math.Floor(-outset[0])), int(math.Ceil(float64(width)+outset[1])), int(math.Ceil(float64(height)+outset[2])))
	if bounds.Dx() > 4096 || bounds.Dy() > 4096 || int64(bounds.Dx())*int64(bounds.Dy()) > 4<<20 || bounds.Empty() {
		return nil, fmt.Errorf("border raster dimensions exceed limit: %v", bounds)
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
			c := b.Source.NRGBAAt(ix+b.Source.Rect.Min.X, iy+b.Source.Rect.Min.Y)
			c.A = uint8(math.Round(float64(c.A) * coverageX * coverageY))
			out.SetNRGBA(x, y, c)
		}
	}
	return out, nil
}
