// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// NewGroupTransfer shares a binary reduction over spatially ordered donor
// radiance. A receiver may read a parent only when every contributing point
// was certified on the same surface at geometry preparation.
func NewGroupTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, samples int) (*Transfer, error) {
	return newTransfer(faces, materials, receivers, samples, transferHierarchy)
}

func (t *Transfer) reduceDonors() {
	for n, base := len(t.donors), 1; n >= 2; base, n = base+n, n/2 {
		for i := range n / 2 {
			a := base + 2*i
			t.radiance[base+n+i] = t.radiance[a].Add(t.radiance[a+1]).Scale(.5)
		}
	}
}

func (b *transferBuilder) visibleGroup(r transferReceiver, id uint16) uint16 {
	return uint16(b.visibleAverage(r, uint32(id)))
}

func (b *transferBuilder) visibleAverage(r transferReceiver, id uint32) uint32 {
	leaf := int(id) - 1
	point := b.points[leaf]
	f := b.faces[point.query.Face]
	start, end := leaf, leaf+1
	for n, base, size := len(b.points), 1, 2; n >= 2; base, n, size = base+n, n/2, size*2 {
		lo := leaf / size * size
		hi := lo + size
		if lo < f.start || hi > f.end {
			break
		}
		// Check only the new half. The duplicate test from the donor
		// excludes spreading across a divider on a single triangle.
		for i := lo; i < hi; i++ {
			if i >= start && i < end {
				continue
			}
			q := b.points[i].position
			v := q.Subtract(point.position)
			d := q.Subtract(r.p)
			if v.LengthSquared() > .25*.25 || r.n.Dot(d) <= 0 {
				return id
			}
			if v.LengthSquared() != 0 && b.t.tree.IsOccluded(tinybvh.Ray{Origin: point.position.Add(f.lift), Direction: v, Limit: 1}) {
				return id
			}
			h, ok := b.t.tree.Intersect(tinybvh.Ray{Origin: r.p, Direction: d, Limit: 1.0001})
			if !ok || h.Prim != point.query.Face {
				return id
			}
		}
		start, end = lo, hi
		id = uint32(base + n + leaf/size)
	}
	return id
}
