// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"testing"
)

// The outer test sees only the maximum visible distance over each block.
// An uncovered pixel makes its entire block non-occluding.
const depthBlock = 4

type cellDepth struct {
	view demandView
	far  []float32
}

func visibleDepths(t *testing.T, name string, parts []Placement, l Layout) ([]cellDepth, map[Cell]uint32) {
	r := newVisibleRaster(t, parts, l)
	out := make([]cellDepth, len(visibleTourSparse))
	masks := make(map[Cell]uint32)
	for i, tick := range visibleTourSparse {
		v := visibleTourView(name, tick)
		r.project(t, v)
		z := make([]float32, visibleWidth*visibleHeight/(depthBlock*depthBlock))
		out[i] = cellDepth{v, z}
		for id, f := range r.owner {
			x, y := id%visibleWidth, id/visibleWidth
			bucket := y/depthBlock*(visibleWidth/depthBlock) + x/depthBlock
			if f == 0 {
				z[bucket] = math.MaxFloat32
				continue
			}
			z[bucket] = max(z[bucket], float32(r.depth[id]))
			p := v.origin.Add(r.x[x].Add(r.y[y]).Scale(r.depth[id]))
			ci := l.FaceChart[f-1]
			c := l.Charts[ci]
			at := func(j, base, extent int) int {
				u := (p[(c.axis+j+1)%3] - float64(c.Origin[j])) * float64(c.Scale[j])
				return base + max(0, min(extent-2, int(math.Floor(u))))
			}
			key := Cell{ci, at(0, c.X, c.Width), at(1, c.Y, c.Height)}
			masks[key] |= 1 << i
		}
	}
	return out, masks
}

func (d cellDepth) possible(poly []contactPoint, pad float64) bool {
	v := d.view
	x0, y0, x1, y1 := visibleWidth, visibleHeight, 0, 0
	near := math.Inf(1)
	for _, pt := range poly {
		p := pt.Subtract(v.origin)
		depth := p.Dot(v.forward)
		if depth <= v.near+pad {
			return true
		}
		near = min(depth, near)
		x := p.Dot(v.right)*v.focal/depth + visibleWidth*.5
		y := p.Dot(v.down)*v.focal/depth + visibleHeight*.5
		guard := 1 + pad*4*v.focal/(depth-pad)
		x0, y0 = min(x0, int(math.Floor(x-guard))), min(y0, int(math.Floor(y-guard)))
		x1, y1 = max(x1, int(math.Ceil(x+guard))), max(y1, int(math.Ceil(y+guard)))
	}
	for y := max(y0, 0) / depthBlock; y*depthBlock < min(y1, visibleHeight); y++ {
		for x := max(x0, 0) / depthBlock; x*depthBlock < min(x1, visibleWidth); x++ {
			if float64(d.far[y*(visibleWidth/depthBlock)+x]) >= near-pad {
				return true
			}
		}
	}
	return false
}
