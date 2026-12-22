package svg

import (
	"cmp"
	"errors"
	"image"
	"math"
	"slices"
)

// Integrate horizontal coverage analytically across 8 subpixel scanlines.
// Each span touches only its two endpoints in a difference array. Taking
// one prefix sum per pixel produces the final antialiased coverage.
const sampleRows = 8

type scanEdge struct {
	first, last int
	x, slope    float64
	winding     int
}

type scanConverter struct {
	*geometry
	clip  image.Rectangle
	box   image.Rectangle
	edges []scanEdge
}

func (g *geometry) mask(clip image.Rectangle, evenOdd bool, stroke *strokeStyle) (*image.Alpha, error) {
	if clip.Empty() {
		return image.NewAlpha(image.Rectangle{}), nil
	}
	r := scanConverter{geometry: g, clip: clip}
	for _, s := range g.paths {
		if stroke == nil {
			r.polygon(s.points...)
		} else {
			// Each pen segment has positive winding. Overlaps are painted once.
			evenOdd = false
			r.stroke(s, stroke)
		}
		if r.err != nil {
			return nil, r.err
		}
	}
	g.budget.pixels += int64(r.box.Dx()) * int64(r.box.Dy())
	if g.budget.pixels > 128<<20 {
		return nil, errRasterBudget
	}
	return r.coverage(evenOdd), nil
}

func (r *scanConverter) polygon(points ...pathPoint) {
	if len(points) < 3 || r.err != nil {
		return
	}
	a := r.transform.applyPoint(points[len(points)-1])
	for _, p := range points {
		b := r.transform.applyPoint(p)
		if !(math.Abs(b[0]) <= 1e12 && math.Abs(b[1]) <= 1e12) {
			r.err = errors.New("invalid transformed SVG geometry")
			return
		}
		r.edge(a, b)
		if r.err != nil {
			return
		}
		a = b
	}
}

func (r *scanConverter) edge(a, b pathPoint) {
	r.budget.edges++
	if r.budget.edges > 2<<20 || len(r.edges) > 1<<19 {
		r.err = errRasterBudget
		return
	}
	w := 1
	if a[1] > b[1] {
		a, b = b, a
		w = -1
	}
	if a[1] == b[1] {
		return
	}
	// Sample centers in the half-open interval [a.y,b.y) so shared
	// vertices contribute exactly once, including at extrema.
	y0 := max(float64(r.clip.Min.Y), a[1])
	y1 := min(float64(r.clip.Max.Y), b[1])
	if y1 <= y0 {
		return
	}
	first, last := int(math.Ceil(y0*sampleRows-.5)), int(math.Ceil(y1*sampleRows-.5))
	if first >= last {
		return
	}
	r.budget.samples += int64(last - first)
	if r.budget.samples > 24<<20 {
		r.err = errRasterBudget
		return
	}
	slope := (b[0] - a[0]) / (b[1] - a[1])
	x := a[0] + ((float64(first)+.5)/sampleRows-a[1])*slope
	x0 := int(math.Floor(max(float64(r.clip.Min.X), min(float64(r.clip.Max.X), a[0], b[0]))))
	x1 := int(math.Ceil(min(float64(r.clip.Max.X), max(float64(r.clip.Min.X), a[0], b[0]))))
	if len(r.edges) == 0 {
		r.box = image.Rect(x0, first/sampleRows, x1, (last+sampleRows-1)/sampleRows)
	} else {
		r.box.Min.X = min(r.box.Min.X, x0)
		r.box.Max.X = max(r.box.Max.X, x1)
		r.box.Min.Y = min(r.box.Min.Y, first/sampleRows)
		r.box.Max.Y = max(r.box.Max.Y, (last+sampleRows-1)/sampleRows)
	}
	r.edges = append(r.edges, scanEdge{first, last, x, slope / sampleRows, w})
}

func (r *scanConverter) coverage(evenOdd bool) *image.Alpha {
	mask := image.NewAlpha(r.box)
	if r.box.Empty() {
		return mask
	}
	width := r.box.Dx()
	row := make([]float64, width+2)
	pending := r.edges
	slices.SortFunc(pending, func(a, b scanEdge) int { return cmp.Compare(a.first, b.first) })
	var active []scanEdge
	for y := r.box.Min.Y * sampleRows; y < r.box.Max.Y*sampleRows; y++ {
		for len(pending) > 0 && pending[0].first == y {
			active = append(active, pending[0])
			pending = pending[1:]
		}
		slices.SortFunc(active, func(a, b scanEdge) int { return cmp.Compare(a.x, b.x) })
		winding, n := 0, 0
		for _, e := range active {
			prev := winding
			winding += e.winding
			if evenOdd {
				winding &= 1
			}
			if (prev == 0) != (winding == 0) {
				x := min(float64(width), max(0., e.x-float64(r.box.Min.X)))
				i := int(x)
				sign := 1.
				if prev != 0 {
					sign = -1
				}
				part := sign * (x - float64(i))
				row[i] += sign - part
				row[i+1] += part
			}
			if e.last > y+1 {
				e.x += e.slope
				active[n] = e
				n++
			}
		}
		active = active[:n]
		if (y+1)%sampleRows == 0 {
			start := (y/sampleRows - r.box.Min.Y) * mask.Stride
			sum := 0.
			for i := 0; i < width; i++ {
				sum += row[i]
				mask.Pix[start+i] = uint8(min(255., max(0., sum*(255./sampleRows)+.5)))
			}
			clear(row)
		}
	}
	return mask
}
