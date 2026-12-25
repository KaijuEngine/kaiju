// Copyright (c) 2015-present Brent Farris. MIT License.

// Package charts assigns separate lighting coordinates to connected surface
// patches. Material UVs, vertex normals and the original index buffers are
// untouched. A layout describes addresses only, not visibility between taps.
package charts

import (
	"errors"
	"slices"

	"kaijuengine.com/matrix"
)

// Placement contains world positions for one occurrence of an indexed mesh.
// Indices address Positions locally. Multiple occurrences may share indices.
type Placement struct {
	Positions []matrix.Vec3
	Indices   []uint32
}

// Chart projects along one signed dominant axis. X and Y identify the first
// interior texel. Use Bounds for compact layouts before linear sampling.
type Chart struct {
	Origin, Scale       matrix.Vec2
	X, Y, Width, Height int
	axis                int
}

// Layout indexes faces in input order, concatenated across placements.
type Layout struct {
	Charts    []Chart
	FaceChart []uint32
	Gutter    int
}

// Bounds gives inclusive texel centers. On a power-of-two atlas both limits
// remain exact after normalization. Clamp after perspective interpolation,
// use LOD zero and disable anisotropy so no other chart enters the footprint.
func (c Chart) Bounds() (matrix.Vec2, matrix.Vec2) {
	return matrix.Vec2{matrix.Float(c.X) + .5, matrix.Float(c.Y) + .5},
		matrix.Vec2{matrix.Float(c.X+c.Width) - .5, matrix.Float(c.Y+c.Height) - .5}
}

func project(p matrix.Vec3, axis int) matrix.Vec2 {
	return matrix.Vec2{p[(axis+1)%3], p[(axis+2)%3]}
}

// Texel returns unnormalized image coordinates, with centers at half integers.
func (c Chart) Texel(p matrix.Vec3) matrix.Vec2 {
	q := project(p, c.axis)
	return matrix.Vec2{
		matrix.Float(c.X) + .5 + (q[0]-c.Origin[0])*c.Scale[0],
		matrix.Float(c.Y) + .5 + (q[1]-c.Origin[1])*c.Scale[1],
	}
}

func direction(a, b, c matrix.Vec3) int {
	// Projection ties determine which faces can share a chart. Round both
	// products before subtraction so a fused multiply-subtract on arm64
	// cannot break a tie or manufacture a normal for a collinear face.
	u, v := b.Subtract(a), c.Subtract(a)
	n := matrix.Vec3{
		matrix.Float(u[1]*v[2]) - matrix.Float(u[2]*v[1]),
		matrix.Float(u[2]*v[0]) - matrix.Float(u[0]*v[2]),
		matrix.Float(u[0]*v[1]) - matrix.Float(u[1]*v[0]),
	}
	k := 0
	for i := 1; i < 3; i++ {
		if matrix.Abs(n[i]) > matrix.Abs(n[k]) {
			k = i
		}
	}
	if n[k] == 0 {
		return -1
	}
	if n[k] < 0 {
		return k + 3
	}
	return k
}

// Edges use welded position IDs so that UV or color splits on a continuous
// surface do not create duplicate charts. Only two opposite uses can join.
type edge struct{ first, second int32 }

func components(m Placement, labels []uint32) ([]int, error) {
	ids := make(map[matrix.Vec3]uint32, len(m.Positions))
	welded := make([]uint32, len(m.Positions))
	for i, p := range m.Positions {
		for _, x := range p {
			if !(x >= -1e6 && x <= 1e6) {
				return nil, errors.New("charts: invalid position")
			}
		}
		if _, found := ids[p]; !found {
			ids[p] = uint32(i)
		}
		welded[i] = ids[p]
	}
	parent := make([]int, len(labels))
	edges := make(map[[2]uint32]edge, len(m.Indices)/2)
	for i := range labels {
		t := m.Indices[3*i : 3*i+3]
		for _, v := range t {
			if v >= uint32(len(welded)) {
				return nil, errors.New("charts: invalid vertex index")
			}
		}
		d := direction(m.Positions[t[0]], m.Positions[t[1]], m.Positions[t[2]])
		if d < 0 {
			return nil, errors.New("charts: degenerate face")
		}
		labels[i] = uint32(d)
		parent[i] = i
		for j := range 3 {
			a, b := welded[t[j]], welded[t[(j+1)%3]]
			use := int32(i + 1)
			if a > b {
				a, b = b, a
				use = -use
			}
			key := [2]uint32{a, b}
			e := edges[key]
			switch {
			case e.first == 0:
				e.first = use
			case e.second == 0:
				e.second = use
			default:
				e.second = e.first // non-manifold, never join
			}
			edges[key] = e
		}
	}
	root := func(i int) int {
		for i != parent[i] {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for _, e := range edges {
		if e.second == 0 || (e.first < 0) == (e.second < 0) {
			continue
		}
		a, b := int(max(e.first, e.second))-1, int(-min(e.first, e.second))-1
		if labels[a] != labels[b] {
			continue
		}
		a, b = root(a), root(b)
		parent[max(a, b)] = min(a, b)
	}
	for i := range parent {
		parent[i] = root(i)
	}
	return parent, nil
}

// Build assigns an atlas rectangle per connected patch, failing the entire
// request when it cannot be represented. A failed build never publishes a
// partial map. Bound input and scratch independently of the size of the world.
func Build(objects []Placement, width, height int, density matrix.Float) (Layout, error) {
	return build(objects, width, height, density, 1)
}

// BuildCompact replaces the one-texel allocation ring with a mandatory
// coordinate clamp. Neither method separates occluded parts of a chart.
func BuildCompact(objects []Placement, width, height int, density matrix.Float) (Layout, error) {
	if width&(width-1) != 0 || height&(height-1) != 0 {
		return Layout{}, errors.New("charts: compact layout requires power-of-two dimensions")
	}
	return build(objects, width, height, density, 0)
}

func build(objects []Placement, width, height int, density matrix.Float, gutter int) (Layout, error) {
	const maxFaces = 65536
	if len(objects) == 0 || len(objects) > maxFaces || width < 4 || height < 4 || width > 16384 || height > 16384 || !(density > 0 && density <= 16384) {
		return Layout{}, errors.New("charts: invalid atlas request")
	}
	count, positions := 0, 0
	for _, o := range objects {
		if len(o.Indices) == 0 || len(o.Indices)%3 != 0 || len(o.Indices)/3 > maxFaces-count || len(o.Positions) > 3*maxFaces-positions {
			return Layout{}, errors.New("charts: invalid mesh or face budget exceeded")
		}
		count += len(o.Indices) / 3
		positions += len(o.Positions)
	}
	layout := Layout{FaceChart: make([]uint32, count), Gutter: gutter}
	base := 0
	for _, o := range objects {
		labels := layout.FaceChart[base : base+len(o.Indices)/3]
		parent, err := components(o, labels)
		if err != nil {
			return Layout{}, err
		}
		for i, r := range parent {
			if r == i {
				axis := int(labels[i])
				labels[i] = uint32(len(layout.Charts))
				p := project(o.Positions[o.Indices[3*i]], axis)
				// Scale temporarily stores the far corner.
				layout.Charts = append(layout.Charts, Chart{axis: axis, Origin: p, Scale: p})
			} else {
				labels[i] = labels[r]
			}
			c := &layout.Charts[labels[i]]
			for _, idx := range o.Indices[3*i : 3*i+3] {
				p := project(o.Positions[idx], c.axis)
				for k := range 2 {
					c.Origin[k] = min(c.Origin[k], p[k])
					c.Scale[k] = max(c.Scale[k], p[k])
				}
			}
		}
		if err := checkProjection(o, labels, layout.Charts); err != nil {
			return Layout{}, err
		}
		base += len(labels)
	}
	boxes := make([]rect, len(layout.Charts))
	for i := range layout.Charts {
		c := &layout.Charts[i]
		size := c.Scale.Subtract(c.Origin)
		if !(size[0] > 0 && size[1] > 0) || size[0]*density > matrix.Float(width) || size[1]*density > matrix.Float(height) {
			return Layout{}, errors.New("charts: patch exceeds atlas extent")
		}
		c.Width = 1 + max(1, int(matrix.Ceil(size[0]*density)))
		c.Height = 1 + max(1, int(matrix.Ceil(size[1]*density)))
		c.Scale = matrix.Vec2{matrix.Float(c.Width-1) / size[0], matrix.Float(c.Height-1) / size[1]}
		boxes[i] = rect{w: c.Width + 2*gutter, h: c.Height + 2*gutter}
	}
	if !pack(boxes, width, height) {
		return Layout{}, errors.New("charts: atlas capacity exceeded")
	}
	for i, r := range boxes {
		layout.Charts[i].X, layout.Charts[i].Y = r.x+gutter, r.y+gutter
	}
	return layout, nil
}

// Consistent orientation alone cannot exclude a surface that winds back over
// itself. Sweep projected bounds, testing only faces from the same chart.
func checkProjection(o Placement, labels []uint32, charts []Chart) error {
	type span struct {
		face   int
		lo, hi matrix.Vec2
	}
	spans := make([]span, len(labels))
	triangle := func(i int) (p [3]matrix.Vec2) {
		for j, idx := range o.Indices[3*i : 3*i+3] {
			p[j] = project(o.Positions[idx], charts[labels[i]].axis)
		}
		return
	}
	for i := range labels {
		v := triangle(i)
		s := span{i, v[0], v[0]}
		for j := range 2 {
			s.lo[j] = min(s.lo[j], v[1][j], v[2][j])
			s.hi[j] = max(s.hi[j], v[1][j], v[2][j])
		}
		spans[i] = s
	}
	slices.SortFunc(spans, func(a, b span) int {
		if x := int(labels[a.face]) - int(labels[b.face]); x != 0 {
			return x
		}
		if a.lo[0] < b.lo[0] {
			return -1
		}
		if a.lo[0] > b.lo[0] {
			return 1
		}
		return a.face - b.face
	})
	left := len(spans) * 256
	for i, a := range spans {
		for _, b := range spans[i+1:] {
			if labels[a.face] != labels[b.face] || b.lo[0] >= a.hi[0] {
				break
			}
			left--
			if left < 0 {
				return errors.New("charts: projection check budget exceeded")
			}
			if b.lo[1] >= a.hi[1] || a.lo[1] >= b.hi[1] {
				continue
			}
			p, q := triangle(a.face), triangle(b.face)
			if !separated(p, q) && !separated(q, p) {
				return errors.New("charts: overlapping projected faces")
			}
		}
	}
	return nil
}

// An edge on which two triangles touch is a separating axis. Evaluate
// orientation in float64 to avoid introducing cracks at common endpoints.
func separated(a, b [3]matrix.Vec2) bool {
	for i, p := range a {
		q := a[(i+1)%3]
		side := func(r matrix.Vec2) float64 {
			// On arm64 one multiply can fuse with the subtraction. Even
			// cross(q-p,q-p) can then have a nonzero rounding residual.
			// Round both products alike and preserve exact endpoint ties.
			if r == p || r == q {
				return 0
			}
			x := float64((float64(q[0]) - float64(p[0])) * (float64(r[1]) - float64(p[1])))
			y := float64((float64(q[1]) - float64(p[1])) * (float64(r[0]) - float64(p[0])))
			return x - y
		}
		sign := side(a[(i+2)%3])
		if sign*side(b[0]) <= 0 && sign*side(b[1]) <= 0 && sign*side(b[2]) <= 0 {
			return true
		}
	}
	return false
}
