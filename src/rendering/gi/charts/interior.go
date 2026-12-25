// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"

	"kaijuengine.com/matrix"
)

// InteriorFootprints extends SafeFootprints with one-sided limiting values
// on convex planar charts. It replaces accepted entries of centers.Sites in
// place. Pass a fresh MapCenters result and consume only the returned mask.
// The center counts still describe the original, unmodified center map.
// A moved entry is a physical sample, not a new texture coordinate.
func InteriorFootprints(parts []Placement, layout Layout, centers CenterMap, width, height int) ([]bool, error) {
	safe, err := SafeFootprints(parts, layout, centers, width, height)
	if err != nil {
		return nil, err
	}
	faces, err := contactGeometry(parts, layout)
	if err != nil {
		return nil, err
	}
	planar := footprintPlanes(layout, faces)
	ids := make([]uint32, len(faces))
	for i := range ids {
		ids[i] = uint32(i)
	}
	tree := make([]contactNode, 2*len(ids)-1)
	buildContactTree(tree, ids, faces)
	// Reuse the permutation storage for face lists, indexed one-based.
	first := make([]uint32, len(layout.Charts))
	for i, id := range layout.FaceChart {
		ids[i], first[id] = first[id], uint32(i+1)
	}
	proof := interiorProof{faces: faces, tree: tree, layout: layout, visits: maxContactVisits, candidates: maxContactCandidates}
	for id, c := range layout.Charts {
		if !planar[id] || first[id] == 0 {
			continue
		}
		// Bound quadratic convexity checks. More complex and uncertain
		// domains keep their existing conservative coverage.
		var local [64]uint32
		row := local[:0]
		for i := first[id]; i != 0; i = ids[i-1] {
			if len(row) == cap(row) {
				row = nil
				break
			}
			row = append(row, i-1)
		}
		if len(row) == 0 || !proof.convex(c, row) {
			continue
		}
		for y := c.Y; y < c.Y+c.Height; y++ {
			for x := c.X; x < c.X+c.Width; x++ {
				i := y*width + x
				if safe[i] || centers.Sites[i].Ambiguous {
					continue
				}
				s, ok := proof.anchor(c, row, x, y, centers.Sites[i])
				if ok && proof.clear(c, s, x, y) {
					centers.Sites[i] = s
					safe[i] = true
				}
			}
		}
	}
	return safe, nil
}

type interiorProof struct {
	faces              []contactFace
	tree               []contactNode
	layout             Layout
	bounds             contactNode
	visits, candidates int
}

// Every welded boundary must support the entire chart. In particular, a
// narrow slit in an otherwise rectangular chart cannot be filled by its box.
func (b *interiorProof) convex(c Chart, row []uint32) bool {
	b.bounds = b.faces[row[0]].bounds()
	for _, i := range row {
		f := b.faces[i]
		for _, p := range f.p {
			b.bounds.lo = matrix.Vec3Min(b.bounds.lo, p)
			b.bounds.hi = matrix.Vec3Max(b.bounds.hi, p)
		}
		for edge, other := range f.neighbor {
			if other != 0 && b.layout.FaceChart[other-1] == b.layout.FaceChart[i] {
				continue
			}
			a, d := project(f.p[edge], c.axis), project(f.p[(edge+1)%3], c.axis)
			for _, j := range row {
				for _, p := range b.faces[j].p {
					q := project(p, c.axis)
					if q == a || q == d || a[0] == d[0] && a[0] == q[0] || a[1] == d[1] && a[1] == q[1] {
						continue
					}
					left := (float64(d[0]) - float64(a[0])) * (float64(q[1]) - float64(a[1]))
					right := (float64(d[1]) - float64(a[1])) * (float64(q[0]) - float64(a[0]))
					if c.axis >= 3 {
						left, right = right, left
					}
					if !(left-right > 32*0x1p-52*(math.Abs(left)+math.Abs(right))) {
						return false
					}
				}
			}
		}
	}
	return true
}

// Take a limiting value just inside a real source triangle, even for a
// filter tap whose center lies outside the triangle. No extrapolation of
// material UVs, normal, or visibility is needed.
func (b *interiorProof) anchor(c Chart, row []uint32, x, y int, s CenterSite) (CenterSite, bool) {
	best := math.Inf(1)
	for _, id := range row {
		var corner [3]Address
		for k, p := range b.faces[id].p {
			corner[k].Texel = c.Texel(p)
		}
		h := centerTriangle(corner[:], float64(x)+.5, float64(y)+.5, true)
		if !(h.distance2 < best) {
			continue
		}
		best = h.distance2
		s.Face = id
		for k, w := range h.weights {
			s.Weights[k] = matrix.Float(w)
		}
		if h.inside {
			break
		}
	}
	if !(best <= 2*footprintRadius*footprintRadius) {
		return CenterSite{}, false
	}
	f := b.faces[s.Face].p
	// Use the same point reconstruction as the first-hit operator.
	position := func(u, v matrix.Float) matrix.Vec3 {
		return f[0].Add(f[1].Subtract(f[0]).Scale(u)).Add(f[2].Subtract(f[0]).Scale(v))
	}
	u, v := s.Weights[1], s.Weights[2]
	d := position(1./3, 1./3).Subtract(position(u, v))
	t := .005 / max(.05, d.Length())
	u += t * (1./3 - u)
	v += t * (1./3 - v)
	if !(u > 0 && v > 0 && u+v < 1) {
		return CenterSite{}, false
	}
	s.Weights = matrix.Vec3{1 - u - v, u, v}
	s.Position = position(u, v)
	s.Chart = b.layout.FaceChart[s.Face]
	s.Valid = true
	s.Extended = false
	q := c.Texel(s.Position)
	dx, dy := q[0]-matrix.Float(x)-.5, q[1]-matrix.Float(y)-.5
	s.Distance = matrix.Sqrt(dx*dx + dy*dy)
	k := c.axis % 3
	for j := range 2 {
		a := (k + 1 + j) % 3
		if !(s.Position[a] > b.bounds.lo[a] && s.Position[a] < b.bounds.hi[a]) {
			return CenterSite{}, false
		}
	}
	return s, matrix.Abs(dx) < footprintRadius && matrix.Abs(dy) < footprintRadius
}

func (b *interiorProof) clear(c Chart, s CenterSite, x, y int) bool {
	f := b.faces[s.Face]
	k := c.axis % 3
	// Reconstruct the nominal center, not the shifted anchor, to retain
	// the entire hardware filter footprint and the sampler precision guard.
	center := s.Position
	center[(k+1)%3] = c.Origin[0] + matrix.Float(x-c.X)/c.Scale[0]
	center[(k+2)%3] = c.Origin[1] + matrix.Float(y-c.Y)/c.Scale[1]
	box, corners, pad := footprintBox(c, f, center)
	if pad == 0 {
		return false
	}
	axis := b.bounds.lo[k] == b.bounds.hi[k]
	z := b.bounds.lo[k]
	u, v := (k+1)%3, (k+2)%3
	for at := 0; at < len(b.tree); {
		b.visits--
		if b.visits < 0 {
			return false
		}
		node := b.tree[at]
		// With an exact axis plane the lift has no lateral component.
		// Any open segment to the strictly interior anchor stays within
		// both chart bounds. Walls coincident only with an outer edge
		// cannot split it. A wall even slightly inside still participates.
		if !box.overlaps(node) || axis && (c.axis < 3 && node.hi[k] <= z || c.axis >= 3 && node.lo[k] >= z ||
			node.hi[u] <= b.bounds.lo[u] || node.lo[u] >= b.bounds.hi[u] ||
			node.hi[v] <= b.bounds.lo[v] || node.lo[v] >= b.bounds.hi[v]) {
			at += int(node.size)
			continue
		}
		at++
		if node.size != 1 || b.layout.FaceChart[node.face] == s.Chart {
			continue
		}
		b.candidates--
		if b.candidates < 0 {
			return false
		}
		p := exteriorFace(b.faces[node.face])
		if cacheLiftOverlap([3]contactPoint{corners[0], corners[1], corners[2]}, p, pad) ||
			cacheLiftOverlap([3]contactPoint{corners[3], corners[2], corners[1]}, p, pad) {
			return false
		}
	}
	return true
}
