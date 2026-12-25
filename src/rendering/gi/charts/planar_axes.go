// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"

	"kaijuengine.com/matrix"
)

// A common projection identifies the same physical knot, not a right to
// share lighting. Contact, lift and transport visibility still apply.
func equalPlanarGrid(a, b CacheAxes) bool {
	return a.Origin == b.Origin && a.U == b.U && a.V == b.V
}

// planarAxes follows only the opposite, two-use edges welded within one
// placement by contactGeometry. A fold, T-junction or disconnected parallel
// surface cannot grow a component. Leave single-texel faces alone.
func planarAxes(faces []contactFace) []CacheAxes {
	axes := make([]CacheAxes, len(faces))
	seen := make([]bool, len(faces))
	for i, f := range faces {
		axes[i] = pieceAxes(f)
		seen[i] = axes[i].Cols <= 1
	}
	var group []int
	for i, f := range faces {
		if seen[i] {
			continue
		}
		seen[i] = true
		side := direction(f.p[0], f.p[1], f.p[2])
		if side < 0 {
			continue
		}
		k := side % 3
		axial := f.p[0][k] == f.p[1][k] && f.p[1][k] == f.p[2][k]
		group = append(group[:0], i)
		for j := 0; j < len(group); j++ {
			g := faces[group[j]]
			for edge, id := range g.neighbor {
				if id == 0 || seen[id-1] {
					continue
				}
				h := faces[id-1]
				if direction(h.p[0], h.p[1], h.p[2]) != side {
					continue
				}
				// The manifold edge has two exact shared positions. Prove
				// the remaining position lies on the original seed plane.
				for x, p := range h.p {
					if p == g.p[edge] || p == g.p[(edge+1)%3] {
						continue
					}
					if h.neighbor[(x+1)%3] != uint32(group[j]+1) {
						break
					}
					if axial && p[k] != f.p[0][k] || !axial && solidOrientation(f.p, p) != 0 {
						break
					}
					seen[id-1] = true
					group = append(group, int(id-1))
					break
				}
			}
		}
		if len(group) < 2 {
			continue
		}
		grid := axes[i]
		// Axial walls use world directions, avoiding the opposing
		// diagonals chosen independently by the two original triangles.
		if axial {
			grid.U, grid.V = matrix.Vec3{}, matrix.Vec3{}
			grid.U[(k+1)%3], grid.V[(k+2)%3] = 4, 4
			if side >= 3 {
				grid.V[(k+2)%3] = -4
			}
		}
		if common, ok := fitPlanarGrid(faces, axes, group, grid); ok {
			for _, j := range group {
				axes[j] = common
			}
		}
	}
	return axes
}

func fitPlanarGrid(faces []contactFace, private []CacheAxes, group []int, grid CacheAxes) (CacheAxes, bool) {
	u, v, o := cacheWorld(grid.U), cacheWorld(grid.V), cacheWorld(grid.Origin)
	var lo, hi cacheUV
	var budget int64
	for _, i := range group {
		budget += int64(private[i].Cols+1) * int64(private[i].Rows+1)
		for _, p := range faces[i].p {
			d := cacheWorld(p).Subtract(o)
			for k, t := range (cacheUV{d.Dot(u), d.Dot(v)}) {
				lo[k], hi[k] = min(lo[k], t), max(hi[k], t)
			}
		}
	}
	grid.Cols, grid.Rows = int(math.Ceil(hi[0]-lo[0])), int(math.Ceil(hi[1]-lo[1]))
	// Prevent a differently oriented skinny panel or a long chain of
	// small triangles from creating enormous per-face address domains.
	if grid.Cols < 1 || grid.Cols > 1023 || grid.Rows < 1 || grid.Rows > 511 ||
		int64(len(group))*int64((grid.Cols+1)*(grid.Rows+1)) > budget*2 {
		return CacheAxes{}, false
	}
	o = o.Add(u.Scale(lo[0] / 16)).Add(v.Scale(lo[1] / 16))
	grid.Origin = matrix.NewVec3(o[0], o[1], o[2])
	for _, i := range group {
		if _, err := makeCacheFrame(grid, faces[i]); err != nil {
			return CacheAxes{}, false
		}
	}
	return grid, true
}
