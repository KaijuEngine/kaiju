// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
)

// CenterSite maps a level-zero texel center to a source triangle. Face
// indexes Layout.FaceChart. Weights follow that triangle's original index
// order. Chart and Face are ^uint32(0) when absent. Only Valid sites have
// direct surface support. Extended is a diagnostic candidate on the nearest
// triangle of the same chart, never proof of visibility across a gap.
type CenterSite struct {
	Chart, Placement, Face     uint32
	Weights, Position          matrix.Vec3
	Distance                   matrix.Float // projected texels from center to candidate
	Valid, Extended, Ambiguous bool
}

// CenterMap.Sites has width*height entries in atlas row order. Outside
// counts unsupported centers inside the chart rectangles, including any
// extensions. Shared counts direct hits resolved on a common vertex or
// edge. Ambiguous includes conflicting direct hits and tied extensions.
type CenterMap struct {
	Sites                                       []CenterSite
	Valid, Outside, Extended, Shared, Ambiguous int
}

// MapCenters is a bounded CPU reference helper for compact layouts. Use
// the exact projected FP32 corner values that Prepare emits. A chart can
// contain many faces, so cap the sum of center/face tests independently
// of the per-atlas and per-mesh limits. Failure returns no partial map.
func MapCenters(objects []Placement, layout Layout, width, height int, extend bool) (CenterMap, error) {
	const absent = ^uint32(0)
	if layout.Gutter != 0 || width <= 0 || height <= 0 || width > 131072/height {
		return CenterMap{}, errors.New("charts: expected compact atlas within center budget")
	}
	corners, err := Addresses(objects, layout, width, height)
	if err != nil {
		return CenterMap{}, err
	}
	out := CenterMap{Sites: make([]CenterSite, width*height)}
	for i := range out.Sites {
		out.Sites[i] = CenterSite{Chart: absent, Placement: absent, Face: absent}
	}
	order := make([]uint32, len(layout.FaceChart))
	remaining, base := 1<<24, 0
	for owner, m := range objects {
		faces := order[:len(m.Indices)/3]
		for i := range faces {
			faces[i] = uint32(i + base)
		}
		slices.SortFunc(faces, func(i, j uint32) int {
			return cmp.Or(cmp.Compare(layout.FaceChart[i], layout.FaceChart[j]), cmp.Compare(i, j))
		})
		for len(faces) > 0 {
			id := layout.FaceChart[faces[0]]
			c := layout.Charts[id]
			n := 1
			for n < len(faces) && layout.FaceChart[faces[n]] == id {
				n++
			}
			area := c.Width * c.Height
			if n > remaining/area {
				return CenterMap{}, errors.New("charts: center/triangle test limit exceeded")
			}
			remaining -= n * area
			for y := c.Y; y < c.Y+c.Height; y++ {
				for x := c.X; x < c.X+c.Width; x++ {
					site := &out.Sites[y*width+x]
					site.Chart, site.Placement = id, uint32(owner)
					best := findCenter(m, base, faces[:n], corners, float64(x)+.5, float64(y)+.5, extend)
					if !best.inside {
						out.Outside++
					}
					if best.ambiguous {
						site.Ambiguous = true
						out.Ambiguous++
						continue
					}
					if !best.inside && !extend {
						continue
					}
					site.Face = best.face
					site.Distance = matrix.Float(math.Sqrt(best.distance2))
					site.Valid, site.Extended = best.inside, !best.inside
					indices := m.Indices[3*(int(best.face)-base):]
					for k, w := range best.weights {
						site.Weights[k] = matrix.Float(w)
						site.Position = site.Position.Add(m.Positions[indices[k]].Scale(matrix.Float(w)))
					}
					if best.inside {
						out.Valid++
						if best.shared {
							out.Shared++
						}
					} else {
						out.Extended++
					}
				}
			}
			faces = faces[n:]
		}
		base += len(m.Indices) / 3
	}
	return out, nil
}

type centerHit struct {
	face                      uint32
	weights                   [3]float64
	distance2                 float64
	inside, shared, ambiguous bool
}

func findCenter(m Placement, base int, faces []uint32, corners []Address, x, y float64, extend bool) centerHit {
	best := centerHit{distance2: math.Inf(1)}
	for _, f := range faces {
		q := centerTriangle(corners[3*f:3*f+3], x, y, extend && !best.inside)
		if !q.inside && (!extend || best.inside) {
			continue
		}
		q.face = f
		// Distinguish direct support from arbitrarily near extensions.
		// Only compare nonzero distances with a relative tie tolerance.
		tolerance := 1e-12 * min(q.distance2, best.distance2)
		if q.distance2 < best.distance2-tolerance {
			best = q
		} else if math.Abs(q.distance2-best.distance2) <= tolerance {
			if sameCenterSupport(m, base, best, q) {
				best.shared = true
			} else {
				best.ambiguous = true
			}
		}
	}
	return best
}

// Use double precision for signed subtriangle areas and closest-point
// interpolation. The supplied atlas endpoints are already rounded to FP32.
func centerTriangle(c []Address, x, y float64, extend bool) centerHit {
	var u, v [3]float64
	for i := range 3 {
		u[i], v[i] = float64(c[i].Texel[0])-x, float64(c[i].Texel[1])-y
	}
	a, b, d := u[1]*v[2]-u[2]*v[1], u[2]*v[0]-u[0]*v[2], u[0]*v[1]-u[1]*v[0]
	if min(a, b, d) >= 0 || max(a, b, d) <= 0 {
		sum := a + b + d
		return centerHit{inside: true, weights: [3]float64{a / sum, b / sum, d / sum}}
	}
	if !extend {
		return centerHit{}
	}
	best := centerHit{distance2: math.Inf(1)}
	for i := range 3 {
		j := (i + 1) % 3
		dx, dy := u[j]-u[i], v[j]-v[i]
		t := min(1, max(0, -(dx*u[i]+dy*v[i])/(dx*dx+dy*dy)))
		sx, sy := u[i]+t*dx, v[i]+t*dy
		if dist := sx*sx + sy*sy; dist < best.distance2 {
			best.distance2 = dist
			best.weights = [3]float64{}
			best.weights[i], best.weights[j] = 1-t, t
		}
	}
	return best
}

// Adjacent triangles agree only on the same geometric vertex or welded
// edge. A projected tie at different depths or across a hole is unresolved.
func sameCenterSupport(m Placement, base int, a, b centerHit) bool {
	edge := func(hit centerHit) (p [2]matrix.Vec3, n int) {
		indices := m.Indices[3*(int(hit.face)-base):]
		for i, w := range hit.weights {
			if w != 0 {
				if n < 2 {
					p[n] = m.Positions[indices[i]]
				}
				n++
			}
		}
		return
	}
	u, n := edge(a)
	v, k := edge(b)
	return n == k && n <= 2 && (u == v || n == 2 && u[0] == v[1] && u[1] == v[0])
}
