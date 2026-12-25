// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"math"
	"slices"
	"sync/atomic"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// NewSharedTransfer covers each original triangle with a regular triangular
// subdivision. The receiver integrates in solid angle. No triangle is
// eliminated because a pilot failed to hit it. Neither albedo nor emitted
// radiance can alter the geometric rows.
func NewSharedTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, samples int) (*Transfer, error) {
	return newTransfer(faces, materials, receivers, samples, transferShared)
}

// Start with a centroid per triangle. Each additional equal-area cell
// consumes one of the remaining slots. Rounding down preserves the cap.
func (b *transferBuilder) surfaceBasis(materials []MaterialFace) error {
	n := len(b.faces)
	if n > 65535 {
		return errors.New("firsthit: too many triangles for shared lighting")
	}
	areas := make([]float64, n)
	var total float64
	for i := range b.faces {
		p := b.t.vertices[3*i:]
		a := float64(p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Length()) * .5
		total += a
		areas[i] = a
	}
	if !(total > 0) || math.IsInf(total, 0) {
		return errors.New("firsthit: invalid donor areas")
	}
	extra := min(65535-n, 16384)
	b.points = make([]transferPoint, 0, n+extra)
	for i, a := range areas {
		f := &b.faces[i]
		f.start = len(b.points)
		m := int(math.Sqrt(1 + float64(extra)*a/total))
		add := func(x, y, k int) {
			q := Query{Face: uint32(i), U: matrix.Float(3*x+k) / matrix.Float(3*m), V: matrix.Float(3*y+k) / matrix.Float(3*m)}
			b.points = append(b.points, transferPoint{position: b.point(q), query: q})
		}
		for y := range m {
			for x := 0; x+y < m; x++ {
				add(x, y, 1)
				if x+y+1 < m {
					add(x, y, 2)
				}
			}
		}
		f.end = len(b.points)
		transferSplit(b.points[f.start:f.end])
	}
	if len(b.points) > 65535 {
		return errors.New("firsthit: shared lighting overflow")
	}
	b.t.donors = make([]transferDonor, len(b.points))
	for i, p := range b.points {
		q := p.query
		f := b.faces[q.Face]
		color, emission := materials[q.Face].Sample(q.U, q.V)
		b.t.donors[i] = transferDonor{p.position, f.normal, p.position.Add(f.lift), color, emission}
	}
	return nil
}

func (b *transferBuilder) buildShared(receivers []Query, materials []MaterialFace) (*Transfer, error) {
	if err := b.surfaceBasis(materials); err != nil {
		return nil, err
	}
	t := b.t
	n := len(receivers)
	width := min(128, 1250000/n)
	t.samples = quadDirections
	t.radiance = make([]matrix.Vec3, 2*len(b.points)+1)
	t.values = make([]matrix.Vec3, n)
	t.shared = make([]uint32, n*width)
	var lost atomic.Int32
	transferWorkers(n, func(start, end int) {
		var ids [quadDirections]uint16
		var groups [quadDirections]transferStratum
		var links, weights [128]uint16
		var unsupported int32
		for i := start; i < end; i++ {
			r := b.receiver(receivers[i])
			hits := ids[:0]
			for j := range quadDirections {
				q, ok := b.trace(r, j)
				if !ok {
					continue
				}
				id := b.replace(r, q)
				if id == 0 {
					unsupported++
					continue
				}
				hits = append(hits, id)
			}
			if len(hits) == 0 {
				continue
			}
			slices.Sort(hits)
			clear(links[:width])
			b.stratify(hits, groups[:0], links[:width], weights[:width], nil)
			for j, id := range links[:width] {
				if id == 0 {
					break
				}
				// References either a guarded point or a shared average. The
				// largest possible index is below 2*65536. Count is 1..4096.
				index := b.visibleAverage(r, uint32(id))
				t.shared[i*width+j] = index | uint32(weights[j])<<17
			}
		}
		lost.Add(unsupported)
	})
	t.samples = width
	t.unsupported = int(lost.Load())
	return t, nil
}

func (t *Transfer) gatherShared(start, end int) bool {
	for i := start; i < end; i++ {
		var total matrix.Vec3
		for _, entry := range t.shared[i*t.samples:][:t.samples] {
			if entry == 0 {
				break
			}
			total.AddAssign(t.radiance[entry&0x1ffff].Scale(matrix.Float(entry >> 17)))
		}
		v := total.Scale(1. / quadDirections)
		if !materialRange(v, 65504) {
			return false
		}
		t.values[i] = v
	}
	return true
}
