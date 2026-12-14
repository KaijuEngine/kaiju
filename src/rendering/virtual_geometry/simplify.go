package virtual_geometry

import (
	"cmp"
	"slices"

	"kaijuengine.com/matrix"
)

const maxFanSize = 64

type wedge struct {
	a, b         int // the opposite directed edge around a vertex
	face, corner int
}

type point struct {
	source   uint32
	position matrix.Vec3
	ring     []wedge
	blocked  bool
	split    bool
}

type face struct {
	v      [3]int    // topology IDs for adjacency
	source [3]uint32 // authored corners for rendering
	normal matrix.Vec3
	error  matrix.Float
}

type collapse struct {
	from, to int
	cost     matrix.Float
}

// Scratch is reused by one worker, never shared by simultaneously cooked groups.
type simplifier struct {
	ids    map[uint32]int
	points []point
	faces  []face
	queue  []collapse
}

func (s *simplifier) reduce(b *builder, in []uint32) ([]uint32, matrix.Float) {
	if s.ids == nil {
		s.ids = make(map[uint32]int, len(in)/4)
	}
	clear(s.ids)
	s.points = s.points[:0]
	s.faces = s.faces[:0]
	for i := 0; i < len(in); i += 3 {
		var f face
		for k := range 3 {
			src := b.remap[in[i+k]]
			id, ok := s.ids[src]
			if !ok {
				id = len(s.points)
				s.ids[src] = id
				if id == cap(s.points) {
					s.points = append(s.points, point{})
				} else {
					s.points = s.points[:id+1]
				}
				p := &s.points[id]
				p.source, p.position, p.split = src, b.verts[src].Position, false
			}
			f.v[k] = id
			f.source[k] = src
			if original := in[i+k]; original != src && b.verts[original].Normal != b.verts[src].Normal {
				f.source[k] = original
				s.points[id].split = true
			}
		}
		s.faces = append(s.faces, f)
	}
	target := len(s.faces) / 2
	for len(s.faces) > target {
		s.candidates(b)
		budget := (len(s.faces) - target) / 2
		removed := 0
		for _, e := range s.queue {
			if removed >= budget {
				break
			}
			if s.points[e.from].blocked || s.points[e.to].blocked {
				continue
			}
			if s.apply(b, e) {
				removed++
			}
		}
		if removed == 0 {
			break
		}
		live := s.faces[:0]
		for _, f := range s.faces {
			if f.v[0] >= 0 {
				live = append(live, f)
			}
		}
		s.faces = live
	}
	out := make([]uint32, 0, len(s.faces)*3)
	var deviation matrix.Float
	for _, f := range s.faces {
		deviation = max(deviation, f.error)
		out = append(out, f.source[:]...)
	}
	return out, deviation
}

func (s *simplifier) candidates(b *builder) {
	s.queue = s.queue[:0]
	for i := range s.points {
		p := &s.points[i]
		p.blocked = false
		p.ring = p.ring[:0]
	}
	for i := range s.faces {
		f := &s.faces[i]
		a, d, c := s.points[f.v[0]].position, s.points[f.v[1]].position, s.points[f.v[2]].position
		n := d.Subtract(a).Cross(c.Subtract(a))
		if size := n.Length(); size > 0 {
			n = n.Scale(1 / size)
		}
		f.normal = n
		for j, v := range f.v {
			p := &s.points[v]
			p.ring = append(p.ring, wedge{f.v[(j+1)%3], f.v[(j+2)%3], i, j})
		}
	}
	for id, p := range s.points {
		if b.fixed[p.source] || !closedFan(p.ring) || (b.foliage && !s.affineCardFan(b, &p)) {
			continue
		}
		v := &b.verts[p.source]
		for _, e := range p.ring {
			q := &s.points[e.a]
			w := &b.verts[q.source]
			if v.Tangent[3] != w.Tangent[3] || v.JointIds != w.JointIds || v.JointWeights != w.JointWeights || v.HasMorphTarget() || w.HasMorphTarget() {
				continue
			}
			delta := q.position.Subtract(p.position)
			// Endpoint-constrained plane quadric. With the origin at p,
			// evaluating each supporting plane avoids cancellation on
			// models with a large world-space offset.
			var cost matrix.Float
			for _, t := range p.ring {
				d := delta.Dot(s.faces[t.face].normal)
				cost += d * d
			}
			cost /= matrix.Float(len(p.ring))
			// Attribute differences and a small length penalty break ties
			// in planar regions. All costs scale with squared model size.
			uv := v.UV0.Subtract(w.UV0)
			attr := matrix.Vec2Dot(uv, uv) + v.Normal.SquareDistance(w.Normal)*.0625
			for k := range 4 {
				dc := matrix.Float(v.Color[k] - w.Color[k])
				dt := v.Tangent[k] - w.Tangent[k]
				attr += dc*dc*.0625 + dt*dt*.01
			}
			cost += (.0001 + attr) * delta.LengthSquared()
			if finite(cost) {
				s.queue = append(s.queue, collapse{id, e.a, cost})
			}
		}
	}
	slices.SortFunc(s.queue, func(a, b collapse) int {
		if a.cost != b.cost {
			return cmp.Compare(a.cost, b.cost)
		}
		if a.from != b.from {
			return cmp.Compare(a.from, b.from)
		}
		return cmp.Compare(a.to, b.to)
	})
}

// An open fan is a group boundary, material seam, or a real opening in the
// source. Leave it fixed. Also reject disconnected or non-manifold rings.
func closedFan(ring []wedge) bool {
	if len(ring) < 3 || len(ring) > maxFanSize {
		return false
	}
	for i := range ring {
		if ring[i].a == ring[i].b {
			return false
		}
		for j := 0; j < i; j++ {
			if ring[j].a == ring[i].a {
				return false
			}
		}
		if i+1 < len(ring) {
			j := i + 1
			for j < len(ring) && ring[j].a != ring[i].b {
				j++
			}
			if j == len(ring) {
				return false
			}
			ring[i+1], ring[j] = ring[j], ring[i+1]
		}
	}
	return ring[len(ring)-1].b == ring[0].a
}

func uvArea(a, b, c matrix.Vec2) matrix.Float {
	u, v := b.Subtract(a), c.Subtract(a)
	return u[0]*v[1] - u[1]*v[0]
}

func (s *simplifier) apply(b *builder, e collapse) bool {
	p, q := &s.points[e.from], &s.points[e.to]
	// Link condition: exactly the two opposite vertices may be common
	// neighbors. Reject a tetrahedron too (duplicate surviving faces).
	common := 0
	for _, w := range p.ring {
		neighbor := false
		for _, other := range q.ring {
			if (w.a == other.a && w.b == other.b) || (w.a == other.b && w.b == other.a) {
				return false
			}
			if w.a == other.a || w.a == other.b {
				neighbor = true
			}
		}
		if neighbor {
			common++
		}
	}
	if common != 2 {
		return false
	}

	var axis matrix.Vec3
	var inherited matrix.Float
	// A closed fan has two triangles incident on the collapsing edge.
	// Retain the destination's authored corner from each side.
	var endpoint [2]uint32
	for _, w := range p.ring {
		f := s.faces[w.face]
		axis.AddAssign(f.normal)
		inherited = max(inherited, f.error)
		if w.a == e.to {
			endpoint[0] = f.source[(w.corner+1)%3]
		} else if w.b == e.to {
			endpoint[1] = f.source[(w.corner+2)%3]
		}
	}
	if length := axis.Length(); length > 0 {
		axis = axis.Scale(1 / length)
	} else {
		return false
	}

	step := q.position.Subtract(p.position)
	distance := step.Length()
	var deviation matrix.Float
	// Project the old and new fans onto a common plane. The height
	// difference is piecewise linear and is maximal at an overlay vertex:
	// the removed point, a crossing of two spokes, or a shared boundary
	// vertex (zero). Where a fold prevents projection the displacement of
	// the moving endpoint still bounds the distance between the surfaces.
	project := func(a, c matrix.Vec3) matrix.Float { return axis.Dot(a.Cross(c)) }
	covered := false
	for _, w := range p.ring {
		old := s.faces[w.face].normal
		if axis.Dot(old) <= 0 {
			deviation = distance
		}
		if w.a == e.to || w.b == e.to {
			continue
		}
		x, y := s.points[w.a], s.points[w.b]
		next := x.position.Subtract(q.position).Cross(y.position.Subtract(q.position))
		if next.Dot(old) <= .9*next.Length() {
			return false
		}
		if axis.Dot(next) <= 0 {
			deviation = distance
		}
		if deviation < distance && project(step, x.position.Subtract(p.position)) >= 0 && project(y.position.Subtract(p.position), step) >= 0 {
			covered = true
			deviation = max(deviation, matrix.Abs(step.Dot(next)/axis.Dot(next)))
		}
		u, v := b.verts[x.source].UV0, b.verts[y.source].UV0
		if area := uvArea(b.verts[p.source].UV0, u, v); area != 0 && area*uvArea(b.verts[q.source].UV0, u, v) <= 0 {
			return false
		}
	}
	if !covered {
		deviation = distance
	}
	if deviation < distance {
		for _, a := range p.ring {
			if a.a == e.to {
				continue
			}
			u := s.points[a.a].position.Subtract(p.position)
			for _, c := range p.ring {
				if c.a == e.to || c.a == a.a {
					continue
				}
				v := s.points[c.a].position.Subtract(q.position)
				den := project(u, v)
				if den == 0 {
					continue
				}
				t, r := project(step, v)/den, project(step, u)/den
				if t > 0 && t < 1 && r > 0 && r < 1 {
					delta := step.Add(v.Scale(r)).Subtract(u.Scale(t))
					deviation = max(deviation, matrix.Abs(axis.Dot(delta)))
				}
			}
		}
	}
	// Only disjoint face fans can collapse in a single pass. Neighbors
	// are blocked until adjacency and candidate costs have been rebuilt.
	p.blocked = true
	var normalDelta2 matrix.Float
	for _, w := range p.ring {
		s.points[w.a].blocked = true
		f := &s.faces[w.face]
		dst := endpoint[0]
		if p.split || q.split {
			// Use the closer of the two authored endpoint normals for
			// each moving corner. Other corners keep their own normals.
			n := b.verts[f.source[w.corner]].Normal
			a, c := n.SquareDistance(b.verts[dst].Normal), n.SquareDistance(b.verts[endpoint[1]].Normal)
			if c < a {
				dst = endpoint[1]
			}
			normalDelta2 = max(normalDelta2, min(a, c))
		}
		if w.a == e.to || w.b == e.to {
			f.v[0] = -1
		} else {
			f.v[w.corner], f.source[w.corner] = e.to, dst
		}
	}
	// Inflate the geometric bound by a model-space normal-change estimate.
	// Even planar geometry can require refinement for split shading.
	deviation = max(deviation, distance*matrix.Sqrt(normalDelta2))
	for _, w := range p.ring {
		s.faces[w.face].error = inherited + deviation
	}
	return true
}
