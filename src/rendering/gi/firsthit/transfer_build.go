// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"cmp"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Temporary only. Donor trees are implicit median splits in each face range.
type transferBuilder struct {
	t      *Transfer
	faces  []transferFace
	points []transferPoint
}

type transferFace struct {
	normal, lift matrix.Vec3
	start, end   int
}

type transferPoint struct {
	position matrix.Vec3
	query    Query
	axis     int
}

type transferReceiver struct {
	p, n, u, v matrix.Vec3
	phase      matrix.Float
}

func (b *transferBuilder) point(q Query) matrix.Vec3 {
	p := b.t.vertices[q.Face*3:]
	return p[0].Add(p[1].Subtract(p[0]).Scale(q.U)).Add(p[2].Subtract(p[0]).Scale(q.V))
}

func (b *transferBuilder) receiver(q Query) transferReceiver {
	f := b.faces[q.Face]
	p := b.point(q).Add(f.lift)
	u := f.normal.Orthogonal().Normal()
	// Fixed, independent rotation at each position. Do not correlate the
	// missing directions of all receivers on a plane, or use frame history.
	var seed uint32
	for _, x := range p {
		seed = (seed ^ math.Float32bits(float32(x))) * 0x9e3779b9
		seed ^= seed >> 16
	}
	phase := matrix.Float(seed>>8) * (2 * math.Pi / (1 << 24))
	return transferReceiver{p, f.normal, u, f.normal.Cross(u), phase}
}

func (r transferReceiver) direction(j, samples int) matrix.Vec3 {
	z := (matrix.Float(j) + .5) / matrix.Float(samples)
	phi := r.phase + 2.39996322973*matrix.Float(j)
	return r.u.Scale(matrix.Cos(phi)).Add(r.v.Scale(matrix.Sin(phi))).Scale(matrix.Sqrt(z)).Add(r.n.Scale(matrix.Sqrt(1 - z)))
}

func (b *transferBuilder) trace(r transferReceiver, j int) (Query, bool) {
	dir := r.direction(j, b.t.samples)
	h, ok := b.t.tree.Intersect(tinybvh.Ray{Origin: r.p, Direction: dir, Limit: 4e6})
	if !ok || b.faces[h.Prim].normal.Dot(dir) >= 0 {
		return Query{}, false
	}
	return Query{Face: h.Prim, U: h.U, V: h.V}, true
}

func (b *transferBuilder) prepare(receivers []Query, materials []MaterialFace) {
	// A full-cycle coprime stride distributes even a truncated pilot over
	// the entire population, instead of assigning all slots to the first
	// meshes in draw order. Reserve half the pool for distinct hit faces.
	total := len(receivers) * b.t.samples
	stride := int(int64(total)*40503/65536) | 1
	for {
		a, c := stride, total
		for c != 0 {
			a, c = c, a%c
		}
		if a == 1 {
			break
		}
		stride += 2
	}
	pilot := make([]Query, min(total, 4*transferDonors))
	transferWorkers(len(pilot), func(start, end int) {
		id := int(int64(start) * int64(stride) % int64(total))
		for i := start; i < end; i++ {
			r := b.receiver(receivers[id/b.t.samples])
			q, ok := b.trace(r, id%b.t.samples)
			if !ok {
				q.Face = ^uint32(0)
			}
			pilot[i] = q
			id = (id + stride) % total
		}
	})
	b.points = make([]transferPoint, 0, min(transferDonors, len(pilot)))
	seen := make([]bool, len(b.faces))
	for i, q := range pilot {
		if q.Face == ^uint32(0) || seen[q.Face] {
			continue
		}
		seen[q.Face] = true
		b.points = append(b.points, transferPoint{position: b.point(q), query: q})
		pilot[i].Face = ^uint32(0)
		if len(b.points) == transferDonors/2 {
			break
		}
	}
	for _, q := range pilot {
		if len(b.points) == transferDonors {
			break
		}
		if q.Face != ^uint32(0) {
			b.points = append(b.points, transferPoint{position: b.point(q), query: q})
		}
	}
	b.indexDonors(materials)
}

func (b *transferBuilder) indexDonors(materials []MaterialFace) {
	slices.SortFunc(b.points, func(a, c transferPoint) int { return cmp.Compare(a.query.Face, c.query.Face) })
	for i := 0; i < len(b.points); {
		face := b.points[i].query.Face
		start := i
		for i < len(b.points) && b.points[i].query.Face == face {
			i++
		}
		b.faces[face].start, b.faces[face].end = start, i
		transferSplit(b.points[start:i])
	}
	b.t.donors = make([]transferDonor, len(b.points))
	for i, p := range b.points {
		q := p.query
		f := b.faces[q.Face]
		albedo, emission := materials[q.Face].Sample(q.U, q.V)
		b.t.donors[i] = transferDonor{p.position, f.normal, p.position.Add(f.lift), albedo, emission}
	}
}

func transferSplit(points []transferPoint) {
	if len(points) < 2 {
		return
	}
	lo, hi := points[0].position, points[0].position
	for _, p := range points[1:] {
		lo, hi = matrix.Vec3Min(lo, p.position), matrix.Vec3Max(hi, p.position)
	}
	d := hi.Subtract(lo)
	axis := 0
	for k := 1; k < 3; k++ {
		if d[k] > d[axis] {
			axis = k
		}
	}
	slices.SortFunc(points, func(a, c transferPoint) int { return cmp.Compare(a.position[axis], c.position[axis]) })
	mid := len(points) / 2
	points[mid].axis = axis
	transferSplit(points[:mid])
	transferSplit(points[mid+1:])
}

type transferSearch struct {
	p    matrix.Vec3
	best [4]matrix.Float
	ids  [4]uint16
}

func (s *transferSearch) nearest(points []transferPoint, lo, hi int) {
	if lo >= hi {
		return
	}
	mid := (lo + hi) / 2
	pt := &points[mid]
	delta := s.p.Subtract(pt.position)
	d2 := delta.LengthSquared()
	if d2 < s.best[3] {
		i := 3
		for i > 0 && d2 < s.best[i-1] {
			s.best[i], s.ids[i] = s.best[i-1], s.ids[i-1]
			i--
		}
		s.best[i], s.ids[i] = d2, uint16(mid+1)
	}
	split := delta[pt.axis]
	if split < 0 {
		s.nearest(points, lo, mid)
		if split*split < s.best[3] {
			s.nearest(points, mid+1, hi)
		}
	} else {
		s.nearest(points, mid+1, hi)
		if split*split < s.best[3] {
			s.nearest(points, lo, mid)
		}
	}
}

func (b *transferBuilder) replace(r transferReceiver, q Query) uint16 {
	f := b.faces[q.Face]
	if f.start == f.end {
		return 0
	}
	s := transferSearch{p: b.point(q)}
	for k := range s.best {
		s.best[k] = matrix.FloatMax
	}
	s.nearest(b.points, f.start, f.end)
	for _, id := range s.ids {
		if id == 0 {
			break
		}
		candidate := b.points[id-1].position
		if s.p == candidate {
			return id
		}
		d := candidate.Subtract(r.p)
		if r.n.Dot(d) <= 0 {
			continue
		}
		// Copy neither across a divider on the donor surface nor behind
		// a blocker seen from the receiver. Both tests use original faces.
		if b.t.tree.IsOccluded(tinybvh.Ray{Origin: s.p.Add(f.lift), Direction: candidate.Subtract(s.p), Limit: 1}) {
			continue
		}
		h, ok := b.t.tree.Intersect(tinybvh.Ray{Origin: r.p, Direction: d, Limit: 1.0001})
		if ok && h.Prim == q.Face {
			return id
		}
	}
	return 0
}
