package svg

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"kaijuengine.com/matrix"
)

// Geometry stays in user space until scan conversion. This preserves the
// ellipse of a transformed pen even with shear and non-uniform scaling.
type affine [6]float64
type pathPoint = matrix.Vec2T[float64]

func (m affine) applyPoint(p pathPoint) pathPoint {
	x, y := m.xy(p[0], p[1])
	return pathPoint{x, y}
}

func (m affine) scaleBound() float64 {
	return math.Hypot(math.Hypot(m[0], m[1]), math.Hypot(m[2], m[3]))
}

type subpath struct {
	points []pathPoint
	closed bool
}

type geometry struct {
	paths     []subpath
	transform affine
	tolerance float64
	budget    *rasterBudget
	err       error
}

// Shared across all masks, paths and <use> instances in one image.
type rasterBudget struct {
	points, edges, samples, pixels int64
}

var errRasterBudget = errors.New("SVG raster work limit exceeded")

const maxPathPoints = 1 << 20

func (g *geometry) bounds() [4]float64 {
	var box [4]float64
	for i, s := range g.paths {
		for j, p := range s.points {
			if i == 0 && j == 0 {
				box = [4]float64{p[0], p[1], p[0], p[1]}
			} else {
				box = [4]float64{min(box[0], p[0]), min(box[1], p[1]), max(box[2], p[0]), max(box[3], p[1])}
			}
		}
	}
	return box
}

func (g *geometry) begin(p pathPoint) {
	g.paths = append(g.paths, subpath{})
	g.line(p)
}

func (g *geometry) line(p pathPoint) {
	g.budget.points++
	if g.budget.points > maxPathPoints {
		g.err = errRasterBudget
		return
	}
	if !(math.Abs(p.X()) <= 1e12 && math.Abs(p.Y()) <= 1e12) {
		g.err = errors.New("invalid or excessive SVG coordinates")
		return
	}
	s := &g.paths[len(g.paths)-1]
	s.points = append(s.points, p)
}

func (g *geometry) closePath() {
	g.paths[len(g.paths)-1].closed = true
}

func (b *rasterBudget) shape(tag string, attrs map[string]string, transform affine, viewWidth, viewHeight float64) (*geometry, error) {
	scale := transform.scaleBound()
	if !(scale <= 1e12) {
		return nil, errors.New("invalid SVG transform")
	}
	g := &geometry{transform: transform, budget: b, tolerance: .08 / max(scale, 1e-12)}
	length := func(name string, basis float64) float64 {
		n, err := userLength(attrs[name], basis)
		if err != nil && g.err == nil {
			g.err = fmt.Errorf("invalid %s: %w", name, err)
		}
		return n
	}
	x := func(name string) float64 { return length(name, viewWidth) }
	y := func(name string) float64 { return length(name, viewHeight) }
	switch tag {
	case "path":
		g.pathData(strings.TrimSpace(attrs["d"]))
	case "polygon", "polyline":
		p := pathScanner{rest: strings.TrimSpace(attrs["points"])}
		for p.rest != "" && p.err == nil && g.err == nil {
			next := pathPoint{p.value(), p.value()}
			if len(g.paths) == 0 {
				g.begin(next)
			} else {
				g.line(next)
			}
		}
		if p.err != nil {
			return nil, p.err
		}
		if tag == "polygon" && len(g.paths) > 0 {
			g.closePath()
		}
	case "line":
		g.begin(pathPoint{x("x1"), y("y1")})
		g.line(pathPoint{x("x2"), y("y2")})
	case "ellipse", "circle", "rect":
		rx, ry := 0., 0.
		if tag == "circle" {
			rx = length("r", math.Hypot(viewWidth, viewHeight)/math.Sqrt2)
			ry = rx
		} else {
			hasX := attrs["rx"] != "" && attrs["rx"] != "auto"
			hasY := attrs["ry"] != "" && attrs["ry"] != "auto"
			if hasX {
				rx = x("rx")
			}
			if hasY {
				ry = y("ry")
			}
			if !hasX {
				rx = ry
			}
			if !hasY {
				ry = rx
			}
		}
		if rx < 0 || ry < 0 {
			return nil, errors.New("negative radius")
		}
		if tag == "rect" {
			left, top, w, h := x("x"), y("y"), x("width"), y("height")
			if w < 0 || h < 0 {
				return nil, errors.New("negative rectangle size")
			}
			if w > 0 && h > 0 {
				g.rect(left, top, w, h, min(rx, w/2), min(ry, h/2))
			}
		} else if rx > 0 && ry > 0 {
			g.ellipse(pathPoint{x("cx"), y("cy")}, rx, ry)
		}
	default:
		return nil, fmt.Errorf("unsupported SVG shape %q", tag)
	}
	return g, g.err
}

func (g *geometry) rect(x, y, w, h, rx, ry float64) {
	if rx == 0 || ry == 0 {
		g.begin(pathPoint{x, y})
		g.line(pathPoint{x + w, y})
		g.line(pathPoint{x + w, y + h})
		g.line(pathPoint{x, y + h})
	} else {
		for i, c := range [...]pathPoint{{x + w - rx, y + ry}, {x + w - rx, y + h - ry}, {x + rx, y + h - ry}, {x + rx, y + ry}} {
			start := float64(i-1) * math.Pi / 2
			p := c.Add(pathPoint{rx * math.Cos(start), ry * math.Sin(start)})
			if i == 0 {
				g.begin(p)
			} else {
				g.line(p)
			}
			g.arc(c, rx, ry, 0, start, math.Pi/2)
		}
	}
	g.closePath()
}

func (g *geometry) ellipse(center pathPoint, rx, ry float64) {
	g.begin(center.Add(pathPoint{rx, 0}))
	for i := range 4 {
		g.arc(center, rx, ry, 0, float64(i)*math.Pi/2, math.Pi/2)
	}
	g.closePath()
}

// Bound the distance from a circular arc to each chord using the sagitta.
// Applying the same bound to the larger radius handles elliptical arcs too.
func (g *geometry) arc(c pathPoint, rx, ry, rotation, start, sweep float64) {
	if g.err != nil {
		return
	}
	step := min(math.Pi/2, math.Sqrt(8*g.tolerance/max(rx, ry)))
	count := max(1., math.Ceil(math.Abs(sweep)/step))
	if !(count <= float64(maxPathPoints-g.budget.points)) {
		g.err = errRasterBudget
		return
	}
	sin, cos := math.Sincos(rotation)
	for i := 1; i <= int(count); i++ {
		v, u := math.Sincos(start + sweep*float64(i)/count)
		g.line(c.Add(pathPoint{rx*u*cos - ry*v*sin, rx*u*sin + ry*v*cos}))
		if g.err != nil {
			return
		}
	}
}

// Convert the SVG endpoint representation to a center and angular interval
// in the rotated unit circle. Scale undersized radii to span both endpoints.
func (g *geometry) endpointArc(from, to pathPoint, rx, ry, angle float64, large, sweep bool) {
	if from == to {
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		g.line(to)
		return
	}
	rot := math.Mod(angle, 360) * math.Pi / 180
	sin, cos := math.Sincos(rot)
	d := from.Subtract(to).Scale(.5)
	x, y := (cos*d[0]+sin*d[1])/rx, (-sin*d[0]+cos*d[1])/ry
	r := math.Hypot(x, y)
	if !(r > 0 && r <= math.MaxFloat64) {
		g.err = errors.New("invalid SVG arc")
		return
	}
	if r > 1 {
		rx *= r
		ry *= r
		x /= r
		y /= r
		r = 1
	}
	k := math.Sqrt(1-r*r) / r
	if large == sweep {
		k = -k
	}
	cx, cy := y*k, -x*k
	center := from.Add(to).Scale(.5).Add(pathPoint{rx*cx*cos - ry*cy*sin, rx*cx*sin + ry*cy*cos})
	start := math.Atan2(y-cy, x-cx)
	delta := math.Atan2(-y-cy, -x-cx) - start
	if delta < 0 && sweep {
		delta += 2 * math.Pi
	}
	if delta > 0 && !sweep {
		delta -= 2 * math.Pi
	}
	g.arc(center, rx, ry, rot, start, delta)
	if g.err == nil {
		// Ensure adjoining commands share the exact same endpoint.
		s := g.paths[len(g.paths)-1].points
		s[len(s)-1] = to
	}
}
