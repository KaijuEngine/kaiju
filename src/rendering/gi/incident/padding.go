// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

type chartPad struct{ dst, src uint16 }

func (f *Field) resolveChart() {
	f.resolveSeams()
	for _, pad := range f.padding {
		f.values[pad.dst] = f.values[pad.src]
	}
}

type padPlane struct{ a, n matrix.Vec3 }

func (p padPlane) side(x matrix.Vec3) matrix.Float { return p.n.Dot(x.Subtract(p.a)) }

type padSolid struct {
	faces  map[int]bool
	planes []padPlane
}

// Only a closed, outward-oriented convex component can certify that a tap
// is buried. Every directed edge needs a unique, oppositely wound mate.
// Components too large to check cheaply still block other padding attempts.
func paddingSolids(faces []Triangle, eps matrix.Float) []padSolid {
	edges := make(map[edge]int, 3*len(faces))
	for id, f := range faces {
		for j, a := range f.P {
			e := edge{a, f.P[(j+1)%3]}
			if _, ok := edges[e]; ok {
				edges[e] = -1
			} else {
				edges[e] = id
			}
		}
	}
	var solids []padSolid
	seen := make([]bool, len(faces))
	var component []int
	for start := range faces {
		if seen[start] {
			continue
		}
		component = append(component[:0], start)
		seen[start] = true
		closed := true
		for i := 0; i < len(component); i++ {
			p := faces[component[i]].P
			for j, a := range p {
				b := p[(j+1)%3]
				id, ok := edges[edge{b, a}]
				if !ok || id < 0 || edges[edge{a, b}] < 0 {
					closed = false
					continue
				}
				if !seen[id] {
					component = append(component, id)
					seen[id] = true
				}
			}
		}
		if !closed || len(component) > 128 {
			continue
		}
		s := padSolid{faces: make(map[int]bool, len(component))}
		convex := true
		for _, id := range component {
			s.faces[id] = true
			p := faces[id].P
			h := padPlane{p[0], p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()}
			if !(h.n.LengthSquared() > .999) {
				convex = false
				break
			}
			for _, j := range component {
				for _, v := range faces[j].P {
					if h.side(v) > eps {
						convex = false
					}
				}
			}
			if !convex {
				break
			}
			unique := true
			for _, k := range s.planes {
				if coplanar(h.n, k.n) && matrix.Abs(k.side(h.a)) < eps {
					unique = false
					break
				}
			}
			if unique {
				s.planes = append(s.planes, h)
			}
		}
		if convex && len(s.planes) >= 4 {
			solids = append(solids, s)
		}
	}
	return solids
}

// A tap has one cell of support on either side along both chart axes.
// Require the entire exposed portion to be a single convex region. A
// second bounding plane (thin wall, corner) or a foreign triangle that
// might divide that support vetoes the extension. No radiance test is used.
func paddingNeighbor(faces []Triangle, receiver int, solids []padSolid, b, u, v, normal matrix.Vec3, eps matrix.Float) (int, int, bool) {
	lo, hi := b.Subtract(u.Abs()).Subtract(v.Abs()), b.Add(u.Abs()).Add(v.Abs())
	lifted := b.Add(normal.Scale(4 * eps))
outer:
	for _, s := range solids {
		if s.faces[receiver] {
			continue
		}
		var cut padPlane
		cuts := 0
		for _, h := range s.planes {
			t := h.side(lifted)
			if t >= -eps {
				continue outer
			}
			span := matrix.Abs(h.n.Dot(u)) + matrix.Abs(h.n.Dot(v))
			if t+span >= -eps {
				cut = h
				cuts++
				if cuts > 1 {
					continue outer
				}
			} else if h.side(b)+span > 0 {
				// A gap below the solid leaves the receiver exposed.
				continue outer
			}
		}
		// At an oblique intersection the clearance at the lifted plane
		// need not hold down at the actual receiver. Skip these cuts.
		if cuts != 1 || matrix.Abs(cut.n.Dot(normal)) > 32*matrix.FloatEpsilon {
			continue
		}
		for id, f := range faces {
			if id == receiver || s.faces[id] {
				continue
			}
			// The sibling triangle of a quad can overlap the entire support
			// in its AABB. A triangle wholly on or below the receiving
			// plane cannot split the lifted region above that plane.
			if normal.Dot(f.P[0].Subtract(b)) <= 0 && normal.Dot(f.P[1].Subtract(b)) <= 0 && normal.Dot(f.P[2].Subtract(b)) <= 0 {
				continue
			}
			separate := false
			for k := range 3 {
				a, c, d := f.P[0][k], f.P[1][k], f.P[2][k]
				if max(a, c, d) < lo[k]-5*eps || min(a, c, d) > hi[k]+5*eps {
					separate = true
					break
				}
			}
			if !separate {
				return 0, 0, false
			}
		}
		for _, xy := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			src := b.Add(u.Scale(matrix.Float(xy[0]))).Add(v.Scale(matrix.Float(xy[1])))
			if cut.side(src) > eps {
				return xy[0], xy[1], true
			}
		}
		return 0, 0, false
	}
	return 0, 0, false
}

// Analyze fixed geometry once. A site can scan all planes and at most
// one set of foreign bounds. Skip padding beyond the bounded builder.
func (f *Field) buildPadding(faces []Triangle, levels []uint8, offsets []int) {
	if len(faces) > 4096 || len(f.values)*len(faces) > 1<<22 {
		return
	}
	scale := matrix.Float(1)
	for _, face := range faces {
		for _, p := range face.P {
			for _, x := range p {
				scale = max(scale, matrix.Abs(x))
			}
		}
	}
	eps := max(1e-6, 32*matrix.FloatEpsilon*scale)
	solids := paddingSolids(faces, eps)
	if len(solids) == 0 {
		return
	}
	for id, face := range faces {
		n := int(levels[id])
		if n < 7 {
			continue
		}
		// Restrict support to the interior of a right triangle. Neither
		// interpolation mode can then reach an inset or a shared edge.
		for r, a := range face.P {
			u := face.P[(r+1)%3].Subtract(a).Scale(1 / matrix.Float(n))
			v := face.P[(r+2)%3].Subtract(a).Scale(1 / matrix.Float(n))
			if min(u.Length(), v.Length()) <= 64*eps || matrix.Abs(u.Dot(v)) > 1e-6*u.Length()*v.Length() {
				continue
			}
			index := func(i, j int) uint16 {
				var w [3]int
				w[r], w[(r+1)%3], w[(r+2)%3] = n-i-j, i, j
				return uint16(offsets[id] + gi.Index(n, w[1], w[2]))
			}
			for i := 2; i <= n-5; i++ {
				for j := 2; j <= n-i-3; j++ {
					b := a.Add(u.Scale(matrix.Float(i))).Add(v.Scale(matrix.Float(j)))
					if dx, dy, ok := paddingNeighbor(faces, id, solids, b, u, v, f.surfaces[id].normal, eps); ok {
						f.padding = append(f.padding, chartPad{index(i, j), index(i+dx, j+dy)})
					}
				}
			}
			break
		}
	}
}
