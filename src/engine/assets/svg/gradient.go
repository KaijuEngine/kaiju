package svg

import (
	"cmp"
	"errors"
	"fmt"
	"image/color"
	"sort"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/matrix"
)

type brush func(x, y float64) color.NRGBA
type paintStop struct {
	offset float64
	color  color.NRGBA
}

func paintColor(raw, current string) (color.NRGBA, error) {
	if strings.EqualFold(raw, "currentColor") {
		raw = cmp.Or(current, "black")
	}
	if len(raw) > 1024 {
		return color.NRGBA{}, errRasterBudget
	}
	v := style.ParseValues(raw)
	if len(v) != 1 {
		return color.NRGBA{}, fmt.Errorf("invalid SVG paint %q", raw)
	}
	c, err := v[0].Color()
	if err != nil {
		return color.NRGBA{}, err
	}
	f := c.Resolve([4]float32{0, 0, 0, 1})
	return color.NRGBA{R: uint8(f[0]*255 + .5), G: uint8(f[1]*255 + .5), B: uint8(f[2]*255 + .5), A: uint8(f[3]*255 + .5)}, nil
}

func paintID(raw string) string {
	name, arg, ok := strings.Cut(raw, "(")
	if !ok || !strings.EqualFold(name, "url") {
		return ""
	}
	ref, _, ok := strings.Cut(arg, ")")
	if !ok {
		return ""
	}
	ref = strings.Trim(strings.TrimSpace(ref), "'\"")
	if !fragment(ref) {
		return ""
	}
	return ref[1:]
}

func boxTransform(box [4]float64) affine {
	return affine{box[2] - box[0], 0, 0, box[3] - box[1], box[0], box[1]}
}

func (p *painter) paint(c canvas, g *geometry, raw string) (brush, error) {
	id := paintID(raw)
	if id == "" {
		solid, err := paintColor(raw, c.attrs["color"])
		return func(x, y float64) color.NRGBA { return solid }, err
	}
	grad := p.ids[id]
	if grad == nil || grad.tag != "linearGradient" && grad.tag != "radialGradient" {
		return nil, fmt.Errorf("unsupported or missing SVG gradient #%s", id)
	}
	a, stops, err := p.gradient(grad)
	if err != nil {
		return nil, err
	}
	tr := c.transform
	v := c.view
	if a["gradientUnits"] != "userSpaceOnUse" {
		tr = tr.mul(boxTransform(g.bounds()))
		v = viewport{1, 1}
	}
	m, err := parseTransform(a["gradientTransform"])
	if err != nil {
		return nil, err
	}
	inverse, ok := tr.mul(m).inverse()
	if !ok {
		return nil, errors.New("singular SVG gradient transform")
	}
	t, err := gradientOffset(grad.tag, a, v)
	if err != nil {
		return nil, err
	}
	spread := a["spreadMethod"]
	return func(x, y float64) color.NRGBA {
		u := t(inverse.xy(x, y))
		switch spread {
		case "repeat":
			u -= matrix.Floor(u)
		case "reflect":
			u -= 2 * matrix.Floor(u/2)
			if u > 1 {
				u = 2 - u
			}
		}
		i := sort.Search(len(stops), func(i int) bool { return stops[i].offset > u })
		if i == 0 {
			return stops[0].color
		}
		if i == len(stops) {
			return stops[i-1].color
		}
		lo, hi := stops[i-1], stops[i]
		f := (u - lo.offset) / (hi.offset - lo.offset)
		mix := func(a, b uint8) uint8 { return uint8(matrix.Lerp(float64(a), float64(b), f) + .5) }
		l, h := lo.color, hi.color
		return color.NRGBA{R: mix(l.R, h.R), G: mix(l.G, h.G), B: mix(l.B, h.B), A: mix(l.A, h.A)}
	}, nil
}

func (p *painter) gradient(n *paintNode) (map[string]string, []paintStop, error) {
	attrs := map[string]string{}
	var stops []paintStop
	for depth := 0; ; depth++ {
		if depth > 32 || n == nil || n.tag != "linearGradient" && n.tag != "radialGradient" {
			return nil, nil, errors.New("invalid or cyclic SVG gradient")
		}
		if !p.charge(n.attrs) {
			return nil, nil, errRasterBudget
		}
		for key, val := range n.attrs {
			if _, ok := attrs[key]; !ok {
				attrs[key] = val
			}
		}
		if len(stops) == 0 {
			last := 0.
			for _, child := range n.children {
				if !p.charge(child.attrs) {
					return nil, nil, errRasterBudget
				}
				if child.tag != "stop" {
					continue
				}
				a := child.attrs
				offset, err := fraction(a["offset"], 0)
				if err != nil {
					return nil, nil, err
				}
				last = max(last, offset)
				opacity, err := fraction(a["stop-opacity"], 1)
				if err != nil {
					return nil, nil, err
				}
				col, err := paintColor(cmp.Or(a["stop-color"], "black"), cmp.Or(a["color"], attrs["color"]))
				if err != nil {
					return nil, nil, err
				}
				col.A = uint8(float64(col.A)*opacity + .5)
				stops = append(stops, paintStop{last, col})
			}
		}
		if n.attrs["href"] == "" {
			break
		}
		n = p.ids[strings.TrimPrefix(n.attrs["href"], "#")]
	}
	if len(stops) == 0 {
		return nil, nil, errors.New("SVG gradient has no stops")
	}
	return attrs, stops, nil
}

func gradientOffset(tag string, a map[string]string, v viewport) (func(x, y float64) float64, error) {
	var err error
	read := func(key string, basis, def float64) float64 {
		if err != nil || a[key] == "" {
			return def
		}
		var n float64
		n, err = userLength(a[key], basis)
		return n
	}
	if tag == "linearGradient" {
		x0, y0 := read("x1", v.w, 0), read("y1", v.h, 0)
		dx, dy := read("x2", v.w, v.w)-x0, read("y2", v.h, 0)-y0
		denom := dx*dx + dy*dy
		return func(x, y float64) float64 {
			if denom == 0 {
				return 1
			}
			return ((x-x0)*dx + (y-y0)*dy) / denom
		}, err
	}
	cx, cy := read("cx", v.w, v.w/2), read("cy", v.h, v.h/2)
	fx, fy := read("fx", v.w, cx), read("fy", v.h, cy)
	r := read("r", v.diagonal(), v.diagonal()/2)
	if r < 0 || read("fr", v.diagonal(), 0) != 0 {
		return nil, errors.New("unsupported SVG radial gradient radius")
	}
	dx, dy := cx-fx, cy-fy
	if dist := matrix.Sqrt(dx*dx + dy*dy); dist >= r && dist > 0 {
		scale := .999999 * r / dist
		dx *= scale
		dy *= scale
		fx = cx - dx
		fy = cy - dy
	}
	// Solve |(x,y)-focus-t*(center-focus)| = t*radius.
	k := r*r - dx*dx - dy*dy
	return func(x, y float64) float64 {
		if k <= 0 {
			return 1
		}
		x -= fx
		y -= fy
		dot := x*dx + y*dy
		return (matrix.Sqrt(dot*dot+k*(x*x+y*y)) - dot) / k
	}, err
}
