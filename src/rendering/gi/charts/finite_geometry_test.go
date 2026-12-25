// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import "testing"

// Track occupied regions after clipping the full input polygons. Clipping
// a hull alone would introduce samples in empty space between components.
// Include arbitrarily thin retained pieces. This counts geometry feasibility,
// not valid transport, packing, query uncertainty or smoothness.
func finiteGeometry(t *testing.T, src map[Cell][]patch, cuts map[Cell][]Cut) {
	type node struct {
		pieces []patch
		level  int
		origin patchPoint
		size   float64
	}
	type tagged struct {
		p    patch
		bits int
	}
	var excess, leaves [6]int
	budget := 1 << 27
	regions, planes, nodes, small := 0, 0, 0, 0
	for cell, polys := range src {
		if len(cuts[cell]) == 0 {
			leaves[0]++
			regions++
			continue
		}
		queue := []node{{polys, 0, patchPoint{}, 1}}
		for len(queue) > 0 {
			page := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			nodes++
			if nodes > 131072 {
				t.Fatal("page cap")
			}
			var points patch
			for _, p := range page.pieces {
				points = append(points, p...)
			}
			if len(points) > 1<<16 {
				t.Fatal("footprint vertex cap")
			}
			hull := sampleHull(points)
			budget -= len(hull) * len(cuts[cell])
			if budget < 0 {
				t.Fatal("clip work exceeded")
			}
			var separating []Cut
			for _, c := range cuts[cell] {
				if separatesSamples(hull, c) {
					separating = append(separating, c)
					if len(separating) > 3 {
						break
					}
				}
			}
			level := page.level
			if len(separating) > 3 {
				excess[level]++
				if level+1 == len(excess) {
					continue
				}
				size := page.size * .5
				for child := range 4 {
					q := node{level: level + 1, size: size, origin: page.origin.Add(patchPoint{float64(child%2) * size, float64(child/2) * size})}
					for _, p := range page.pieces {
						for k := range 2 {
							var dir patchPoint
							dir[k] = float64(2*((child>>k)&1) - 1)
							p = p.clip(dir, (page.origin[k]+size)*dir[k])
						}
						if p.area() > 0 {
							q.pieces = append(q.pieces, p)
						}
					}
					if len(q.pieces) > 0 {
						queue = append(queue, q)
					}
				}
				continue
			}
			leaves[level]++
			planes += len(separating)
			var r []tagged
			for _, p := range page.pieces {
				r = append(r, tagged{p, 0})
			}
			for j, c := range separating {
				n := patchPoint{float64(c.B[1]) - float64(c.A[1]), float64(c.A[0]) - float64(c.B[0])}
				d := n[0]*float64(c.A[0]) + n[1]*float64(c.A[1])
				var split []tagged
				for _, a := range r {
					if p := a.p.clip(n, d); p.area() > 0 {
						split = append(split, tagged{p, a.bits})
					}
					if p := a.p.clip(n.Scale(-1), -d); p.area() > 0 {
						split = append(split, tagged{p, a.bits | 1<<j})
					}
				}
				r = split
			}
			var areas [8]float64
			for _, a := range r {
				areas[a.bits] += a.p.area()
			}
			for _, area := range areas {
				if area > 0 {
					regions++
					if area < 1e-7 {
						small++
					}
				}
			}
		}
	}
	t.Logf("finite exterior: leaves %v excess %v, %d separating lines, %d regions (%d below 1e-7 texel²)", leaves, excess, planes, regions, small)
}
