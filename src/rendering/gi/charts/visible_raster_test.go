// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"testing"
)

// The long replay avoids re-deriving adjacency and chart interpolation
// every frame. Use the same pixel-center rays, edge and coplanar rules
// as probeDemand. Every audited frame also runs the latter independently.
type visibleRaster struct {
	visibleFrame
	faces []contactFace
	x     [visibleWidth]contactPoint
	y     [visibleHeight]contactPoint
	index []int
}

func newVisibleRaster(t *testing.T, parts []Placement, l Layout) *visibleRaster {
	faces, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	r := &visibleRaster{faces: faces, index: make([]int, len(faces)+1)}
	r.owner = make([]uint32, visibleWidth*visibleHeight)
	r.depth = make([]float64, len(r.owner))
	return r
}

func (r *visibleRaster) project(t *testing.T, v demandView) {
	clear(r.owner)
	clear(r.depth)
	r.view = v
	for i := range r.x {
		r.x[i] = v.forward.Add(v.right.Scale((float64(i) + .5 - visibleWidth/2) / v.focal))
	}
	for i := range r.y {
		r.y[i] = v.down.Scale((float64(i) + .5 - visibleHeight/2) / v.focal)
	}
	budget := 1 << 27
	for i, f := range r.faces {
		p := exteriorFace(f)
		for j := range p {
			p[j] = p[j].Subtract(v.origin)
		}
		n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))
		k := -n.Dot(p[0])
		if k <= 0 {
			continue
		}
		x0, y0, x1, y1 := v.bounds(p)
		if x0 >= x1 || y0 >= y1 {
			continue
		}
		budget -= (x1 - x0) * (y1 - y0)
		if budget < 0 {
			t.Fatal("tour candidate limit")
		}
		a, b, c := p[0].Cross(p[1]), p[1].Cross(p[2]), p[2].Cross(p[0])
		tol := 1e-12 * k
		for j := y0; j < y1; j++ {
			dy := r.y[j]
			for h := x0; h < x1; h++ {
				dx := r.x[h]
				x, y, z := dx[0]+dy[0], dx[1]+dy[1], dx[2]+dy[2]
				if a[0]*x+a[1]*y+a[2]*z > tol || b[0]*x+b[1]*y+b[2]*z > tol || c[0]*x+c[1]*y+c[2]*z > tol {
					continue
				}
				d := -(n[0]*x + n[1]*y + n[2]*z)
				if d <= 0 {
					continue
				}
				dist, id := k/d, j*visibleWidth+h
				if dist >= v.near && dist <= v.far && (r.depth[id] == 0 || dist+1e-9 < r.depth[id]) {
					r.depth[id], r.owner[id] = dist, uint32(i+1)
				}
			}
		}
	}
}

// At most 256 distinct owners per tile. One temporary integer per original
// face allows direct indexing without sorting all pixels on all 1,089 poses.
func (r *visibleRaster) measure(tick int) visibleTourStats {
	stats := visibleTourStats{tick: tick}
	type group struct {
		owner  uint32
		n      int
		lo, hi contactPoint
	}
	var groups [256]group
	for y := 0; y < visibleHeight; y += 16 {
		for x := 0; x < visibleWidth; x += 16 {
			next := 0
			for j := y; j < y+16; j++ {
				dy := r.y[j]
				for h := x; h < x+16; h++ {
					id := j*visibleWidth + h
					face := r.owner[id]
					if face == 0 {
						continue
					}
					stats.hits++
					dx, z := r.x[h], r.depth[id]
					p := contactPoint{(dx[0] + dy[0]) * z, (dx[1] + dy[1]) * z, (dx[2] + dy[2]) * z}
					if r.index[face] == 0 {
						groups[next] = group{face, 1, p, p}
						next++
						r.index[face] = next
						continue
					}
					g := &groups[r.index[face]-1]
					g.n++
					for k := range 3 {
						g.lo[k], g.hi[k] = math.Min(g.lo[k], p[k]), math.Max(g.hi[k], p[k])
					}
				}
			}
			if next == 0 {
				continue
			}
			stats.tiles++
			stats.peak = max(stats.peak, next)
			stats.sites += next
			for _, g := range groups[:next] {
				r.index[g.owner] = 0
				if g.n == 1 {
					stats.singletons++
					continue
				}
				span := g.hi.Subtract(g.lo).Length()
				stats.span = max(stats.span, span)
				if span > .25 {
					stats.long += g.n
				}
			}
		}
	}
	return stats
}
