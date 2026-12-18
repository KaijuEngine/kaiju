package visual2d

import (
	"errors"
	"fmt"
	"math"

	"kaijuengine.com/matrix"
)

// Borders are source-pixel distances in CSS order (top, right, bottom,
// left), measured on the original, untrimmed frame. Empty modes stretch.
type Borders struct {
	Insets [4]matrix.Float `json:"insets"`
	X      string          `json:"x,omitempty"`
	Y      string          `json:"y,omitempty"`
	Fill   bool            `json:"fill"`
}

func (b Borders) Minimum() matrix.Vec2 {
	return matrix.Vec2{b.Insets[3] + b.Insets[1], b.Insets[0] + b.Insets[2]}
}

func (b Borders) Validate(size matrix.Vec2i) error {
	for _, n := range b.Insets {
		if !finite(n) || n < 0 {
			return errors.New("border insets must be finite and nonnegative")
		}
	}
	for axis, mode := range [2]string{b.X, b.Y} {
		switch mode {
		case "", "stretch", "repeat", "mirror":
		default:
			return fmt.Errorf("unknown border mode %q", mode)
		}
		if size[axis] <= 0 || b.Minimum()[axis] > matrix.Float(size[axis]) {
			return errors.New("opposing borders exceed the source size")
		}
	}
	return nil
}

// BorderPatch uses top-left xywh rectangles. Source is in atlas pixels, with
// a negative span for a mirrored tile. Destination is in logical output pixels.
type BorderPatch struct{ Source, Destination matrix.Vec4 }

type borderAxis struct {
	source, destination [4]matrix.Float
	trim, limit, offset matrix.Float
	mode                string
}

// BorderLayout maps arbitrary destination points to the source without generating
// a mesh. Keep the prepared axes while rasterizing or testing many points.
type BorderLayout struct {
	axes [2]borderAxis
	fill bool
}

func (b Borders) Layout(f Frame, destination matrix.Vec2) (BorderLayout, error) {
	return b.LayoutWithWidths(f, destination, b.Insets)
}

// LayoutWithWidths lets a UI element override just the displayed widths,
// leaving source cuts, tile size and adjacent elements unchanged.
func (b Borders) LayoutWithWidths(f Frame, destination matrix.Vec2, widths [4]matrix.Float) (BorderLayout, error) {
	if err := b.Validate(f.Size); err != nil {
		return BorderLayout{}, err
	}
	l := BorderLayout{fill: b.Fill}
	for i, mode := range [2]string{b.X, b.Y} {
		size, span := matrix.Float(f.Size[i]), destination[i]
		if !finite(span) || span <= 0 || f.Source[i] < 0 || f.Source[i+2] <= 0 || f.Trim[i] < 0 || f.Trim[i] > f.Size[i]-f.Source[i+2] {
			return BorderLayout{}, errors.New("invalid border source or destination")
		}
		left, right := b.Insets[3*(1-i)], b.Insets[1+i]
		start, end := widths[3*(1-i)], widths[1+i]
		if !finite(start+end) || start < 0 || end < 0 {
			return BorderLayout{}, errors.New("invalid destination border widths")
		}
		lo, hi := start, span-end
		if span <= start+end {
			// Proportionally compress only the axis that does not fit.
			lo = span * (start / (start + end))
			hi = lo
		}
		a := borderAxis{
			source:      [4]matrix.Float{0, left, size - right, size},
			destination: [4]matrix.Float{0, lo, hi, span},
			trim:        matrix.Float(f.Trim[i]), limit: matrix.Float(f.Trim[i] + f.Source[i+2]),
			offset: matrix.Float(f.Source[i]) - matrix.Float(f.Trim[i]), mode: mode,
		}
		l.axes[i] = a
	}
	return l, nil
}

func (a borderAxis) tile(index int, n matrix.Float) (d0, d1, s0, s1 matrix.Float) {
	d0, d1 = a.destination[index], a.destination[index+1]
	s0, s1 = a.source[index], a.source[index+1]
	if index == 1 && (a.mode == "repeat" || a.mode == "mirror") {
		step := s1 - s0
		d0 += n * step
		end := d0 + step
		if a.mode == "mirror" && matrix.Mod(n, 2) != 0 {
			s0, s1 = s1, s0
		}
		if end > d1 {
			s1 = s0 + (s1-s0)*(d1-d0)/step
		} else {
			d1 = end
		}
	}
	return
}

func (a borderAxis) sample(p matrix.Float) (matrix.Float, bool, bool) {
	if !(p >= 0 && p < a.destination[3]) {
		return 0, false, false
	}
	index := 1
	if p < a.destination[1] {
		index = 0
	} else if p >= a.destination[2] {
		index = 2
	}
	n := matrix.Float(0)
	if index == 1 && (a.mode == "repeat" || a.mode == "mirror") {
		step := a.source[2] - a.source[1]
		if step <= 0 {
			return 0, false, false
		}
		n = matrix.Floor((p - a.destination[1]) / step)
	}
	d0, d1, s0, s1 := a.tile(index, n)
	if d1 <= d0 || s0 == s1 {
		return 0, false, false
	}
	src := s0 + (s1-s0)*((p-d0)/(d1-d0))
	atlas := src + a.offset
	if s1 < s0 && src == s0 {
		atlas = matrix.Float(math.Nextafter32(float32(atlas), float32(s1+a.offset)))
		return atlas, index == 1, src > a.trim && src <= a.limit
	}
	return atlas, index == 1, src >= a.trim && src < a.limit
}

// Sample returns absolute atlas pixels and false for transparent padding,
// a disabled center, or positions outside the destination.
func (l BorderLayout) Sample(point matrix.Vec2) (matrix.Vec2, bool) {
	x, cx, okX := l.axes[0].sample(point[0])
	y, cy, okY := l.axes[1].sample(point[1])
	return matrix.Vec2{x, y}, okX && okY && (l.fill || !cx || !cy)
}
func (b Borders) Sample(f Frame, destination, point matrix.Vec2) (matrix.Vec2, bool) {
	l, err := b.Layout(f, destination)
	if err != nil {
		return matrix.Vec2{}, false
	}
	return l.Sample(point)
}

type borderSpan struct {
	start, length, source, extent matrix.Float
	center                        bool
}

const maxBorderPatches = 16384

var errBorderLimit = errors.New("too many border tiles, use a larger source strip or stretch")

func (a borderAxis) spans() ([]borderSpan, error) {
	var spans []borderSpan
	for i := range 3 {
		extent := a.source[i+1] - a.source[i]
		length := a.destination[i+1] - a.destination[i]
		if extent <= 0 || length <= 0 {
			continue
		}
		count := matrix.Float(1)
		if i == 1 && (a.mode == "repeat" || a.mode == "mirror") {
			count = matrix.Ceil(length / extent)
			if count > maxBorderPatches {
				return nil, errBorderLimit
			}
		}
		for j := 0; j < int(count); j++ {
			d0, d1, s0, s1 := a.tile(i, matrix.Float(j))
			if d1 <= d0 || s0 == s1 {
				continue
			}
			// Clip each tile to visible source pixels before shifting to atlas space.
			start, end := matrix.Clamp(s0, a.trim, a.limit), matrix.Clamp(s1, a.trim, a.limit)
			if start == end {
				continue
			}
			scale := (d1 - d0) / (s1 - s0)
			spans = append(spans, borderSpan{d0 + (start-s0)*scale, (end - start) * scale, start + a.offset, end - start, i == 1})
		}
	}
	return spans, nil
}

func (b Borders) Patches(f Frame, destination matrix.Vec2) ([]BorderPatch, error) {
	l, err := b.Layout(f, destination)
	if err != nil {
		return nil, err
	}
	xs, err := l.axes[0].spans()
	if err != nil {
		return nil, err
	}
	ys, err := l.axes[1].spans()
	if err != nil {
		return nil, err
	}
	var edges []borderSpan
	for _, x := range xs {
		if !x.center {
			edges = append(edges, x)
		}
	}
	var out []BorderPatch
	for _, y := range ys {
		row := xs
		if !b.Fill && y.center {
			row = edges
		}
		for _, x := range row {
			if len(out) >= maxBorderPatches {
				return nil, errBorderLimit
			}
			out = append(out, BorderPatch{Source: matrix.Vec4{x.source, y.source, x.extent, y.extent}, Destination: matrix.Vec4{x.start, y.start, x.length, y.length}})
		}
	}
	return out, nil
}
