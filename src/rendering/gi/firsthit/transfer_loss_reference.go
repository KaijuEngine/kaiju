//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// VariableLoss separates three sources of error before row compression.
// ExactAtFace and ExactAtGuard still shade the original hit point, masking
// out first unrepresented faces, then failed visibility substitutions.
type VariableLoss struct {
	Exact, ExactAtFace, ExactAtGuard, Substituted, Compressed matrix.Vec3
	Front, NoFace, NoGuard, Links                             int
	// NearestFour excludes every substitution that needed the full scan.
	NearestFour matrix.Vec3
}

// ReplayVariableRows uses the full prepared scene, never a pilot or link
// budget fitted to the selected rows. Call after Update with a point lamp.
func (t *Transfer) ReplayVariableRows(receivers []Query, materials []MaterialFace, rows []int) ([]VariableLoss, error) {
	return t.replayRows(receivers, materials, rows, nil, false)
}

// ReplayExposedRows grants a search of every point on the original face
// when the four closest fail. It does not change the runtime operator.
func (t *Transfer) ReplayExposedRows(receivers []Query, materials []MaterialFace, rows []int, points []Query) ([]VariableLoss, error) {
	return t.replayRows(receivers, materials, rows, points, true)
}

func (t *Transfer) replayRows(receivers []Query, materials []MaterialFace, rows []int, points []Query, exhaustive bool) ([]VariableLoss, error) {
	shared := len(t.shared) != 0
	if !t.valid || t.count != 1 || t.sources[0].Kind != incident.PointSource ||
		(!shared && (t.samples != weightedDirections || len(t.offsets) != len(receivers)+1)) ||
		(shared && len(t.shared) != t.samples*len(receivers)) ||
		len(t.vertices) != len(materials)*3 {
		return nil, errors.New("expected an updated variable field and its original inputs")
	}
	// The production builder releases the search trees after packing.
	// Recreate those trees over the same BVH and check the complete pilot.
	pilot := &Transfer{vertices: t.vertices, tree: t.tree, samples: t.samples}
	b := transferBuilder{t: pilot, faces: make([]transferFace, len(materials))}
	for i := range b.faces {
		p := t.vertices[3*i:]
		n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()
		extent := matrix.Vec3Max(p[0].Abs(), p[1].Abs(), p[2].Abs())
		b.faces[i].normal = n
		b.faces[i].lift = n.Scale(max(1e-6, 16*0x1p-23*n.Abs().Dot(extent)))
	}
	if shared {
		pilot.samples = quadDirections
		if err := b.surfaceBasis(materials); err != nil {
			return nil, err
		}
	} else {
		b.prepare(receivers, materials)
	}
	if !slices.Equal(pilot.donors, t.donors) {
		return nil, errors.New("variable pilot changed during replay")
	}
	radiance := t.radiance
	if points != nil {
		if len(points) == 0 || len(points) > 65535 {
			return nil, errors.New("invalid exposed point count")
		}
		b.points = make([]transferPoint, len(points))
		next := 0
		radiance = make([]matrix.Vec3, len(points)+1)
		for i := range b.faces {
			f := &b.faces[i]
			f.start = next
			for next < len(points) && int(points[next].Face) == i {
				q := points[next]
				if !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
					return nil, errors.New("invalid exposed coordinates")
				}
				b.points[next] = transferPoint{position: b.point(q), query: q}
				next++
			}
			f.end = next
			transferSplit(b.points[f.start:f.end])
		}
		if next != len(points) {
			return nil, errors.New("invalid exposed face order")
		}
		for j, pt := range b.points {
			q := pt.query
			f := b.faces[q.Face]
			d := transferDonor{point: pt.position, normal: f.normal, origin: pt.position.Add(f.lift)}
			rho, emission := materials[q.Face].Sample(q.U, q.V)
			radiance[j+1] = emission.Add(t.direct(&d, t.sources[0]).Multiply(rho))
		}
	}
	out := make([]VariableLoss, len(rows))
	for i, row := range rows {
		if row < 0 || row >= len(receivers) {
			return nil, errors.New("invalid variable row")
		}
		r, a := b.receiver(receivers[row]), &out[i]
		for j := range pilot.samples {
			q, ok := b.trace(r, j)
			if !ok {
				continue
			}
			a.Front++
			p, f := b.point(q), b.faces[q.Face]
			rho, emission := materials[q.Face].Sample(q.U, q.V)
			hit := transferDonor{point: p, normal: f.normal, origin: p.Add(f.lift)}
			// Keep misses and all excluded samples in the original denominator.
			exact := emission.Add(t.direct(&hit, t.sources[0]).Multiply(rho)).Scale(1.0 / matrix.Float(pilot.samples))
			a.Exact.AddAssign(exact)
			if f.start == f.end {
				a.NoFace++
				continue
			}
			a.ExactAtFace.AddAssign(exact)
			id := b.replace(r, q)
			if id != 0 {
				a.NearestFour.AddAssign(radiance[id].Scale(1.0 / matrix.Float(pilot.samples)))
			}
			if exhaustive && id == 0 {
				best := matrix.FloatMax
				for k := f.start; k < f.end; k++ {
					c := b.points[k].position
					v, d := c.Subtract(p), c.Subtract(r.p)
					if v.LengthSquared() >= best || r.n.Dot(d) <= 0 {
						continue
					}
					if t.tree.IsOccluded(tinybvh.Ray{Origin: p.Add(f.lift), Direction: v, Limit: 1}) {
						continue
					}
					h, ok := t.tree.Intersect(tinybvh.Ray{Origin: r.p, Direction: d, Limit: 1.0001})
					if ok && h.Prim == q.Face {
						best = v.LengthSquared()
						id = uint16(k + 1)
					}
				}
			}
			if id == 0 {
				a.NoGuard++
				continue
			}
			a.ExactAtGuard.AddAssign(exact)
			a.Substituted.AddAssign(radiance[id].Scale(1.0 / matrix.Float(pilot.samples)))
		}
		if exhaustive {
			continue
		}
		mass := 0
		if shared {
			for _, entry := range t.shared[row*t.samples:][:t.samples] {
				if entry != 0 {
					mass += int(entry >> 17)
					a.Links++
				}
			}
		} else {
			for _, edge := range t.edges[t.offsets[row]:t.offsets[row+1]] {
				_, count := edge.unpack()
				mass += int(count)
				a.Links++
			}
		}
		if mass != a.Front-a.NoFace-a.NoGuard {
			return nil, errors.New("compressed mass disagrees with guarded replay")
		}
		a.Compressed = t.values[row]
	}
	return out, nil
}
