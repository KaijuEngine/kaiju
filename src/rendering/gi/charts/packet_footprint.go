// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"errors"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func packetCentroid(p exteriorPolygon) (contactPoint, float64) {
	var center contactPoint
	var total float64
	for i := 2; i < len(p); i++ {
		w := p[i-1].Subtract(p[0]).Cross(p[i].Subtract(p[0])).Length()
		total += w
		center = center.Add(p[0].Add(p[i-1]).Add(p[i]).Scale(w / 3))
	}
	if !(total > 0) {
		return contactPoint{}, 0
	}
	return center.Scale(1 / total), total * .5
}

// Divide actual area along the longest chord. Preserve vertex order,
// including ties, so rebuilding a subset gives the same four samples.
func packetBisect(p, left, right exteriorPolygon) (exteriorPolygon, exteriorPolygon) {
	var axis contactPoint
	for i, v := range p {
		for _, u := range p[:i] {
			if d := v.Subtract(u); d.LengthSquared() > axis.LengthSquared() {
				axis = d
			}
		}
	}
	axis = axis.Normal()
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range p {
		d := v.Dot(axis)
		lo, hi = min(lo, d), max(hi, d)
	}
	_, area := packetCentroid(p)
	for range 20 {
		mid := (lo + hi) * .5
		left, right = exteriorSplitInto(p, exteriorPlane{axis.Scale(mid + contactTolerance), axis}, left[:0], right[:0])
		_, mass := packetCentroid(left)
		if mass < area*.5 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return left, right
}

func collapsedPacket(poly exteriorPolygon) bool {
	if len(poly) == 0 {
		return false
	}
	point := func(v contactPoint) matrix.Vec3 { return matrix.NewVec3(v[0], v[1], v[2]) }
	first := point(poly[0])
	for _, p := range poly[1:] {
		if point(p) != first {
			return false
		}
	}
	return true
}

// packetSamples returns four equally weighted sites from this receiver
// or its certified alias. Use the clipped texel or its bilinear support
// beyond the boundary. A one-texel patch covers the entire convex piece.
func (a *PieceAtlas) packetSamples(geo []contactFace, id int) ([4]incident.SurfaceQuery, error) {
	var out [4]incident.SurfaceQuery
	if a == nil || id < 0 || id >= len(a.Queries) || id >= len(a.Taps) || a.Width <= 0 {
		return out, errors.New("charts: invalid packet row")
	}
	if id < len(a.shared) && a.shared[id] != 0 {
		id = int(a.shared[id] - 1)
	}
	q := a.Queries[id]
	if q.Face >= uint32(len(geo)) || q.Face >= uint32(len(a.Axes)) || q.Face >= uint32(len(a.Regions.Roots)) {
		return out, errors.New("charts: invalid packet face")
	}
	f := geo[q.Face]
	if id >= len(a.Queries)-a.nFan {
		return [4]incident.SurfaceQuery{q, q, q, q}, nil
	}
	if i := id - (len(a.Queries) - a.nFan - len(a.bands)); i >= 0 {
		b := &a.bands[i]
		if b.face != q.Face || b.query != q || b.other >= uint32(len(geo)) {
			return out, errors.New("charts: invalid private band row")
		}
		for _, sample := range b.samples {
			p, _ := panelPoint(f, sample)
			if sample.Face != q.Face || a.owner(q.Face, p, nil) != uint32(len(a.Rects)-len(a.bands)+i) {
				return out, errors.New("charts: private band sample changed side")
			}
		}
		return b.samples, nil
	}
	frame, err := makeCacheFrame(a.Axes[q.Face], f)
	if err != nil {
		return out, err
	}
	point := f.p[0].Add(f.p[1].Subtract(f.p[0]).Scale(q.U)).Add(f.p[2].Subtract(f.p[0]).Scale(q.V))
	p := frame.triangle
	key := a.owner(q.Face, point, &p)
	if key >= uint32(len(a.Rects)) || key >= uint32(len(a.Regions.Anchors)) || key >= uint32(len(a.Regions.Faces)) || a.Regions.Faces[key] != q.Face || p.n < 3 {
		return out, errors.New("charts: invalid packet owner")
	}
	r := a.Rects[key]
	at := int(a.Taps[id])
	x, y := at%a.Width-r.X, at/a.Width-r.Y
	if x < 0 || y < 0 || x >= r.W || y >= r.H {
		return out, errors.New("charts: packet tap outside rectangle")
	}
	if r.W > 1 || r.H > 1 {
		u, v := float32(x+r.U), float32(y+r.V)
		clip := func(g cachePoly, d float32) cachePoly {
			g = g.clip(cacheLine{1, 0, -(u - d)}, false)
			g = g.clip(cacheLine{1, 0, -(u + d)}, true)
			g = g.clip(cacheLine{0, 1, -(v - d)}, false)
			return g.clip(cacheLine{0, 1, -(v + d)}, true)
		}
		p = clip(p, 1)
		if h := clip(p, .5); h.n >= 3 {
			p = h
		}
	}
	// A convex half-plane split adds at most one vertex per level.
	var vertices [len(p.points)]contactPoint
	for i, uv := range p.points[:p.n] {
		vertices[i] = frame.o.Add(frame.u.Scale(uv[0])).Add(frame.v.Scale(uv[1]))
	}
	poly := exteriorPolygon(vertices[:p.n])
	if _, area := packetCentroid(poly); area == 0 {
		// A zero-area contact can survive the FP32 overlap test. Keep
		// the original validated tap, never borrow a neighboring row.
		return [4]incident.SurfaceQuery{q, q, q, q}, nil
	}
	var scratch [4][len(p.points) + 2]contactPoint
	l, h := packetBisect(poly, scratch[0][:0], scratch[1][:0])
	for i, side := range [2]exteriorPolygon{l, h} {
		if len(side) < 3 {
			// Clipping at a lattice corner may leave a nonzero FP64
			// area even though all vertices encode the same FP32 point.
			// As for exact zero area, use the validated private site.
			if collapsedPacket(poly) {
				return [4]incident.SurfaceQuery{q, q, q, q}, nil
			}
			return out, errors.New("charts: empty packet half")
		}
		left, right := packetBisect(side, scratch[2][:0], scratch[3][:0])
		for j, sub := range [2]exteriorPolygon{left, right} {
			c, area := packetCentroid(sub)
			p := matrix.NewVec3(c[0], c[1], c[2])
			v, ok := a.query(int(key), f, p)
			if area == 0 || !ok || a.owner(q.Face, p, nil) != key {
				v, ok = a.query(int(key), f, a.Regions.Anchors[key])
				if !ok {
					return out, errors.New("charts: packet fallback outside piece")
				}
			}
			out[2*i+j] = v
		}
	}
	return out, nil
}
