package svg

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"kaijuengine.com/matrix"
)

// CSS lengths at 96 dpi. No surrounding document supplies a font or viewport.
func units(unit string, basis float64) (float64, error) {
	switch strings.ToLower(unit) {
	case "", "px":
		return 1, nil
	case "%", "vw", "vh", "vmin", "vmax":
		return basis / 100, nil
	case "em", "rem":
		return 16, nil
	case "ex", "ch":
		return 8, nil
	case "pt":
		return 96. / 72, nil
	case "pc":
		return 16, nil
	case "in":
		return 96, nil
	case "mm":
		return 96. / 25.4, nil
	case "cm":
		return 96. / 2.54, nil
	case "q":
		return 96. / 101.6, nil
	}
	return 0, fmt.Errorf("unsupported length unit %q", unit)
}

func userLength(raw string, basis float64) (float64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	n, u, err := number(raw)
	if err != nil {
		return 0, err
	}
	scale, err := units(u, basis)
	return float64(n) * scale, err
}

type viewport struct{ w, h float64 }

func (v viewport) diagonal() float64 { return matrix.Sqrt((v.w*v.w + v.h*v.h) / 2) }

func (m Metadata) naturalSize() (viewport, error) {
	fallback := viewport{300, 150}
	if m.HasViewBox {
		fallback = viewport{float64(m.ViewBox[2]), float64(m.ViewBox[3])}
	}
	v := fallback
	if m.HasWidth {
		s, _ := units(m.WidthUnit, fallback.w)
		v.w = float64(m.Width) * s
	}
	if m.HasHeight {
		s, _ := units(m.HeightUnit, fallback.h)
		v.h = float64(m.Height) * s
	}
	if fallback.w <= 0 || fallback.h <= 0 || v.w <= 0 || v.h <= 0 {
		return v, errors.New("empty SVG viewport")
	}
	if m.HasViewBox && m.HasWidth != m.HasHeight {
		if m.HasWidth {
			v.h = v.w * fallback.h / fallback.w
		} else {
			v.w = v.h * fallback.w / fallback.h
		}
	}
	return v, nil
}

// RasterSize calculates the output dimensions. With both dimensions zero it
// fits the intrinsic size within 8192 pixels per edge and 16 megapixels. Pass
// one explicit dimension to derive the other from the intrinsic aspect ratio.
func (d *Document) RasterSize(width, height int) (int, int, error) {
	return d.metadata.RasterSize(width, height)
}

// RasterSize lets thumbnail loaders plan a render using imported metadata.
func (m Metadata) RasterSize(width, height int) (int, int, error) {
	const maxEdge, maxArea = 8192, 16 << 20
	size, err := m.naturalSize()
	if err != nil {
		return 0, 0, err
	}
	if width < 0 || height < 0 {
		return 0, 0, errors.New("negative SVG raster size")
	}
	w, h := float64(width), float64(height)
	switch {
	case width == 0 && height == 0:
		scale := min(1., maxEdge/size.w, maxEdge/size.h, matrix.Sqrt(maxArea/(size.w*size.h)))
		w, h = matrix.Round(size.w*scale), matrix.Round(size.h*scale)
		if w*h > maxArea {
			w, h = matrix.Floor(size.w*scale), matrix.Floor(size.h*scale)
		}
	case width == 0:
		w = matrix.Round(h * size.w / size.h)
	case height == 0:
		h = matrix.Round(w * size.h / size.w)
	}
	w, h = max(1., w), max(1., h)
	if !(w <= maxEdge && h <= maxEdge && w*h <= maxArea) {
		return 0, 0, errors.New("SVG raster size exceeds 8192 pixels per side or 16 megapixels")
	}
	return int(w), int(h), nil
}

func (a affine) xy(x, y float64) (float64, float64) {
	return a[0]*x + a[2]*y + a[4], a[1]*x + a[3]*y + a[5]
}
func (a affine) mul(b affine) affine {
	x, y := a.xy(b[4], b[5])
	return affine{a[0]*b[0] + a[2]*b[1], a[1]*b[0] + a[3]*b[1], a[0]*b[2] + a[2]*b[3], a[1]*b[2] + a[3]*b[3], x, y}
}
func (a affine) inverse() (affine, bool) {
	det := a[0]*a[3] - a[1]*a[2]
	if det == 0 || matrix.IsNaN(det) || matrix.IsInf(det, 0) {
		return affine{}, false
	}
	return affine{a[3] / det, -a[1] / det, -a[2] / det, a[0] / det, (a[2]*a[5] - a[3]*a[4]) / det, (a[1]*a[4] - a[0]*a[5]) / det}, true
}
func translation(x, y float64) affine { return affine{1, 0, 0, 1, x, y} }

func parseTransform(s string) (affine, error) {
	result := translation(0, 0)
	s = strings.TrimSpace(s)
	if s == "none" {
		return result, nil
	}
	for count := 0; s != ""; count++ {
		name, rest, open := strings.Cut(s, "(")
		values, next, closed := strings.Cut(rest, ")")
		if !open || !closed || count >= 128 {
			return result, errors.New("invalid or excessive transforms")
		}
		values = strings.TrimSpace(values)
		var args [6]float64
		n := 0
		for values != "" {
			if n >= len(args) {
				return result, errors.New("excess transform arguments")
			}
			v, remaining, err := number(values)
			if err != nil {
				return result, err
			}
			args[n] = float64(v)
			n++
			values = strings.TrimLeft(remaining, ", \t\r\n")
		}
		x, y := args[0], args[1]
		rad := x * math.Pi / 180
		name = strings.TrimSpace(name)
		var m affine
		switch {
		case name == "translate" && (n == 1 || n == 2):
			m = translation(x, y)
		case name == "scale" && (n == 1 || n == 2):
			if n == 1 {
				y = x
			}
			m = affine{x, 0, 0, y, 0, 0}
		case name == "rotate" && (n == 1 || n == 3):
			c, sin := matrix.Cos(rad), matrix.Sin(rad)
			m = translation(y, args[2]).mul(affine{c, sin, -sin, c, 0, 0}).mul(translation(-y, -args[2]))
		case name == "skewX" && n == 1:
			m = affine{1, 0, matrix.Tan(rad), 1, 0, 0}
		case name == "skewY" && n == 1:
			m = affine{1, matrix.Tan(rad), 0, 1, 0, 0}
		case name == "matrix" && n == 6:
			m = affine(args)
		default:
			return result, fmt.Errorf("invalid SVG transform %q", name)
		}
		result = result.mul(m)
		s = strings.TrimLeft(next, ", \t\r\n")
	}
	return result, nil
}

func viewportTransform(meta Metadata, out viewport, aspect string) (affine, viewport, error) {
	in, err := meta.naturalSize()
	if err != nil {
		return affine{}, in, err
	}
	var x, y float64
	if meta.HasViewBox {
		x, y = float64(meta.ViewBox[0]), float64(meta.ViewBox[1])
		in = viewport{float64(meta.ViewBox[2]), float64(meta.ViewBox[3])}
	}
	sx, sy := out.w/in.w, out.h/in.h
	if aspect == "none" {
		return affine{sx, 0, 0, sy, -x * sx, -y * sy}, in, nil
	}
	spec := strings.Fields(strings.TrimPrefix(aspect, "defer "))
	if len(spec) == 0 {
		spec = []string{"xMidYMid"}
	}
	scale := min(sx, sy)
	if len(spec) == 2 && spec[1] == "slice" {
		scale = max(sx, sy)
	}
	align := func(token string, extra float64) (float64, error) {
		switch token {
		case "Min":
			return 0, nil
		case "Mid":
			return extra / 2, nil
		case "Max":
			return extra, nil
		}
		return 0, fmt.Errorf("invalid preserveAspectRatio %q", aspect)
	}
	if len(spec[0]) != 8 || spec[0][0] != 'x' || spec[0][4] != 'Y' || len(spec) > 2 || len(spec) == 2 && spec[1] != "slice" && spec[1] != "meet" {
		return affine{}, in, fmt.Errorf("invalid preserveAspectRatio %q", aspect)
	}
	dx, err := align(spec[0][1:4], out.w-scale*in.w)
	if err != nil {
		return affine{}, in, err
	}
	dy, err := align(spec[0][5:], out.h-scale*in.h)
	return affine{scale, 0, 0, scale, dx - scale*x, dy - scale*y}, in, err
}
